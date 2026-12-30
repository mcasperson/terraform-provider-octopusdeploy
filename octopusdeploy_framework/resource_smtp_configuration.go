package octopusdeploy_framework

import (
	"context"
	"net/http"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type smtpConfigurationResource struct {
	*Config
}

var _ resource.Resource = &smtpConfigurationResource{}
var _ resource.ResourceWithImportState = &smtpConfigurationResource{}

func NewSmtpConfigurationResource() resource.Resource {
	return &smtpConfigurationResource{}
}

func (r *smtpConfigurationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.SmtpConfigurationResourceName)
}

func (r *smtpConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.SmtpConfigurationSchema{}.GetResourceSchema()
}

func (r *smtpConfigurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *smtpConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *smtpConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.SmtpConfigurationResourceDescription)

	var plan schemas.SmtpConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Octopus refuses a username and password credential naming neither a
	// user nor a password. Updates need no such check: they re-apply the
	// password the state already holds when the plan names none.
	if plan.Credentials != nil && plan.Credentials.CredentialType.ValueString() == schemas.SmtpCredentialTypeUsernamePassword &&
		passwordIsBlank(plan.Credentials.Username) && passwordIsBlank(plan.Credentials.Password) {
		resp.Diagnostics.AddError("username and password credentials need a user or a password",
			"Octopus refuses a username and password credential naming neither a username nor a password.")
		return
	}

	configuration, err := modifySmtpConfiguration(r.Client, smtpConfigurationRequest(&plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create SMTP configuration", err.Error())
		return
	}

	state := schemas.SmtpConfigurationResourceModel{Credentials: plan.Credentials}
	flattenSmtpConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *smtpConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.SmtpConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	configuration, err := getSmtpConfiguration(r.Client)
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}

		resp.Diagnostics.AddError("unable to load SMTP configuration", err.Error())
		return
	}

	// Octopus keeps the singleton document whether or not a server is configured
	// for it, so a configuration without a host is one that has been cleared -
	// in the user interface, or by another resource - rather than one to manage.
	if configuration.SMTPHost == nil || *configuration.SMTPHost == "" {
		resp.State.RemoveResource(ctx)
		return
	}

	flattenSmtpConfiguration(configuration, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the whole configuration, because the modify endpoint replaces
// every property of it rather than the ones the request happens to carry.
func (r *smtpConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.SmtpConfigurationResourceDescription)

	var plan schemas.SmtpConfigurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state schemas.SmtpConfigurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Octopus never returns the password, so the one the state holds is what this
	// resource knows of it. A configuration that no longer names a password keeps
	// the one Octopus holds rather than sending an empty one, which Octopus
	// refuses for a username and password credential.
	if plan.Credentials != nil && passwordIsBlank(plan.Credentials.Password) && state.Credentials != nil {
		credentials := *plan.Credentials
		credentials.Password = state.Credentials.Password
		plan.Credentials = &credentials
	}

	configuration, err := modifySmtpConfiguration(r.Client, smtpConfigurationRequest(&plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to update SMTP configuration", err.Error())
		return
	}

	flattenSmtpConfiguration(configuration, &plan)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete clears the configuration, which is the only thing Octopus offers for
// it: the singleton document itself cannot be removed.
func (r *smtpConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.SmtpConfigurationResourceDescription)

	if err := clearSmtpConfiguration(r.Client); err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			return
		}

		resp.Diagnostics.AddError("unable to clear the SMTP configuration", err.Error())
	}
}

// smtpConfiguration is the SmtpConfigurationResource the SMTP configuration
// endpoints read and write. The resource is a singleton addressed by the fixed
// ID "smtp", and it is system wide, so unlike most Octopus documents it belongs
// to no space.
type smtpConfiguration struct {
	ID            string                 `json:"Id"`
	SMTPHost      *string                `json:"SmtpHost"`
	SMTPPort      int                    `json:"SmtpPort"`
	SendEmailFrom *string                `json:"SendEmailFrom"`
	EnableSsl     bool                   `json:"EnableSsl"`
	Timeout       *int                   `json:"Timeout"`
	Details       *smtpCredentialDetails `json:"Details"`
}

// smtpCredentialDetails is the SmtpCredentialDetailsResource of a
// configuration. Octopus deserialises it into the subclass its CredentialType
// names, and the subclasses share one JSON object, so the properties of all
// three are read and written through this one type.
type smtpCredentialDetails struct {
	CredentialType       string              `json:"CredentialType"`
	SmtpLogin            *string             `json:"SmtpLogin,omitempty"`
	SmtpPassword         *smtpSensitiveValue `json:"SmtpPassword,omitempty"`
	GoogleAudience       *string             `json:"GoogleAudience,omitempty"`
	GoogleServiceAccount *string             `json:"GoogleServiceAccount,omitempty"`
	AzureAudience        *string             `json:"AzureAudience,omitempty"`
	AzureScopes          *string             `json:"AzureScopes,omitempty"`
	AzureClientID        *string             `json:"AzureClientId,omitempty"`
	AzureTenantID        *string             `json:"AzureTenantId,omitempty"`
}

// smtpSensitiveValue is the SensitiveValue Octopus reports a password in. It
// never reports the password itself, only whether one is stored, and it treats a
// NewValue of its own as the password to store and an absent one as an
// instruction to leave the stored password alone.
type smtpSensitiveValue struct {
	HasValue bool    `json:"HasValue"`
	NewValue *string `json:"NewValue,omitempty"`
}

func smtpConfigurationPath() string {
	return "/api/smtpconfiguration"
}

// getSmtpConfiguration reads the SMTP configuration of the instance, which
// Octopus answers whether or not a mail server is configured for it.
func getSmtpConfiguration(client newclient.Client) (*smtpConfiguration, error) {
	return newclient.Get[smtpConfiguration](client.HttpSession(), smtpConfigurationPath())
}

// modifySmtpConfiguration writes a whole configuration. Octopus replaces every
// property of the configuration with the ones the request carries, so a property
// that is left out of the request is cleared.
func modifySmtpConfiguration(client newclient.Client, configuration *smtpConfiguration) (*smtpConfiguration, error) {
	return newclient.Put[smtpConfiguration](client.HttpSession(), smtpConfigurationPath(), configuration)
}

// clearSmtpConfiguration removes the mail server and the credentials of the
// configuration, which is what Octopus does when a modify request names no host.
// A modify request that names a host but no credentials clears the credentials
// alone.
func clearSmtpConfiguration(client newclient.Client) error {
	_, err := modifySmtpConfiguration(client, &smtpConfiguration{})
	return err
}

// smtpConfigurationRequest composes the whole configuration a resource asks for.
// The credentials are left out entirely when the resource names none, which is
// how Octopus is told to drop them.
func smtpConfigurationRequest(model *schemas.SmtpConfigurationResourceModel) *smtpConfiguration {
	configuration := &smtpConfiguration{
		SMTPHost:      smtpStringValue(model.SMTPHost),
		SMTPPort:      int(model.SMTPPort.ValueInt64()),
		SendEmailFrom: smtpStringValue(model.SendEmailFrom),
		EnableSsl:     model.EnableSsl.ValueBool(),
		Timeout:       smtpIntValue(model.Timeout),
	}

	if model.Credentials == nil {
		return configuration
	}

	// Only the fields of the credential type named are sent: Octopus drops
	// the others, so sending them would leave the state disagreeing with
	// the configuration on every plan.
	credentials := &smtpCredentialDetails{
		CredentialType: model.Credentials.CredentialType.ValueString(),
	}
	switch model.Credentials.CredentialType.ValueString() {
	case schemas.SmtpCredentialTypeGoogleOAuth:
		credentials.GoogleAudience = smtpStringValue(model.Credentials.GoogleAudience)
		credentials.GoogleServiceAccount = smtpStringValue(model.Credentials.GoogleServiceAccount)
	case schemas.SmtpCredentialTypeAzureOAuth:
		credentials.AzureAudience = smtpStringValue(model.Credentials.AzureAudience)
		credentials.AzureScopes = smtpStringValue(model.Credentials.AzureScopes)
		credentials.AzureClientID = smtpStringValue(model.Credentials.AzureClientID)
		credentials.AzureTenantID = smtpStringValue(model.Credentials.AzureTenantID)
	}

	// An unknown user is sent as no user at all, which is what Octopus stores for
	// a credential that names none.
	if model.Credentials.CredentialType.ValueString() == schemas.SmtpCredentialTypeUsernamePassword {
		credentials.SmtpLogin = smtpStringValue(model.Credentials.Username)

		// The password is only ever written, never read back, so an absent one
		// leaves the password Octopus holds untouched rather than clearing it,
		// which Octopus refuses to do for a username and password credential.
		if !passwordIsBlank(model.Credentials.Password) {
			password := model.Credentials.Password.ValueString()
			credentials.SmtpPassword = &smtpSensitiveValue{HasValue: true, NewValue: &password}
		}
	}

	configuration.Details = credentials

	return configuration
}

// flattenSmtpConfiguration copies what Octopus reports into a resource model.
// The password is taken from the model that was passed in, because Octopus never
// reports it.
func flattenSmtpConfiguration(configuration *smtpConfiguration, model *schemas.SmtpConfigurationResourceModel) {
	var previous *schemas.SmtpCredentialsResourceModel
	if model != nil {
		previous = model.Credentials
	}

	model.ID = types.StringValue(configuration.ID)
	model.SMTPHost = smtpStringValueFromAPI(configuration.SMTPHost)
	model.SMTPPort = types.Int64Value(int64(configuration.SMTPPort))
	model.SendEmailFrom = smtpStringValueFromAPI(configuration.SendEmailFrom)
	model.EnableSsl = types.BoolValue(configuration.EnableSsl)
	model.Timeout = smtpIntValueFromAPI(configuration.Timeout)

	if configuration.Details == nil {
		model.Credentials = nil
		return
	}

	credentials := &schemas.SmtpCredentialsResourceModel{
		CredentialType:       types.StringValue(configuration.Details.CredentialType),
		Username:             smtpStringValueFromAPI(configuration.Details.SmtpLogin),
		GoogleAudience:       smtpStringValueFromAPI(configuration.Details.GoogleAudience),
		GoogleServiceAccount: smtpStringValueFromAPI(configuration.Details.GoogleServiceAccount),
		AzureAudience:        smtpStringValueFromAPI(configuration.Details.AzureAudience),
		AzureScopes:          smtpStringValueFromAPI(configuration.Details.AzureScopes),
		AzureClientID:        smtpStringValueFromAPI(configuration.Details.AzureClientID),
		AzureTenantID:        smtpStringValueFromAPI(configuration.Details.AzureTenantID),
		Password:             types.StringNull(),
	}

	if previous != nil && configuration.Details.CredentialType == schemas.SmtpCredentialTypeUsernamePassword && !passwordIsBlank(previous.Password) {
		credentials.Password = previous.Password
	}

	model.Credentials = credentials
}

// smtpStringValue reads a configured string, answering nil for the null and
// unknown values that have no counterpart in the API.
func smtpStringValue(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	result := value.ValueString()
	return &result
}

// smtpStringValueFromAPI reads a string Octopus reported, answering null for the
// nil it reports for a property that holds nothing.
func smtpStringValueFromAPI(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}

	return types.StringValue(*value)
}

func smtpIntValue(value types.Int64) *int {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	timeout := int(value.ValueInt64())
	return &timeout
}

func smtpIntValueFromAPI(value *int) types.Int64 {
	if value == nil {
		return types.Int64Null()
	}

	return types.Int64Value(int64(*value))
}

func passwordIsBlank(value types.String) bool {
	return value.IsNull() || value.IsUnknown() || value.ValueString() == ""
}
