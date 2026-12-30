package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The validators in this file fit the Platform Hub Azure OpenID Connect account. The name
// and the description follow the same rules as every other account, because Account.ChangeName
// and Account.ChangeDescription in Octopus.Core do the trimming and the length checks for all
// of them; the GUIDs, the audience and the endpoints are the ones this account type adds.
// Every message quotes what the local source build (0.0.0-local) answered when the value was
// sent to the create endpoint.

// platformHubAzureOIDCAccountNameValidator refuses the names Octopus trims, refuses, or stores
// in another form. Measured on the local source build: the create handler and
// Account.ChangeName trim the stored name and answer the trimmed value, so a padded name ends
// the apply with an inconsistent result on create and shows a change on every later plan after
// an update; a blank name is refused with "The Name field is required."; a name over 200
// characters counted in UTF-16 code units is refused; and "all" in any case is refused with
// "Name must not be called 'all'.". A name that is a date and time is stored in another form,
// for example 01/01/2024 00:00:00. Names are unique across the whole instance - Platform Hub
// accounts are system-scoped - ignoring case, and a second account with the same name is
// refused with "This account name has already been used. Please choose a different name.".
type platformHubAzureOIDCAccountNameValidator struct{}

var _ validator.String = platformHubAzureOIDCAccountNameValidator{}

func (platformHubAzureOIDCAccountNameValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, must be at most 200 characters long, must not be \"all\", and must not be a date and time"
}

func (v platformHubAzureOIDCAccountNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubAzureOIDCAccountNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Azure OIDC Account Name",
			"Attribute name must not be blank; Octopus trims it to nothing and answers \"The Name field is required.\".")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Azure OIDC Account Name",
			"Attribute name must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "Azure OIDC Account Name Too Long",
			fmt.Sprintf("Attribute name is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 200.", utf16Length(value)))
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Reserved Azure OIDC Account Name",
			"Attribute name must not be \"all\" in any case; Octopus refuses that name with \"Name must not be called 'all'.\".")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Azure OIDC Account Name Looks Like a Date",
			fmt.Sprintf("Attribute name is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the name in another way.", value))
	}
}

// platformHubAzureOIDCAccountDescriptionValidator refuses the descriptions Octopus trims,
// refuses, or stores in another form. Measured on the local source build: the description is
// trimmed as it is stored (Account.ChangeDescription) and answered trimmed, so a padded
// description ends the apply with an inconsistent result; a description over 10240 characters
// counted in UTF-16 code units is refused with "The input must not exceed 10240 characters.";
// and a description that is a date and time is stored in another form, for example
// 01/01/2024 00:00:00.
type platformHubAzureOIDCAccountDescriptionValidator struct{}

var _ validator.String = platformHubAzureOIDCAccountDescriptionValidator{}

func (platformHubAzureOIDCAccountDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space, must be at most 10240 characters long, and must not be a date and time"
}

func (v platformHubAzureOIDCAccountDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubAzureOIDCAccountDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Azure OIDC Account Description",
			"Attribute description must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 10240:
		resp.Diagnostics.AddAttributeError(req.Path, "Azure OIDC Account Description Too Long",
			fmt.Sprintf("Attribute description is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 10240 with \"The input must not exceed 10240 characters.\".", utf16Length(value)))
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Azure OIDC Account Description Looks Like a Date",
			fmt.Sprintf("Attribute description is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the description in another way.", value))
	}
}

// The GUID format the server's AzureOidcAccountValidator requires of the subscription, the
// application and the tenant id: "^[A-F0-9]{8}(?:-[A-F0-9]{4}){3}-[A-F0-9]{12}$", ignoring
// case, refused with "Subscription ID should be a GUID in the format
// 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'." and the matching text for the other two.
var azureOIDCGuid = regexp.MustCompile(`^[A-Fa-f0-9]{8}(?:-[A-Fa-f0-9]{4}){3}-[A-Fa-f0-9]{12}$`)

// platformHubAzureOIDCAccountGuidValidator refuses the ids that are not the GUID format
// Octopus requires, and the ones Octopus trims or stores in another form. Measured on the
// local source build: the details mapper trims all three ids as it stores them, so a padded
// GUID ends the apply with an inconsistent result, and a value that is not a GUID is refused
// with the message above. A value with an Octopus expression is only known when a step runs,
// so it is not shape-checked here.
type platformHubAzureOIDCAccountGuidValidator struct {
	attribute string
	label     string
}

var _ validator.String = platformHubAzureOIDCAccountGuidValidator{}

func (v platformHubAzureOIDCAccountGuidValidator) Description(context.Context) string {
	return "must be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx', must not start or end with white space, and must not be a date and time"
}

func (v platformHubAzureOIDCAccountGuidValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubAzureOIDCAccountGuidValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	trimmed := strings.TrimSpace(value)
	switch {
	case trimmed == "":
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Blank Azure OIDC Account %s", v.label),
			fmt.Sprintf("Attribute %s must not be blank; Octopus refuses it with \"%s ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'\".", v.attribute, v.label))
		return
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Padded Azure OIDC Account %s", v.label),
			fmt.Sprintf("Attribute %s must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.", v.attribute))
		return
	case strings.Contains(trimmed, "#{"):
		// A value with an Octopus expression is only known when a step runs.
		return
	case !azureOIDCGuid.MatchString(trimmed):
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Invalid Azure OIDC Account %s", v.label),
			fmt.Sprintf("Attribute %s is %q, which is not a GUID. Octopus refuses it with \"%s ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'\".", v.attribute, value, v.label))
	}
}

// platformHubAzureOIDCAccountTextValidator refuses the texts of the audience, the Azure
// environment and the two endpoints that Octopus trims, refuses, or stores in another form.
// Measured on the local source build: the details mapper trims all of them as it stores them
// (AzureOidcAccountDetailsMapper.CreateModel) and answers the trimmed value, so a padded value
// ends the apply with an inconsistent result; a value that is a date and time is stored in
// another form, for example 01/01/2024 00:00:00; and a blank one is stored as nothing and
// answered as the empty string or as the default Octopus uses for it, which differs from the
// blank the configuration wrote.
type platformHubAzureOIDCAccountTextValidator struct {
	attribute string
	label     string
	blankHint string
}

var _ validator.String = platformHubAzureOIDCAccountTextValidator{}

func (v platformHubAzureOIDCAccountTextValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, and must not be a date and time"
}

func (v platformHubAzureOIDCAccountTextValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubAzureOIDCAccountTextValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Blank Azure OIDC Account %s", v.label),
			fmt.Sprintf("Attribute %s must not be blank; %s", v.attribute, v.blankHint))
		return
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Padded Azure OIDC Account %s", v.label),
			fmt.Sprintf("Attribute %s must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.", v.attribute))
		return
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Azure OIDC Account %s Looks Like a Date", v.label),
			fmt.Sprintf("Attribute %s is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the value in another way.", v.attribute, value))
	}
}

var (
	azureOIDCAudienceValidator                   = platformHubAzureOIDCAccountTextValidator{attribute: "audience", label: "Audience", blankHint: "leave the attribute out to use the default of api://AzureADTokenExchange, or write the audience of the federated credential in Azure."}
	azureOIDCAzureEnvironmentValidator           = platformHubAzureOIDCAccountTextValidator{attribute: "azure_environment", label: "Azure Environment", blankHint: "leave the attribute out to let Octopus use the Azure Cloud endpoints; naming one makes Octopus keep the account as an isolated environment and refuse it without both base URIs."}
	azureOIDCAuthenticationEndpointValidator     = platformHubAzureOIDCAccountTextValidator{attribute: "authentication_endpoint", label: "Active Directory Endpoint", blankHint: "leave the attribute out to let Octopus use the default endpoint of the Azure environment."}
	azureOIDCResourceManagementEndpointValidator = platformHubAzureOIDCAccountTextValidator{attribute: "resource_management_endpoint", label: "Resource Management Endpoint", blankHint: "leave the attribute out to let Octopus use the default endpoint of the Azure environment."}
)

// platformHubAzureOIDCSubscriptionIDValidator, platformHubAzureOIDCApplicationIDValidator and
// platformHubAzureOIDCTenantIDValidator check the three ids with the same GUID rule; the
// label and the message are the ones the server answers for each of them.
var (
	platformHubAzureOIDCSubscriptionIDValidator = platformHubAzureOIDCAccountGuidValidator{attribute: "subscription_id", label: "Subscription ID"}
	platformHubAzureOIDCApplicationIDValidator  = platformHubAzureOIDCAccountGuidValidator{attribute: "application_id", label: "Application ID"}
	platformHubAzureOIDCTenantIDValidator       = platformHubAzureOIDCAccountGuidValidator{attribute: "tenant_id", label: "Tenant ID"}
)
