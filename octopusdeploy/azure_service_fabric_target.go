package octopusdeploy

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/certificates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const (
	serviceFabricUnsecure          = "Unsecure"
	serviceFabricClientCertificate = "SecureClientCertificate"
	serviceFabricAzureAD           = "SecureAzureAD"

	serviceFabricUserCredential = "UserCredential"

	deploymentTargetsPath = "/api/{spaceId}/machines{/id}"
)

var (
	serviceFabricSecurityModes   = []string{serviceFabricUnsecure, serviceFabricClientCertificate, serviceFabricAzureAD}
	serviceFabricCredentialTypes = []string{"ClientCredential", serviceFabricUserCredential}
)

// serviceFabricTarget adds the default worker pool to the target of the client library,
// which does not know that this kind of endpoint has one. A write without it removes it.
type serviceFabricTarget struct {
	*machines.DeploymentTarget
	DefaultWorkerPoolID string
}

func (t *serviceFabricTarget) endpoint() *machines.AzureServiceFabricEndpoint {
	return t.Endpoint.(*machines.AzureServiceFabricEndpoint)
}

func (t *serviceFabricTarget) MarshalJSON() ([]byte, error) {
	target := *t.DeploymentTarget
	target.Endpoint = struct {
		*machines.AzureServiceFabricEndpoint
		DefaultWorkerPoolID string `json:"DefaultWorkerPoolId,omitempty"`
	}{t.endpoint(), t.DefaultWorkerPoolID}
	return target.MarshalJSON()
}

func (t *serviceFabricTarget) UnmarshalJSON(content []byte) error {
	var document map[string]json.RawMessage
	if err := json.Unmarshal(content, &document); err != nil {
		return err
	}

	var endpoint map[string]interface{}
	if err := json.Unmarshal(document["Endpoint"], &endpoint); err == nil && endpoint["CommunicationStyle"] == "AzureServiceFabricCluster" {
		t.DefaultWorkerPoolID, _ = endpoint["DefaultWorkerPoolId"].(string)

		// Octopus stores any number for these two and answers it as a number, which the
		// client library cannot read. Nothing could be planned or destroyed then.
		for _, name := range []string{"SecurityMode", "AadCredentialType"} {
			if number, ok := endpoint[name].(float64); ok {
				endpoint[name] = fmt.Sprint(number)
			}
		}
		if document["Endpoint"], err = json.Marshal(endpoint); err != nil {
			return err
		}
		if content, err = json.Marshal(document); err != nil {
			return err
		}
	}

	t.DeploymentTarget = &machines.DeploymentTarget{}
	return t.DeploymentTarget.UnmarshalJSON(content)
}

func getServiceFabricTarget(client *client.Client, spaceID string, id string) (*serviceFabricTarget, error) {
	return newclient.GetByID[serviceFabricTarget](client, deploymentTargetsPath, spaceID, id)
}

func addServiceFabricTarget(ctx context.Context, client *client.Client, target *serviceFabricTarget) (*serviceFabricTarget, error) {
	return writeServiceFabricTarget(ctx, target, func() (*serviceFabricTarget, error) {
		return newclient.Add[serviceFabricTarget](client, deploymentTargetsPath, target.SpaceID, target)
	})
}

func updateServiceFabricTarget(ctx context.Context, client *client.Client, target *serviceFabricTarget) (*serviceFabricTarget, error) {
	return writeServiceFabricTarget(ctx, target, func() (*serviceFabricTarget, error) {
		return newclient.Update[serviceFabricTarget](client, deploymentTargetsPath, target.SpaceID, target.GetID(), target)
	})
}

func writeServiceFabricTarget(ctx context.Context, target *serviceFabricTarget, write func() (*serviceFabricTarget, error)) (*serviceFabricTarget, error) {
	var written *serviceFabricTarget
	_, err := writeDeploymentTarget(ctx, target.DeploymentTarget, func(*machines.DeploymentTarget) (_ *machines.DeploymentTarget, err error) {
		written, err = write()
		return nil, err
	})
	return written, err
}

// serviceFabricSetting is a text of the target that stays as it is in Octopus when the
// configuration leaves it out.
type serviceFabricSetting struct {
	attribute string
	// The security modes that use it. Without any, all of them do.
	modes []string
	value func(*serviceFabricTarget) *string
}

var serviceFabricSettings = []serviceFabricSetting{
	{"aad_credential_type", nil, func(t *serviceFabricTarget) *string { return &t.endpoint().AadCredentialType }},
	{"aad_user_credential_username", []string{serviceFabricAzureAD}, func(t *serviceFabricTarget) *string { return &t.endpoint().AadUserCredentialUsername }},
	{"certificate_store_location", []string{serviceFabricClientCertificate}, func(t *serviceFabricTarget) *string { return &t.endpoint().CertificateStoreLocation }},
	{"certificate_store_name", []string{serviceFabricClientCertificate}, func(t *serviceFabricTarget) *string { return &t.endpoint().CertificateStoreName }},
	{"client_certificate_variable", []string{serviceFabricClientCertificate}, func(t *serviceFabricTarget) *string { return &t.endpoint().ClientCertificateVariable }},
	{"default_worker_pool_id", nil, func(t *serviceFabricTarget) *string { return &t.DefaultWorkerPoolID }},
	{"server_certificate_thumbprint", []string{serviceFabricClientCertificate, serviceFabricAzureAD}, func(t *serviceFabricTarget) *string { return &t.endpoint().ServerCertificateThumbprint }},
}

// isUnusedAfter says whether a new security mode has no use for the setting. The portal
// clears the credentials of the previous mode as well: a client certificate that stays
// behind stops every deployment to the target once it is deleted, also to an unsecured one.
func (s serviceFabricSetting) isUnusedAfter(currentMode string, mode string) bool {
	return len(s.modes) > 0 && mode != currentMode && !slices.Contains(s.modes, mode)
}

// isOption says that Octopus always holds a value, so that an empty one means "left out".
func (s serviceFabricSetting) isOption() bool {
	return s.attribute == "aad_credential_type"
}

// configuredText returns the trimmed text of an attribute. It is not named when the
// configuration leaves it out, and not known when it is only known during the apply.
func configuredText(config cty.Value, name string) (text string, named bool, known bool) {
	value := configuredValue(config, name)
	switch {
	case !value.IsKnown():
		return "", true, false
	case value.IsNull():
		return "", false, true
	default:
		return strings.TrimSpace(value.AsString()), true, true
	}
}

// canonicalOption returns the spelling of Octopus, which ignores case and white space.
func canonicalOption(options []string, text string) string {
	text = strings.TrimSpace(text)
	for _, option := range options {
		if strings.EqualFold(option, text) {
			return option
		}
	}
	return text
}

// configuredOption reads security_mode and aad_credential_type. An empty one counts as
// left out, so that it cannot switch off the security of an existing target.
func configuredOption(config cty.Value, name string, options []string) (option string, named bool, known bool) {
	text, named, known := configuredText(config, name)
	return canonicalOption(options, text), named && (text != "" || !known), known
}

// keepUnnamedServiceFabricValues replaces what the configuration does not name with what
// Octopus holds now. The state is as old as the plan: a target that was secured since
// would be connected to without security again.
func keepUnnamedServiceFabricValues(config cty.Value, target *serviceFabricTarget, current *serviceFabricTarget) {
	keepUnnamedTargetValues(config, target.DeploymentTarget, current.DeploymentTarget)

	currentMode := current.endpoint().SecurityMode
	if _, named, _ := configuredOption(config, "security_mode", serviceFabricSecurityModes); !named {
		target.endpoint().SecurityMode = currentMode
	}
	for _, setting := range serviceFabricSettings {
		text, named, _ := configuredText(config, setting.attribute)
		switch {
		case named && text == "" && !setting.isOption():
			// The SDK answers the value of the state for an empty text.
			*setting.value(target) = ""
		case named && text != "":
		case setting.isUnusedAfter(currentMode, target.endpoint().SecurityMode):
			*setting.value(target) = ""
		default:
			*setting.value(target) = *setting.value(current)
		}
	}
}

// keepUnknownServiceFabricPassword keeps a password that neither the configuration nor the
// state knows, such as after an import. It must not follow the target to another cluster,
// because the cluster decides where Octopus signs in with it.
func keepUnknownServiceFabricPassword(d *schema.ResourceData, target *serviceFabricTarget, current *serviceFabricTarget) error {
	held := current.endpoint().AadUserCredentialPassword
	if held == nil || !held.HasValue || target.endpoint().SecurityMode != serviceFabricAzureAD || !configuredValue(d.GetRawConfig(), "aad_user_credential_password").IsNull() {
		return nil
	}
	if known, _ := d.GetChange("aad_user_credential_password"); known.(string) != "" {
		return nil
	}
	if target.endpoint().ConnectionEndpoint != current.endpoint().ConnectionEndpoint {
		return fmt.Errorf("connection_endpoint changes, and Octopus holds a password for the target that Terraform does not know: set aad_user_credential_password, so that the stored password is not used for another cluster")
	}
	target.endpoint().AadUserCredentialPassword = &core.SensitiveValue{HasValue: true}
	return nil
}

// planAzureServiceFabricClusterDeploymentTarget refuses what Octopus refuses during the
// apply, and shows the settings that an update clears.
func planAzureServiceFabricClusterDeploymentTarget(ctx context.Context, d *schema.ResourceDiff, m interface{}) error {
	config := d.GetRawConfig()
	isNew := d.Id() == "" || movesToAnotherSpace(d)
	held := func(name string) string {
		if isNew {
			return ""
		}
		value, _ := d.GetChange(name)
		return value.(string)
	}

	mode, modeNamed, modeKnown := configuredOption(config, "security_mode", serviceFabricSecurityModes)
	if current, _ := d.GetChange("security_mode"); movesToAnotherSpace(d) && !modeNamed && current.(string) != serviceFabricUnsecure {
		return fmt.Errorf("a new space_id replaces the deployment target %s, and the new one would connect without security, because only Octopus holds the security_mode %s: name security_mode in the configuration", d.Id(), current)
	}
	if !modeNamed {
		if mode = held("security_mode"); mode == "" {
			mode = serviceFabricUnsecure
		}
	}

	if !isNew {
		for _, setting := range serviceFabricSettings {
			text, named, known := configuredText(config, setting.attribute)
			if held(setting.attribute) == "" || !known || text != "" || setting.isOption() {
				continue
			}
			var err error
			switch {
			case named || modeKnown && setting.isUnusedAfter(held("security_mode"), mode):
				err = d.SetNew(setting.attribute, "")
			case !modeKnown && len(setting.modes) > 0:
				// The mode decides whether it stays.
				err = d.SetNewComputed(setting.attribute)
			}
			if err != nil {
				return err
			}
		}
	}

	if modeKnown {
		missing := func(name string) bool {
			text, named, known := configuredText(config, name)
			// A password that is left out is removed, and everything else stays.
			if !named && name != "aad_user_credential_password" {
				text = held(name)
			}
			return known && text == ""
		}
		credentialType, typeNamed, typeKnown := configuredOption(config, "aad_credential_type", serviceFabricCredentialTypes)
		if !typeNamed {
			credentialType = held("aad_credential_type")
		}
		_, passwordNamed, _ := configuredText(config, "aad_user_credential_password")
		// After an import, Octopus holds a password that is not in the state.
		unknownPassword := !passwordNamed && !isNew && held("security_mode") == serviceFabricAzureAD && held("aad_user_credential_password") == ""

		if err := checkServiceFabricCredentials(mode, missing, !typeKnown || credentialType == serviceFabricUserCredential, unknownPassword); err != nil {
			return err
		}
	}
	return planTenantScope(ctx, d, m)
}

func checkServiceFabricCredentials(mode string, missing func(string) bool, isUserCredential bool, unknownPassword bool) error {
	required := func(names ...string) error {
		for _, name := range names {
			if missing(name) {
				return fmt.Errorf("%s is required when security_mode is %s", name, mode)
			}
		}
		return nil
	}
	switch mode {
	case serviceFabricClientCertificate:
		return required("server_certificate_thumbprint", "client_certificate_variable")
	case serviceFabricAzureAD:
		if !isUserCredential {
			return fmt.Errorf("aad_credential_type must be %s when security_mode is %s", serviceFabricUserCredential, mode)
		}
		if err := required("server_certificate_thumbprint", "aad_user_credential_username"); err != nil || unknownPassword {
			return err
		}
		return required("aad_user_credential_password")
	}
	return nil
}

// checkServiceFabricTarget repeats the checks of the plan with the values that are only
// known now, and returns what Octopus stores but does not use or cannot use.
func checkServiceFabricTarget(client *client.Client, d *schema.ResourceData, target *serviceFabricTarget) (diag.Diagnostics, error) {
	config, endpoint := d.GetRawConfig(), target.endpoint()
	if err := checkConfiguredTenantedMode(config, target.DeploymentTarget); err != nil {
		return nil, err
	}
	for _, name := range []string{"aad_client_credential_secret", "aad_user_credential_password"} {
		if text, _, _ := configuredText(config, name); octopusDate.MatchString(text) {
			// Without the value, because it is a secret.
			return nil, fmt.Errorf("%s looks like a date and time, and Octopus stores such a text in another form", name)
		}
	}
	password := endpoint.AadUserCredentialPassword
	missing := func(name string) bool {
		switch name {
		case "aad_user_credential_password":
			return password == nil || !password.HasValue
		case "aad_user_credential_username":
			return endpoint.AadUserCredentialUsername == ""
		case "client_certificate_variable":
			return endpoint.ClientCertificateVariable == ""
		default:
			return endpoint.ServerCertificateThumbprint == ""
		}
	}
	if err := checkServiceFabricCredentials(endpoint.SecurityMode, missing, endpoint.AadCredentialType == serviceFabricUserCredential, false); err != nil {
		return nil, err
	}

	workerPoolID, warnings := resolveDefaultWorkerPool(client, target.SpaceID, target.DefaultWorkerPoolID)
	target.DefaultWorkerPoolID = workerPoolID

	certificateID, certificateWarnings := resolveServiceFabricCertificate(client, target.SpaceID, endpoint.ClientCertificateVariable)
	endpoint.ClientCertificateVariable = certificateID
	warnings = append(warnings, certificateWarnings...)

	return append(warnings, warnAboutUnusedServiceFabricCredentials(config, endpoint.SecurityMode)...), nil
}

// resolveServiceFabricCertificate returns the ID of the client certificate as Octopus
// writes it. A step finds the certificate only by its exact ID, although the name of the
// attribute and of the API field say that it is a variable.
func resolveServiceFabricCertificate(client *client.Client, spaceID string, certificateID string) (string, diag.Diagnostics) {
	if certificateID == "" {
		return "", nil
	}
	unusable := func(detail string) diag.Diagnostics {
		return diag.Diagnostics{{Severity: diag.Warning, Summary: "The client certificate of the deployment target cannot be used", Detail: detail}}
	}
	if !certificateIDPattern.MatchString(certificateID) {
		return certificateID, unusable(fmt.Sprintf("client_certificate_variable is %q, but Octopus needs the ID of a certificate in its library, such as Certificates-1. The name of a certificate or of a variable does not work: health checks and deployments to the target fail.", certificateID))
	}
	certificate, err := certificates.GetByID(client, spaceID, certificateID)
	if errors.IsNotFound(err) {
		return certificateID, unusable(fmt.Sprintf("Octopus holds no certificate with the ID %q in the space of the deployment target. Health checks and deployments to the target fail, also when security_mode is %s.", certificateID, serviceFabricUnsecure))
	}
	// Someone who may edit targets may not be allowed to see certificates.
	if err != nil || certificate == nil || !strings.EqualFold(certificate.GetID(), certificateID) {
		return certificateID, nil
	}
	return certificate.GetID(), nil
}

var certificateIDPattern = regexp.MustCompile(`(?i)^certificates-[a-z0-9-]+$`)

// warnAboutUnusedServiceFabricCredentials reports credentials that the configuration names
// and that the security mode does not use. The connection is then less secure than the
// configuration suggests.
func warnAboutUnusedServiceFabricCredentials(config cty.Value, mode string) diag.Diagnostics {
	named := func(names ...string) []string {
		return slices.DeleteFunc(names, func(name string) bool {
			text, _, _ := configuredText(config, name)
			return text == ""
		})
	}

	var warnings diag.Diagnostics
	if mode == serviceFabricUnsecure {
		if unused := named("server_certificate_thumbprint", "client_certificate_variable", "aad_user_credential_username", "aad_user_credential_password"); len(unused) > 0 {
			warnings = append(warnings, diag.Diagnostic{
				Severity: diag.Warning,
				Summary:  "Octopus connects to the cluster without security",
				Detail:   fmt.Sprintf("security_mode is %s, so Octopus does not use %s and does not check the certificate of the cluster. Set security_mode to %s or %s, or remove the credentials.", mode, strings.Join(unused, ", "), serviceFabricClientCertificate, serviceFabricAzureAD),
			})
		}
	}
	if len(named("aad_client_credential_secret")) > 0 {
		warnings = append(warnings, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "The client credential secret is not used",
			Detail:   fmt.Sprintf("Octopus only signs in to Azure AD with aad_credential_type %s, and stores aad_client_credential_secret as plain text that everyone who can see the target can read. Remove it.", serviceFabricUserCredential),
		})
	}
	return warnings
}

// validateOption accepts the spellings that Octopus accepts, except numbers. Octopus stores
// any number as a mode, and connects without security when it does not know it.
func validateOption(options []string) schema.SchemaValidateDiagFunc {
	return func(value interface{}, path cty.Path) diag.Diagnostics {
		text, ok := value.(string)
		if !ok || strings.TrimSpace(text) == "" || slices.Contains(options, canonicalOption(options, text)) {
			return nil
		}
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       fmt.Sprintf("The value must be one of %s", strings.Join(options, ", ")),
			AttributePath: path,
		}}
	}
}

func suppressSameOption(_, oldValue, newValue string, _ *schema.ResourceData) bool {
	return strings.EqualFold(strings.TrimSpace(oldValue), strings.TrimSpace(newValue))
}

var sha1Thumbprint = regexp.MustCompile(`^[0-9A-Fa-f]{40}$`)

// warnAboutThumbprint finds the invisible character that Windows puts in front of a
// thumbprint that is copied from the properties of a certificate, among others.
func warnAboutThumbprint(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	text = strings.TrimSpace(text)
	if !ok || text == "" || strings.Contains(text, "#{") || sha1Thumbprint.MatchString(text) {
		return nil
	}
	return diag.Diagnostics{{
		Severity:      diag.Warning,
		Summary:       "The value is not a certificate thumbprint",
		Detail:        fmt.Sprintf("A thumbprint has 40 hexadecimal digits. Octopus stores %+q without checking it, and then cannot connect to the cluster.", text),
		AttributePath: path,
	}}
}
