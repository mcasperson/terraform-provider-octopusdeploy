package schemas

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The validators in this file fit the Platform Hub Azure Service Principal account. The name
// and the description follow the same rules as every other account, because Account.ChangeName
// and Account.ChangeDescription in Octopus.Core do the trimming and the length checks for all
// of them; the GUIDs, the Azure environment and the two endpoints are the ones this account
// type adds, and the password gets the same treatment as the AWS account's secret key. Every
// message quotes what the local source build (0.0.0-local) answered when the value was sent to
// the create endpoint.

// platformHubAzureServicePrincipalAccountNameValidator refuses the names Octopus trims,
// refuses, or stores in another form. Measured on the local source build: the create handler
// and Account.ChangeName trim the stored name and answer the trimmed value, so a padded name
// ends the apply with an inconsistent result on create and shows a change on every later plan
// after an update; a blank name is refused with "The Name field is required."; a name over 200
// characters counted in UTF-16 code units is refused with "Name is too long. Maximum length is
// 200 characters."; and "all" in any case is refused with "Name must not be called 'all'.". A
// name that is a date and time is stored in another form, for example 01/01/2024 00:00:00.
// Names are unique across the whole instance - Platform Hub accounts are system-scoped -
// ignoring case, and a second account with the same name is refused with "This account name has
// already been used. Please choose a different name.".
type platformHubAzureServicePrincipalAccountNameValidator struct{}

var _ validator.String = platformHubAzureServicePrincipalAccountNameValidator{}

func (platformHubAzureServicePrincipalAccountNameValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, must be at most 200 characters long, must not be \"all\", and must not be a date and time"
}

func (v platformHubAzureServicePrincipalAccountNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubAzureServicePrincipalAccountNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Azure Service Principal Account Name",
			"Attribute name must not be blank; Octopus trims it to nothing and answers \"The Name field is required.\".")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Azure Service Principal Account Name",
			"Attribute name must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "Azure Service Principal Account Name Too Long",
			fmt.Sprintf("Attribute name is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 200 with \"Name is too long. Maximum length is 200 characters.\".", utf16Length(value)))
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Reserved Azure Service Principal Account Name",
			"Attribute name must not be \"all\" in any case; Octopus refuses that name with \"Name must not be called 'all'.\".")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Azure Service Principal Account Name Looks Like a Date",
			fmt.Sprintf("Attribute name is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the name in another way.", value))
	}
}

// platformHubAzureServicePrincipalAccountDescriptionValidator refuses the descriptions Octopus
// trims, refuses, or stores in another form. Measured on the local source build: the description
// is trimmed as it is stored (Account.ChangeDescription) and answered trimmed, so a padded
// description ends the apply with an inconsistent result; a description over 10240 characters
// counted in UTF-16 code units is refused with "The input must not exceed 10240 characters.";
// and a description that is a date and time is stored in another form, for example
// 01/01/2024 00:00:00.
type platformHubAzureServicePrincipalAccountDescriptionValidator struct{}

var _ validator.String = platformHubAzureServicePrincipalAccountDescriptionValidator{}

func (platformHubAzureServicePrincipalAccountDescriptionValidator) Description(context.Context) string {
	return "must not start or end with white space, must be at most 10240 characters long, and must not be a date and time"
}

func (v platformHubAzureServicePrincipalAccountDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubAzureServicePrincipalAccountDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Azure Service Principal Account Description",
			"Attribute description must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.")
	case utf16Length(value) > 10240:
		resp.Diagnostics.AddAttributeError(req.Path, "Azure Service Principal Account Description Too Long",
			fmt.Sprintf("Attribute description is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than 10240 with \"The input must not exceed 10240 characters.\".", utf16Length(value)))
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, "Azure Service Principal Account Description Looks Like a Date",
			fmt.Sprintf("Attribute description is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the description in another way.", value))
	}
}

// The GUID format the server's AzureServicePrincipalAccountValidator requires of the
// subscription, application and tenant id - the same format AzureOidcAccountValidator requires
// of the ids of that account type, answered with the same message: "^[A-F0-9]{8}(?:-[A-F0-9]{4}){3}-[A-F0-9]{12}$",
// ignoring case, refused with "Subscription ID should be a GUID in the format
// 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'." and the matching text for the other two. The regex
// is the one the Azure OpenID Connect account validators use, because the server rule is the
// same for both account types.
var azureServicePrincipalGuid = azureOIDCGuid

// platformHubAzureServicePrincipalAccountGuidValidator refuses the ids that are not the GUID
// format Octopus requires, and the ones Octopus trims. Measured on the local source build: the
// details mapper trims all three ids as it stores them, so a padded GUID ends the apply with an
// inconsistent result, and a value that is not a GUID is refused with the message above. A value
// with an Octopus expression is only known when a step runs, so it is not shape-checked here.
type platformHubAzureServicePrincipalAccountGuidValidator struct {
	attribute string
	label     string
}

var _ validator.String = platformHubAzureServicePrincipalAccountGuidValidator{}

func (v platformHubAzureServicePrincipalAccountGuidValidator) Description(context.Context) string {
	return "must be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx', must not start or end with white space, and must not be a date and time"
}

func (v platformHubAzureServicePrincipalAccountGuidValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubAzureServicePrincipalAccountGuidValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	trimmed := strings.TrimSpace(value)
	switch {
	case trimmed == "":
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Blank Azure Service Principal Account %s", v.label),
			fmt.Sprintf("Attribute %s must not be blank; Octopus refuses it with \"%s ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'\".", v.attribute, v.label))
		return
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Padded Azure Service Principal Account %s", v.label),
			fmt.Sprintf("Attribute %s must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.", v.attribute))
		return
	case strings.Contains(trimmed, "#{"):
		// A value with an Octopus expression is only known when a step runs.
		return
	case !azureServicePrincipalGuid.MatchString(trimmed):
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Invalid Azure Service Principal Account %s", v.label),
			fmt.Sprintf("Attribute %s is %q, which is not a GUID. Octopus refuses it with \"%s ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'\".", v.attribute, value, v.label))
	}
}

// platformHubAzureServicePrincipalAccountTextValidator refuses the texts of the Azure
// environment and the two endpoints that Octopus trims or stores in another form. Measured on
// the local source build: the details mapper trims both as it stores them
// (AzureServicePrincipalAccountDetailsMapper.CreateModel) and answers the trimmed value, so a
// padded value ends the apply with an inconsistent result; a value that is a date and time is
// stored in another form, for example 01/01/2024 00:00:00; and a blank one is stored as nothing,
// which differs from the blank the configuration wrote.
type platformHubAzureServicePrincipalAccountTextValidator struct {
	attribute string
	label     string
	blankHint string
}

var _ validator.String = platformHubAzureServicePrincipalAccountTextValidator{}

func (v platformHubAzureServicePrincipalAccountTextValidator) Description(context.Context) string {
	return "must not be blank, must not start or end with white space, and must not be a date and time"
}

func (v platformHubAzureServicePrincipalAccountTextValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v platformHubAzureServicePrincipalAccountTextValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Blank Azure Service Principal Account %s", v.label),
			fmt.Sprintf("Attribute %s must not be blank; %s", v.attribute, v.blankHint))
		return
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Padded Azure Service Principal Account %s", v.label),
			fmt.Sprintf("Attribute %s must not have leading or trailing white space; Octopus trims it as it stores it and answers the trimmed value, so the apply would end with an inconsistent result or every later plan would show a change. Use trimspace() to remove it.", v.attribute))
		return
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Azure Service Principal Account %s Looks Like a Date", v.label),
			fmt.Sprintf("Attribute %s is a date and time such as %q. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, which differs from the configuration. Write the value in another way.", v.attribute, value))
	}
}

var (
	azureServicePrincipalAzureEnvironmentValidator           = platformHubAzureServicePrincipalAccountTextValidator{attribute: "azure_environment", label: "Azure Environment", blankHint: "leave the attribute out to let Octopus use the Azure Cloud endpoints; naming one makes Octopus keep the account as an isolated environment and refuse it without both base URIs."}
	azureServicePrincipalAuthenticationEndpointValidator     = platformHubAzureServicePrincipalAccountTextValidator{attribute: "authentication_endpoint", label: "Active Directory Endpoint", blankHint: "leave the attribute out to let Octopus use the default endpoint of the Azure environment."}
	azureServicePrincipalResourceManagementEndpointValidator = platformHubAzureServicePrincipalAccountTextValidator{attribute: "resource_management_endpoint", label: "Resource Management Endpoint", blankHint: "leave the attribute out to let Octopus use the default endpoint of the Azure environment."}
)

// platformHubAzureServicePrincipalSubscriptionIDValidator, platformHubAzureServicePrincipalApplicationIDValidator and
// platformHubAzureServicePrincipalTenantIDValidator check the three ids with the same GUID rule; the
// label and the message are the ones the server answers for each of them.
var (
	platformHubAzureServicePrincipalSubscriptionIDValidator = platformHubAzureServicePrincipalAccountGuidValidator{attribute: "subscription_id", label: "Subscription ID"}
	platformHubAzureServicePrincipalApplicationIDValidator  = platformHubAzureServicePrincipalAccountGuidValidator{attribute: "application_id", label: "Application ID"}
	platformHubAzureServicePrincipalTenantIDValidator       = platformHubAzureServicePrincipalAccountGuidValidator{attribute: "tenant_id", label: "Tenant ID"}
)

// platformHubAzureServicePrincipalPasswordValidator refuses the passwords that make the
// credential useless, and warns about the ones Octopus stores but a deployment then refuses.
// Measured on the local source build: Octopus stores a password of only white space (measured: a
// password of three spaces is accepted and stored), and every Azure sign-in with it then fails;
// an empty password is stored the same way. A password with white space around it is stored
// exactly as written, so a line break at the end, as file() returns it, makes the credential
// useless - the plan warns, as it does for the AWS account's secret key. A password that is a
// date and time is stored in another form, which no plan can show because Octopus never returns
// the password. The diagnostics hold no attribute path for the password itself, because
// Terraform would then print the line of the configuration, and that line holds the password.
type platformHubAzureServicePrincipalPasswordValidator struct{}

var _ validator.String = platformHubAzureServicePrincipalPasswordValidator{}

func (platformHubAzureServicePrincipalPasswordValidator) Description(context.Context) string {
	return "must not be blank, and should not start or end with white space or be a date and time"
}

func (v platformHubAzureServicePrincipalPasswordValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubAzureServicePrincipalPasswordValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddError("Blank Azure Service Principal Account Password",
			"Attribute password must not be blank; Octopus stores a password of only white space, and every Azure sign-in with it then fails.")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddWarning("The password starts or ends with white space",
			"Attribute password has white space around it. Octopus stores the password exactly as it is written, including the white space, so Azure sign-ins with it are refused. A line break at the end often comes from file(). Use trimspace() to remove it.")
	case internal.OctopusDate.MatchString(value):
		resp.Diagnostics.AddError("Azure Service Principal Account Password Looks Like a Date",
			"Attribute password is a date and time. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, and the stored password is not the one configured. Octopus never returns the password, so no plan can show the difference.")
	}
}
