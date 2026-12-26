package octopusdeploy_framework

import (
	"bytes"
	"context"
	"crypto"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	stderrors "errors"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/certificates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	certificatesTemplate          = "/api/{spaceId}/certificates{/id}"
	certificateReplaceTemplate    = "/api/{spaceId}/certificates{/id}/replace"
	certificateUnarchiveTemplate  = "/api/{spaceId}/certificates{/id}/unarchive"
	untenantedCertificateHasUsers = "Octopus changes Untenanted to a tenanted mode when the certificate names tenants or tenant tags. Use Tenanted or TenantedOrUntenanted, or remove the tenants and tenant_tags."
)

// certificateField is an attribute that Octopus reads from the certificate itself.
type certificateField struct {
	name string
	of   func(*schemas.CertificateModel) any
}

var certificateIdentity = []certificateField{
	{"certificate_data_format", func(m *schemas.CertificateModel) any { return &m.CertificateDataFormat }},
	{"has_private_key", func(m *schemas.CertificateModel) any { return &m.HasPrivateKey }},
	{"is_expired", func(m *schemas.CertificateModel) any { return &m.IsExpired }},
	{"issuer_common_name", func(m *schemas.CertificateModel) any { return &m.IssuerCommonName }},
	{"issuer_distinguished_name", func(m *schemas.CertificateModel) any { return &m.IssuerDistinguishedName }},
	{"issuer_organization", func(m *schemas.CertificateModel) any { return &m.IssuerOrganization }},
	{"not_after", func(m *schemas.CertificateModel) any { return &m.NotAfter }},
	{"not_before", func(m *schemas.CertificateModel) any { return &m.NotBefore }},
	{"self_signed", func(m *schemas.CertificateModel) any { return &m.SelfSigned }},
	{"serial_number", func(m *schemas.CertificateModel) any { return &m.SerialNumber }},
	{"signature_algorithm_name", func(m *schemas.CertificateModel) any { return &m.SignatureAlgorithmName }},
	{"subject_alternative_names", func(m *schemas.CertificateModel) any { return &m.SubjectAlternativeNames }},
	{"subject_common_name", func(m *schemas.CertificateModel) any { return &m.SubjectCommonName }},
	{"subject_distinguished_name", func(m *schemas.CertificateModel) any { return &m.SubjectDistinguishedName }},
	{"subject_organization", func(m *schemas.CertificateModel) any { return &m.SubjectOrganization }},
	{"thumbprint", func(m *schemas.CertificateModel) any { return &m.Thumbprint }},
	{"version", func(m *schemas.CertificateModel) any { return &m.Version }},
}

func (f certificateField) get(model *schemas.CertificateModel) attr.Value {
	switch field := f.of(model).(type) {
	case *types.String:
		return *field
	case *types.Bool:
		return *field
	case *types.Int64:
		return *field
	case *types.List:
		return *field
	}
	return nil
}

func (f certificateField) set(model *schemas.CertificateModel, value attr.Value) {
	switch field := f.of(model).(type) {
	case *types.String:
		*field = value.(types.String)
	case *types.Bool:
		*field = value.(types.Bool)
	case *types.Int64:
		*field = value.(types.Int64)
	case *types.List:
		*field = value.(types.List)
	}
}

// sameCertificateValue compares a configured value with the one of Octopus, as people write them.
func sameCertificateValue(name string, one, other attr.Value) bool {
	if one.Equal(other) {
		return true
	}
	oneText, isText := one.(types.String)
	otherText, otherIsText := other.(types.String)
	if !isText || !otherIsText || oneText.IsNull() || oneText.IsUnknown() || otherText.IsNull() || otherText.IsUnknown() {
		return false
	}
	switch name {
	case "thumbprint":
		return sameThumbprint(oneText.ValueString(), otherText.ValueString())
	case "not_after", "not_before":
		return certificateTime(oneText.ValueString()).Equal(certificateTime(otherText.ValueString()))
	}
	return false
}

// certificateTime answers a time in UTC. Octopus answers a create in UTC and everything else
// in the time zone of the server.
func certificateTime(value string) types.String {
	return types.StringValue(platformHubCertificateTime(value).ValueString())
}

// keepEqualIDs is keepEqualIDSet for a computed set, which is never null.
func keepEqualIDs(current types.Set, answered []string) types.Set {
	if !current.IsNull() && !current.IsUnknown() && util.SameMembers(lowerAll(expandStringSet(current)), lowerAll(answered)) {
		return current
	}
	return util.BuildStringSetOrEmpty(answered)
}

func lowerAll(values []string) []string {
	return util.Map(values, strings.ToLower)
}

// ModifyPlan plans what Octopus is going to hold, and refuses or reports what Octopus only
// refuses during the apply, or stores without a word.
func (r *certificateResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var config, plan, state schemas.CertificateModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	exists := !req.State.Raw.IsNull()
	if exists {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	if exists && state.SpaceID.ValueString() != "" && !strings.EqualFold(plan.SpaceID.ValueString(), state.SpaceID.ValueString()) {
		// The replacement is planned again as a new certificate.
		checkCertificateMove(config, state, resp)
		return
	}

	planCertificateLimits(ctx, config, plan, state, exists, resp)
	planCertificateIdentity(ctx, config, plan, state, exists, resp)
}

func checkCertificateMove(config, state schemas.CertificateModel, resp *resource.ModifyPlanResponse) {
	var lost []string
	if config.EnvironmentIDs.IsNull() && len(state.EnvironmentIDs.Elements()) > 0 {
		lost = append(lost, "environments")
	}
	if config.TenantIDs.IsNull() && len(state.TenantIDs.Elements()) > 0 {
		lost = append(lost, "tenants")
	}
	if len(lost) > 0 {
		resp.Diagnostics.AddAttributeError(path.Root("space_id"), "The replacement would lose the limits of the certificate",
			fmt.Sprintf("Changing space_id replaces the certificate %s. Octopus limits it with %s, which the configuration does not name. Set each to what the new certificate may be used for, or to [].", state.ID.ValueString(), strings.Join(lost, " and ")))
	}
}

func planCertificateLimits(ctx context.Context, config, plan, state schemas.CertificateModel, exists bool, resp *resource.ModifyPlanResponse) {
	mode := core.TenantedDeploymentMode(config.TenantedDeploymentMode.ValueString())
	modePath := path.Root(tenantedModeAttribute)

	if exists && mode == core.TenantedDeploymentModeUntenanted && config.TenantIDs.IsNull() {
		// An untenanted certificate cannot keep the tenants it has.
		plan.TenantIDs = util.BuildStringSetOrEmpty(nil)
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("tenants"), plan.TenantIDs)...)
	}

	// A new certificate has only what the configuration names.
	membersUnknown := plan.TenantIDs.IsUnknown() && (exists || !config.TenantIDs.IsNull()) || plan.TenantTags.IsUnknown()
	hasMembers := len(plan.TenantIDs.Elements())+len(plan.TenantTags.Elements()) > 0

	switch {
	case config.TenantedDeploymentMode.IsUnknown():
	case mode == core.TenantedDeploymentModeUntenanted && hasMembers:
		resp.Diagnostics.AddAttributeError(modePath, "An untenanted certificate cannot have tenants", untenantedCertificateHasUsers)
	case mode == core.TenantedDeploymentModeTenanted && !hasMembers && !membersUnknown:
		resp.Diagnostics.AddAttributeError(modePath, "A tenanted certificate needs tenants",
			"Octopus refuses Tenanted for a certificate without tenants. Name at least one entry in tenants or tenant_tags.")
	case config.TenantedDeploymentMode.IsNull() && exists && membersUnknown:
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, modePath, types.StringUnknown())...)
	case config.TenantedDeploymentMode.IsNull() && exists:
		planned := accountTenantedMode(core.TenantedDeploymentMode(state.TenantedDeploymentMode.ValueString()), hasMembers)
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, modePath, string(planned))...)
	}

	if len(state.EnvironmentIDs.Elements()) > 0 && !plan.EnvironmentIDs.IsUnknown() && len(plan.EnvironmentIDs.Elements()) == 0 {
		resp.Diagnostics.AddAttributeWarning(path.Root("environments"), "The certificate can be used in every environment",
			fmt.Sprintf("The certificate %s is limited to %s. A certificate without environments is not disabled: deployments to every environment of the space can use it.", state.ID.ValueString(), strings.Join(expandStringSet(state.EnvironmentIDs), ", ")))
	}
}

func planCertificateIdentity(ctx context.Context, config, plan, state schemas.CertificateModel, exists bool, resp *resource.ModifyPlanResponse) {
	replaces := !exists || plan.CertificateData.IsUnknown() || plan.Password.IsUnknown() || writesCertificateData(plan, state)

	for _, readOnly := range []struct {
		name             string
		configured, held types.String
	}{
		{"archived", config.Archived, state.Archived},
		{"replaced_by", config.ReplacedBy, state.ReplacedBy},
	} {
		attribute := path.Root(readOnly.name)
		switch {
		case readOnly.configured.IsUnknown():
		case !readOnly.configured.IsNull() && readOnly.configured.ValueString() != readOnly.held.ValueString():
			resp.Diagnostics.AddAttributeError(attribute, readOnly.name+" is read only", "Octopus sets this value and ignores one that is sent to it. Remove the attribute.")
		case readOnly.configured.IsNull() && exists && !(replaces && readOnly.held.ValueString() != ""):
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, attribute, readOnly.held)...)
		}
	}

	if !replaces {
		// The certificate stays, and so does everything that Octopus reads from it.
		for _, field := range certificateIdentity {
			if field.get(&config).IsNull() {
				resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(field.name), field.get(&state))...)
			}
		}
		resp.Diagnostics.Append(checkCertificateIdentity(config, state)...)
		return
	}

	if exists && state.Archived.ValueString() != "" {
		resp.Diagnostics.AddWarning("The certificate is unarchived",
			fmt.Sprintf("The certificate %s is archived in Octopus. Octopus only replaces a certificate that is not, so this apply unarchives it. This also happens after the certificate was deleted in Octopus, which brings back the one before it.", state.ID.ValueString()))
	}

	leaf, problem := inspectPEM(plan.CertificateData.ValueString())
	if problem != "" {
		// No path, because Terraform prints the line of the configuration for one.
		resp.Diagnostics.AddWarning("The private key does not belong to the certificate", problem)
	}
	if expected := config.Thumbprint.ValueString(); expected != "" && leaf != "" && !sameThumbprint(expected, leaf) {
		resp.Diagnostics.AddAttributeError(path.Root("thumbprint"), "The certificate has another thumbprint",
			fmt.Sprintf("The thumbprint of certificate_data is %s. Correct thumbprint or certificate_data, or remove thumbprint.", leaf))
	}
}

// inspectPEM answers the thumbprint of the certificate that Octopus uses, which is the first
// one, and says when the private key belongs to another one. It answers nothing for a file it
// cannot read. Octopus also reads PKCS#12 files and encrypted keys.
func inspectPEM(data string) (thumbprint, problem string) {
	rest := []byte(data)
	if !strings.Contains(data, "-----BEGIN") {
		decoded, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(data), ""))
		if err != nil {
			return "", ""
		}
		if certificate, err := x509.ParseCertificate(decoded); err == nil {
			return thumbprintOf(certificate), ""
		}
		if !bytes.Contains(decoded, []byte("-----BEGIN")) {
			return "", ""
		}
		rest = decoded
	}

	var chain []*x509.Certificate
	var key crypto.PublicKey
	for {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			break
		}
		if strings.HasSuffix(block.Type, "CERTIFICATE") {
			certificate, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				return "", ""
			}
			chain = append(chain, certificate)
		} else if public := publicKeyOf(block); public != nil {
			// Octopus uses the last key.
			key = public
		}
	}
	if len(chain) == 0 {
		return "", ""
	}

	belongs := func(certificate *x509.Certificate) bool {
		public, comparable := certificate.PublicKey.(interface{ Equal(crypto.PublicKey) bool })
		return !comparable || public.Equal(key)
	}
	if key != nil && !belongs(chain[0]) {
		problem = "Octopus uses the first certificate in certificate_data, and does not check that the private key belongs to it. No certificate in certificate_data belongs to this private key."
		for _, certificate := range chain[1:] {
			if belongs(certificate) {
				problem = "Octopus uses the first certificate in certificate_data, and does not check that the private key belongs to it. The private key belongs to a later one, so put that one first."
			}
		}
	}
	return thumbprintOf(chain[0]), problem
}

func thumbprintOf(certificate *x509.Certificate) string {
	return fmt.Sprintf("%X", sha1.Sum(certificate.Raw))
}

func publicKeyOf(block *pem.Block) crypto.PublicKey {
	var key any
	var err error
	switch block.Type {
	case "PRIVATE KEY":
		key, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "EC PRIVATE KEY":
		key, err = x509.ParseECPrivateKey(block.Bytes)
	}
	if signer, ok := key.(crypto.Signer); ok && err == nil {
		return signer.Public()
	}
	return nil
}

// checkCertificateIdentity compares what the configuration says about the certificate with
// what Octopus read from it.
func checkCertificateIdentity(config, held schemas.CertificateModel) diag.Diagnostics {
	var diags diag.Diagnostics
	for _, field := range certificateIdentity {
		configured, answered := field.get(&config), field.get(&held)
		if configured.IsNull() || configured.IsUnknown() || sameCertificateValue(field.name, configured, answered) {
			continue
		}
		diags.AddAttributeError(path.Root(field.name), "The certificate has another "+field.name,
			fmt.Sprintf("Octopus reads this value from the certificate, and it is %s. Remove the attribute, or correct it or the certificate.", answered))
	}
	return diags
}

// writesCertificateData tells whether an update has to replace the certificate. It cannot
// without one, which happens with ignore_changes after an import.
func writesCertificateData(plan, state schemas.CertificateModel) bool {
	return plan.CertificateData.ValueString() != "" &&
		(!plan.CertificateData.Equal(state.CertificateData) || !plan.Password.Equal(state.Password))
}

// holdsAnotherCertificate tells whether the certificate in the state was replaced in Octopus.
func holdsAnotherCertificate(state schemas.CertificateModel, held *certificates.CertificateResource) bool {
	return state.CertificateData.ValueString() != "" && state.Thumbprint.ValueString() != "" &&
		(!sameThumbprint(state.Thumbprint.ValueString(), held.Thumbprint) || state.HasPrivateKey.ValueBool() != held.HasPrivateKey)
}

// keepUnnamedCertificateLimits replaces what the configuration leaves out with what Octopus
// holds now. Without it, an update of the name opens the certificate to every environment.
func keepUnnamedCertificateLimits(config schemas.CertificateModel, certificate, current *certificates.CertificateResource) {
	if config.EnvironmentIDs.IsNull() {
		certificate.EnvironmentIDs = current.EnvironmentIDs
	}
	if keepsCertificateTenants(config) {
		certificate.TenantIDs = current.TenantIDs
	}
	if config.TenantedDeploymentMode.IsNull() {
		certificate.TenantedDeploymentMode = accountTenantedMode(current.TenantedDeploymentMode, len(certificate.TenantIDs)+len(certificate.TenantTags) > 0)
	}
	if config.Notes.IsNull() {
		certificate.Notes = current.Notes
	}
}

func keepsCertificateTenants(config schemas.CertificateModel) bool {
	return config.TenantIDs.IsNull() && config.TenantedDeploymentMode.ValueString() != string(core.TenantedDeploymentModeUntenanted)
}

func checkUntenantedCertificate(certificate *certificates.CertificateResource) error {
	if certificate.TenantedDeploymentMode == core.TenantedDeploymentModeUntenanted && len(certificate.TenantIDs)+len(certificate.TenantTags) > 0 {
		return stderrors.New(untenantedCertificateHasUsers)
	}
	return nil
}

// answerPlannedCertificate puts the planned values back for what the configuration leaves
// out. Terraform only accepts what was planned. The next refresh reads the rest.
func answerPlannedCertificate(config, plan schemas.CertificateModel, answer *schemas.CertificateModel) {
	if config.EnvironmentIDs.IsNull() && !plan.EnvironmentIDs.IsUnknown() {
		answer.EnvironmentIDs = plan.EnvironmentIDs
	}
	if keepsCertificateTenants(config) && !plan.TenantIDs.IsUnknown() {
		answer.TenantIDs = plan.TenantIDs
	}
	for _, text := range []struct {
		configured, planned types.String
		answered            *types.String
	}{
		{config.TenantedDeploymentMode, plan.TenantedDeploymentMode, &answer.TenantedDeploymentMode},
		{config.Notes, plan.Notes, &answer.Notes},
		{config.Archived, plan.Archived, &answer.Archived},
		{config.ReplacedBy, plan.ReplacedBy, &answer.ReplacedBy},
	} {
		if text.configured.IsNull() && !text.planned.IsUnknown() {
			*text.answered = text.planned
		}
	}
	for _, field := range certificateIdentity {
		if planned := field.get(&plan); field.get(&config).IsNull() && !planned.IsUnknown() {
			field.set(answer, planned)
		}
	}
}

func certificatePath(client newclient.Client, template, spaceID, id string) (string, error) {
	if spaceID == "" {
		spaceID = client.GetSpaceID()
	}
	return client.URITemplateCache().Expand(template, map[string]any{"spaceId": spaceID, "id": id})
}

func replaceCertificate(client newclient.Client, spaceID, id string, plan schemas.CertificateModel) error {
	address, err := certificatePath(client, certificateReplaceTemplate, spaceID, id)
	if err != nil {
		return err
	}
	replacement := certificates.NewReplacementCertificate(replaceableCertificateData(plan.CertificateData.ValueString()), plan.Password.ValueString())
	_, err = newclient.Post[certificates.CertificateResource](client.HttpSession(), address, replacement)
	return err
}

func unarchiveCertificate(client newclient.Client, spaceID, id string) error {
	address, err := certificatePath(client, certificateUnarchiveTemplate, spaceID, id)
	if err != nil {
		return err
	}
	_, err = newclient.Post[map[string]any](client.HttpSession(), address, map[string]any{})
	return err
}

// certificateCopies answers the archived copies that Octopus made when it replaced a certificate.
func certificateCopies(client newclient.Client, spaceID, id string) ([]*certificates.CertificateResource, error) {
	const pageSize = 500
	var copies []*certificates.CertificateResource
	for skip := 0; ; skip += pageSize {
		page, err := certificates.Get(client, spaceID, certificates.CertificatesQuery{Archived: "true", Skip: skip, Take: pageSize})
		if err != nil {
			return nil, err
		}
		for _, certificate := range page.Items {
			if strings.HasPrefix(strings.ToLower(certificate.GetID()), strings.ToLower(id)+"-r-") {
				copies = append(copies, certificate)
			}
		}
		if len(page.Items) < pageSize {
			return copies, nil
		}
	}
}

// deleteCertificateAndCopies deletes the copies first. As long as there is one, Octopus answers
// a delete by putting the replaced certificate back under the same ID, with its private key,
// and every deployment that used the certificate goes on with the old one.
func deleteCertificateAndCopies(ctx context.Context, client newclient.Client, spaceID, id string) error {
	remove := func(id string) error {
		err := errors.RetryOnTransientFailure(ctx, "deleting certificate "+id, func() error {
			return certificates.DeleteByID(client, spaceID, id)
		})
		if errors.IsNotFound(err) {
			return nil
		}
		return err
	}

	// A copy that is made between the two steps comes back, so look again.
	for attempt := 0; attempt < 3; attempt++ {
		copies, err := certificateCopies(client, spaceID, id)
		if errors.IsNotFound(err) {
			return nil // the space is gone
		}
		if err != nil {
			return err
		}
		for _, replaced := range copies {
			if err := remove(replaced.GetID()); err != nil {
				return err
			}
		}
		if err := remove(id); err != nil {
			return err
		}
		if _, err := certificates.GetByID(client, spaceID, id); err != nil {
			if errors.IsNotFound(err) {
				return nil
			}
			return err
		}
	}
	return fmt.Errorf("Octopus still holds the certificate %s, because somebody replaces it at the same time", id)
}

// warnAboutCopiesInRemovedLimits explains why Octopus is going to refuse to delete an
// environment, tenant or tag that the certificate no longer uses.
func (r *certificateResource) warnAboutCopiesInRemovedLimits(certificate, before *certificates.CertificateResource, spaceID, id string, diags *diag.Diagnostics) {
	limits := func(certificate *certificates.CertificateResource) []string {
		return append(append(append([]string{}, certificate.EnvironmentIDs...), certificate.TenantIDs...), certificate.TenantTags...)
	}
	kept := map[string]bool{}
	for _, member := range lowerAll(limits(certificate)) {
		kept[member] = true
	}
	removed := map[string]bool{}
	for _, member := range limits(before) {
		if !kept[strings.ToLower(member)] {
			removed[member] = true
		}
	}
	if len(removed) == 0 {
		return
	}

	copies, err := certificateCopies(r.Client, spaceID, id)
	if err != nil {
		return // the update itself has succeeded
	}
	for _, replaced := range copies {
		for _, member := range limits(replaced) {
			if removed[member] {
				diags.AddWarning("An archived copy of the certificate still has the old limits",
					fmt.Sprintf("Octopus keeps a copy of each certificate that was replaced. %s still names %s, and Octopus refuses to delete that while the copy exists. Delete the copy in Octopus first when you want to delete it.", replaced.GetID(), member))
				return
			}
		}
	}
}
