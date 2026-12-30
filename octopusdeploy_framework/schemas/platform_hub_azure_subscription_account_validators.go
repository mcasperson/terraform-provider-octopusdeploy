package schemas

import (
	"context"
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"software.sslmate.com/src/go-pkcs12"
)

// The validators in this file fit the Platform Hub Azure Subscription account. The name and the
// description follow the same rules as every other account, because Account.ChangeName and
// Account.ChangeDescription in Octopus.Core do the trimming and the length checks for all of
// them; the subscription id, the management certificate, the Azure environment and the two
// endpoints are the ones this account type adds. Every message quotes what the local source
// build (0.0.0-local) answered when the value was sent to the create endpoint.

// platformHubAzureSubscriptionAccountNameValidator refuses the names Octopus trims, refuses, or
// stores in another form. Measured on the local source build: the create handler and
// Account.ChangeName trim the stored name and answer the trimmed value, so a padded name ends the
// apply with an inconsistent result on create and shows a change on every later plan after an
// update; a blank name is refused with "The Name field is required."; a name over 200 characters
// counted in UTF-16 code units is refused with "Name is too long. Maximum length is 200
// characters."; and "all" in any case is refused with "Name must not be called 'all'.". A name
// that is a date and time is stored in another form, for example 01/01/2024 00:00:00. Names are
// unique across the whole instance - Platform Hub accounts are system-scoped - ignoring case, and
// a second account with the same name is refused with "This account name has already been used.
// Please choose a different name.".
type platformHubAzureSubscriptionAccountNameValidator struct{}

var _ validator.String = platformHubAzureSubscriptionAccountNameValidator{}

func (platformHubAzureSubscriptionAccountNameValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, must be at most 200 characters long, must not be \"all\", and must not be a date and time"
}

func (v platformHubAzureSubscriptionAccountNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubAzureSubscriptionAccountNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Azure Subscription Account Name",
			"Attribute name must not be blank; Octopus trims it to nothing and answers \"The Name field is required.\".")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Azure Subscription Account Name",
			"Attribute name must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "Azure Subscription Account Name Too Long",
			fmt.Sprintf("Attribute name is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 200 with \"Name is too long. Maximum length is 200 characters.\".", utf16Length(value)))
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Reserved Azure Subscription Account Name",
			"Attribute name must not be \"all\" in any case; Octopus refuses that name with \"Name must not be called 'all'.\".")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Azure Subscription Account Name Looks Like a Date",
			fmt.Sprintf("Attribute name is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the name in another way.", value))
	}
}

// platformHubAzureSubscriptionAccountDescriptionValidator refuses the descriptions Octopus trims,
// refuses, or stores in another form. Measured on the local source build: the description is
// trimmed as it is stored (Account.ChangeDescription) and answered trimmed, so a padded
// description ends the apply with an inconsistent result; a description over 10240 characters
// counted in UTF-16 code units is refused with "The input must not exceed 10240 characters."; and
// a description that is a date and time is stored in another form, for example
// 01/01/2024 00:00:00.
type platformHubAzureSubscriptionAccountDescriptionValidator struct{}

var _ validator.String = platformHubAzureSubscriptionAccountDescriptionValidator{}

func (platformHubAzureSubscriptionAccountDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space, must be at most 10240 characters long, and must not be a date and time"
}

func (v platformHubAzureSubscriptionAccountDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubAzureSubscriptionAccountDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Azure Subscription Account Description",
			"Attribute description must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 10240:
		resp.Diagnostics.AddAttributeError(req.Path, "Azure Subscription Account Description Too Long",
			fmt.Sprintf("Attribute description is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 10240 with \"The input must not exceed 10240 characters.\".", utf16Length(value)))
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Azure Subscription Account Description Looks Like a Date",
			fmt.Sprintf("Attribute description is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the description in another way.", value))
	}
}

// The GUID format the server's AzureSubscriptionValidator requires of the subscription id,
// answered with the message "Subscription ID should be a GUID in the format
// 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'.". The same regex the Azure OpenID Connect account
// validators use, because the server rule is the same for both account types.
var azureSubscriptionAccountGuid = azureOIDCGuid

// platformHubAzureSubscriptionAccountSubscriptionIDValidator refuses the subscription ids that
// are not the GUID format Octopus requires, and the ones Octopus trims. Measured on the local
// source build: the details mapper trims the id as it stores it, so a padded GUID ends the apply
// with an inconsistent result, and a value that is not a GUID is refused with the message above.
// A value with an Octopus expression is only known when a step runs, so it is not shape-checked
// here.
type platformHubAzureSubscriptionAccountSubscriptionIDValidator struct{}

var _ validator.String = platformHubAzureSubscriptionAccountSubscriptionIDValidator{}

func (platformHubAzureSubscriptionAccountSubscriptionIDValidator) Description(context.Context) string {
	return "must be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx', must not start or end with white space, and must not be a date and time"
}

func (v platformHubAzureSubscriptionAccountSubscriptionIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubAzureSubscriptionAccountSubscriptionIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	trimmed := strings.TrimSpace(value)
	switch {
	case trimmed == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Azure Subscription Account Subscription ID",
			"Attribute subscription_id must not be blank; Octopus refuses it with \"Subscription ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'.\".")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Azure Subscription Account Subscription ID",
			fmt.Sprintf("Attribute subscription_id must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it."))
	case strings.Contains(trimmed, "#{"):
		// A value with an Octopus expression is only known when a step runs.
		return
	case !azureSubscriptionAccountGuid.MatchString(trimmed):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Azure Subscription Account Subscription ID",
			fmt.Sprintf("Attribute subscription_id is %q, which is not a GUID. Octopus refuses it with \"Subscription ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'.\".", value))
	}
}

// platformHubAzureSubscriptionAccountSlugValidator refuses the slugs Octopus refuses. Measured on
// the local source build: Account.ChangeSlug runs Ensure.SlugIsValid, whose regex is
// ^[a-z0-9]+(?:-[a-z0-9]+)*$ - lower-case letters, numbers and dashes between them - and a slug
// that does not match is refused with "Invalid slug '<slug>', slugs can only contain lowercase
// letters, numbers, and dashes.". Slugs are unique across the whole instance
// ("An account with this slug already exists. Please choose a different slug."), which no plan
// can check. Octopus derives one from the name when the attribute is left out, and keeps the
// stored slug when the account is renamed.
// The server's own slug pattern, the [Slug] validation attribute and Ensure.SlugIsValid.
var azureSubscriptionAccountSlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type platformHubAzureSubscriptionAccountSlugValidator struct{}

var _ validator.String = platformHubAzureSubscriptionAccountSlugValidator{}

func (platformHubAzureSubscriptionAccountSlugValidator) Description(context.Context) string {
	return "must contain only lower-case letters, numbers and dashes between them"
}

func (v platformHubAzureSubscriptionAccountSlugValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubAzureSubscriptionAccountSlugValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}

	// The server's own slug pattern, Ensure.SlugIsValid.
	if !azureSubscriptionAccountSlugPattern.MatchString(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Azure Subscription Account Slug",
			fmt.Sprintf("Attribute slug is %q. Octopus only accepts lower-case letters, numbers and dashes between them, and answers \"Invalid slug '%s', slugs can only contain lowercase letters, numbers, and dashes.\".", value, value))
	}
}

// The certificate checks. Measured on the local source build: a whitespace-only certificate ends
// the create in a NullReferenceException (500), because CreatePlatformHubAccountCommandHandler
// maps the request before AzureSubscriptionCertificateHelpers.PopulateCertificateIfNeeded and the
// mapper dereferences the null existing account when CertificateBytes has no content; a value that
// is not base64 answers a 500 from Convert.FromBase64String; a PFX without a private key is
// refused with "The X509 Certificate file lacks the private key. Please provide a file that
// includes the private key." (400); and a password-protected PFX answers a 500 with "Unable to
// load X509 Certificate file. The provided certificate or password may be invalid.", because
// CertificateEncoder loads the archive with a null password. Octopus loads the base64 with
// Convert.FromBase64String, which ignores white space, so line breaks are allowed.
var base64Whitespace = strings.NewReplacer(" ", "", "\t", "", "\n", "", "\r", "", "\v", "", "\f", "")

// platformHubAzureSubscriptionAccountCertificateValidator refuses the certificates Octopus cannot
// load: a blank one, one that is not base64, one that is not a PKCS#12 (PFX) archive, one that
// holds no private key, and one that is protected with a password. The archive is decoded here so
// that every one of those is refused while planning, with a message naming the attribute, instead
// of ending the apply in a 500 or a bare 400. The diagnostics hold no attribute path for the
// certificate content itself, because Terraform would then print the line of the configuration,
// and that line holds the private key.
type platformHubAzureSubscriptionAccountCertificateValidator struct{}

var _ validator.String = platformHubAzureSubscriptionAccountCertificateValidator{}

func (platformHubAzureSubscriptionAccountCertificateValidator) Description(context.Context) string {
	return "must be a base64 encoded PKCS#12 (PFX) file that includes the private key and has no password"
}

func (v platformHubAzureSubscriptionAccountCertificateValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubAzureSubscriptionAccountCertificateValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if strings.TrimSpace(value) == "" {
		resp.Diagnostics.AddError("Blank Azure Subscription Account Certificate",
			"Attribute certificate must not be blank. Octopus cannot generate a certificate for a Platform Hub account: the create handler maps the request before it generates one, so a blank certificate ends the create in a NullReferenceException (500).")
		return
	}

	raw, err := base64.StdEncoding.DecodeString(base64Whitespace.Replace(value))
	if err != nil || len(raw) == 0 {
		resp.Diagnostics.AddError("Azure Subscription Account Certificate Is Not Base64",
			"Attribute certificate is not a base64 encoded file. Octopus decodes it with Convert.FromBase64String, which answers a 500 for a value it cannot decode. Encode the PKCS#12 file with `base64 -w0 file.pfx` or `file()`, and note that line breaks inside the base64 are allowed - Octopus ignores white space.")
		return
	}

	// The archive must load with an empty password and carry a private key, which is what
	// CertificateEncoder.FromBase64String requires of it.
	privateKey, _, _, err := pkcs12.DecodeChain(raw, "")
	switch {
	case err != nil && strings.Contains(err.Error(), "private key missing"):
		resp.Diagnostics.AddError("Azure Subscription Account Certificate Has No Private Key",
			"Attribute certificate holds no private key. Octopus refuses it with \"The X509 Certificate file lacks the private key. Please provide a file that includes the private key.\"; export the PFX with the key, for example `openssl pkcs12 -export -inkey key.pem -in cert.pem -passout pass: -out cert.pfx`.")
	case err != nil:
		resp.Diagnostics.AddError("Azure Subscription Account Certificate Is Not a Passwordless PFX",
			"Attribute certificate could not be read as a PKCS#12 (PFX) archive with no password. Octopus loads the archive with a null password and answers a 500 - \"Unable to load X509 Certificate file. The provided certificate or password may be invalid.\" - for one protected with a password. Re-export it without a password, for example `openssl pkcs12 -export -inkey key.pem -in cert.pem -passout pass: -out cert.pfx`.")
	case privateKey == nil:
		resp.Diagnostics.AddError("Azure Subscription Account Certificate Has No Private Key",
			"Attribute certificate holds no private key. Octopus refuses it with \"The X509 Certificate file lacks the private key. Please provide a file that includes the private key.\"; export the PFX with the key, for example `openssl pkcs12 -export -inkey key.pem -in cert.pem -passout pass: -out cert.pfx`.")
	}
}

// platformHubAzureSubscriptionAccountTextValidator refuses the texts of the Azure environment and
// the two endpoints that Octopus trims or stores in another form. Measured on the local source
// build: the details mapper trims all three as it stores them
// (AzureSubscriptionDetailsMapper.CreateModel) and answers the trimmed value, so a padded value
// ends the apply with an inconsistent result; a value that is a date and time is stored in another
// form, for example 01/01/2024 00:00:00, and a date-and-time environment ends the write in a 400
// from the endpoint validation. A blank value is allowed here, unlike the sibling service
// principal account: the attributes are Optional+Computed with a default of "", and a blank
// environment means the public Azure cloud and a blank endpoint means Octopus uses the default of
// the environment. Naming an environment while an endpoint is blank is refused by Octopus with a
// 400, which the schema description states.
type platformHubAzureSubscriptionAccountTextValidator struct {
	attribute string
	label     string
}

var _ validator.String = platformHubAzureSubscriptionAccountTextValidator{}

func (v platformHubAzureSubscriptionAccountTextValidator) Description(context.Context) string {
	return "must not start or end with white space, and must not be a date and time"
}

func (v platformHubAzureSubscriptionAccountTextValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubAzureSubscriptionAccountTextValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Padded Azure Subscription Account %s", v.label),
			fmt.Sprintf("Attribute %s must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.", v.attribute))
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Azure Subscription Account %s Looks Like a Date", v.label),
			fmt.Sprintf("Attribute %s is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the value in another way.", v.attribute, value))
	}
}

var (
	platformHubAzureSubscriptionAccountAzureEnvironmentValidator   = platformHubAzureSubscriptionAccountTextValidator{attribute: "azure_environment", label: "Azure Environment"}
	platformHubAzureSubscriptionAccountManagementEndpointValidator = platformHubAzureSubscriptionAccountTextValidator{attribute: "management_endpoint", label: "Service Management Endpoint"}
	platformHubAzureSubscriptionAccountStorageSuffixValidator      = platformHubAzureSubscriptionAccountTextValidator{attribute: "storage_endpoint_suffix", label: "Storage Endpoint Suffix"}
)

// platformHubAzureSubscriptionAccountEnvironmentEndpointsValidator refuses an isolated Azure
// environment that names no service management endpoint or no storage endpoint suffix. Measured on
// the local source build: Octopus accepts a blank azure_environment with blank endpoints - the
// public Azure cloud names no environment - but refuses a named environment whose endpoints are
// blank with a 400, "Service Management Endpoint Base URI can't be empty if an isolated Azure
// Environment was selected" and "Service Management Endpoint Suffix can't be empty if an isolated
// Azure Environment was selected". The stringvalidator.AlsoRequires this replaces refused an
// explicitly blank azure_environment whenever the endpoints were left out - which is the valid
// public-cloud configuration - and let a named environment with blank endpoints through to the 400.
type platformHubAzureSubscriptionAccountEnvironmentEndpointsValidator struct{}

var _ validator.String = platformHubAzureSubscriptionAccountEnvironmentEndpointsValidator{}

func (platformHubAzureSubscriptionAccountEnvironmentEndpointsValidator) Description(context.Context) string {
	return "when an isolated Azure environment is named, management_endpoint and storage_endpoint_suffix must be set as well"
}

func (v platformHubAzureSubscriptionAccountEnvironmentEndpointsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubAzureSubscriptionAccountEnvironmentEndpointsValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	// A blank environment is the public Azure cloud, which names no endpoints.
	if strings.TrimSpace(req.ConfigValue.ValueString()) == "" {
		return
	}

	for _, endpoint := range []struct {
		attribute string
		label     string
	}{
		{"management_endpoint", "Service Management Endpoint Base URI"},
		{"storage_endpoint_suffix", "Service Management Endpoint Suffix"},
	} {
		var value types.String
		if diags := req.Config.GetAttribute(ctx, path.Root(endpoint.attribute), &value); diags.HasError() {
			return
		}
		if value.IsUnknown() {
			// The value is not known yet, so the requirement cannot be judged while planning.
			return
		}
		if value.IsNull() || strings.TrimSpace(value.ValueString()) == "" {
			resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Azure Subscription Account Isolated Environment Has No %s", endpoint.label),
				fmt.Sprintf("Attribute azure_environment names an isolated Azure environment, but attribute %s is not set; Octopus refuses the account with \"%s can't be empty if an isolated Azure Environment was selected\". Set %s, or leave azure_environment unset for the public Azure cloud.", endpoint.attribute, endpoint.label, endpoint.attribute))
		}
	}
}
