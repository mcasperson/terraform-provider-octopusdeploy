package schemas

import (
	"context"
	"math"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

const SmtpConfigurationResourceDescription = "SMTP configuration"

const (
	SmtpConfigurationResourceName   = "smtp_configuration"
	SmtpConfigurationDataSourceName = "smtp_configuration"
)

// The credential types Octopus deserializes the Details property into. The
// converter behind that property refuses any other value, so these are the only
// choices the credential_type attribute accepts.
const (
	SmtpCredentialTypeUsernamePassword = "UsernamePassword"
	SmtpCredentialTypeGoogleOAuth      = "GoogleOAuth"
	SmtpCredentialTypeAzureOAuth       = "AzureOAuth"
)

type SmtpConfigurationResourceModel struct {
	SMTPHost      types.String                  `tfsdk:"smtp_host"`
	SMTPPort      types.Int64                   `tfsdk:"smtp_port"`
	SendEmailFrom types.String                  `tfsdk:"send_email_from"`
	EnableSsl     types.Bool                    `tfsdk:"enable_ssl"`
	Timeout       types.Int64                   `tfsdk:"timeout"`
	Credentials   *SmtpCredentialsResourceModel `tfsdk:"credentials"`

	ResourceModel
}

type SmtpCredentialsResourceModel struct {
	CredentialType       types.String `tfsdk:"credential_type"`
	Username             types.String `tfsdk:"username"`
	Password             types.String `tfsdk:"password"`
	GoogleAudience       types.String `tfsdk:"google_audience"`
	GoogleServiceAccount types.String `tfsdk:"google_service_account"`
	AzureAudience        types.String `tfsdk:"azure_audience"`
	AzureScopes          types.String `tfsdk:"azure_scopes"`
	AzureClientID        types.String `tfsdk:"azure_client_id"`
	AzureTenantID        types.String `tfsdk:"azure_tenant_id"`
}

type SmtpConfigurationDataSourceModel struct {
	ID            types.String                    `tfsdk:"id"`
	SMTPHost      types.String                    `tfsdk:"smtp_host"`
	SMTPPort      types.Int64                     `tfsdk:"smtp_port"`
	SendEmailFrom types.String                    `tfsdk:"send_email_from"`
	EnableSsl     types.Bool                      `tfsdk:"enable_ssl"`
	Timeout       types.Int64                     `tfsdk:"timeout"`
	Credentials   *SmtpCredentialsDataSourceModel `tfsdk:"credentials"`
}

type SmtpCredentialsDataSourceModel struct {
	CredentialType       types.String `tfsdk:"credential_type"`
	Username             types.String `tfsdk:"username"`
	GoogleAudience       types.String `tfsdk:"google_audience"`
	GoogleServiceAccount types.String `tfsdk:"google_service_account"`
	AzureAudience        types.String `tfsdk:"azure_audience"`
	AzureScopes          types.String `tfsdk:"azure_scopes"`
	AzureClientID        types.String `tfsdk:"azure_client_id"`
	AzureTenantID        types.String `tfsdk:"azure_tenant_id"`
}

type SmtpConfigurationSchema struct{}

var _ EntitySchema = SmtpConfigurationSchema{}

func (s SmtpConfigurationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(SmtpConfigurationResourceDescription) + " There is one SMTP configuration per Octopus Deploy instance, it is system wide, so it belongs to no space, and Octopus applies it to every space at once. Octopus replaces the whole configuration with each change, so an attribute left out of this resource is cleared in Octopus as well.",
		Attributes: map[string]resourceSchema.Attribute{
			"credentials": resourceSchema.SingleNestedAttribute{
				Description: "The credentials Octopus authenticates with when it sends mail. Leaving this block out configures an SMTP server that Octopus connects to anonymously, which clears any credentials it holds.",
				Optional:    true,
				Attributes: map[string]resourceSchema.Attribute{
					"azure_audience": resourceSchema.StringAttribute{
						Description: "The Azure audience to authenticate against, which is `https://outlook.office365.com/` for Microsoft 365. Required when `credential_type` is `AzureOAuth`.",
						Optional:    true,
					},
					"azure_client_id": resourceSchema.StringAttribute{
						Description: "The client ID of the Azure application Octopus authenticates as. Required when `credential_type` is `AzureOAuth`.",
						Optional:    true,
					},
					"azure_scopes": resourceSchema.StringAttribute{
						Description: "The scopes to request from Azure, which is `https://outlook.office365.com/.default` for Microsoft 365. Octopus asks Azure for a default scope when this is left out.",
						Optional:    true,
					},
					"azure_tenant_id": resourceSchema.StringAttribute{
						Description: "The tenant the Azure application belongs to. Required when `credential_type` is `AzureOAuth`.",
						Optional:    true,
					},
					"credential_type": resourceSchema.StringAttribute{
						Description: "How Octopus authenticates with the SMTP server, which is `UsernamePassword`, `GoogleOAuth` or `AzureOAuth`. Octopus rejects any other value.",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.OneOf(
								SmtpCredentialTypeUsernamePassword,
								SmtpCredentialTypeGoogleOAuth,
								SmtpCredentialTypeAzureOAuth,
							),
						},
					},
					"google_audience": resourceSchema.StringAttribute{
						Description: "The Google workspace to authenticate against, which is `https://mail.google.com/`. Required when `credential_type` is `GoogleOAuth`; Octopus clears the credentials rather than storing a Google entry that names no workspace.",
						Optional:    true,
					},
					"google_service_account": resourceSchema.StringAttribute{
						Description: "The email address of the Google service account Octopus impersonates. Required when `credential_type` is `GoogleOAuth`; Octopus clears the credentials rather than storing a Google entry that names no service account.",
						Optional:    true,
					},
					"password": resourceSchema.StringAttribute{
						Description: "The password of `username`. Octopus never returns it, so it is kept in the state of this resource and re-applied whenever the configuration is written. Removing it from this resource does not remove it from Octopus, because Octopus refuses to store a username and password credential without a password; removing the whole `credentials` block, or naming another `credential_type`, is what removes the password.",
						Optional:    true,
						Sensitive:   true,
					},
					"username": resourceSchema.StringAttribute{
						Description: "The user Octopus authenticates as, which is empty when it is left out. Octopus trims nothing from it, so surrounding whitespace is stored as it is given.",
						Optional:    true,
					},
				},
				Validators: []validator.Object{
					NewSmtpCredentialsValidator(),
				},
			},
			"enable_ssl": resourceSchema.BoolAttribute{
				Description: "Whether Octopus secures its connection to the SMTP server with TLS. Octopus requires a value for this whenever an SMTP host is given, so it is always written.",
				Required:    true,
			},
			"id": GetIdResourceSchema(),
			"send_email_from": resourceSchema.StringAttribute{
				Description: "The address mail is sent from, which Octopus requires whenever an SMTP host is given. Octopus stores it verbatim, so it must be a plain address with no whitespace or control characters.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					// Octopus treats an address of nothing but whitespace as no
					// address at all and refuses the configuration, so the
					// provider says so before sending it.
					stringvalidator.RegexMatches(
						regexp.MustCompile(`^[^\s\x00-\x1f\x7f]+@[^\s\x00-\x1f\x7f]+$`),
						"must be an address with a local part and a domain, with no whitespace or control characters",
					),
				},
			},
			"smtp_host": resourceSchema.StringAttribute{
				Description: "The host of the SMTP server Octopus sends mail through. Octopus stores it verbatim, so it must be a bare host with no whitespace, `@` or `/`.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					// Octopus reads a host of nothing but whitespace as no host,
					// which clears the whole configuration rather than saving a
					// host it can never reach.
					stringvalidator.RegexMatches(
						regexp.MustCompile(`^[^\s\x00-\x1f\x7f@\/\\]+$`),
						"must be a bare host with no whitespace, control characters, `@` or `/`",
					),
				},
			},
			"smtp_port": resourceSchema.Int64Attribute{
				Description: "The port of the SMTP server Octopus connects to, which it requires whenever an SMTP host is given.",
				Required:    true,
				Validators: []validator.Int64{
					int64validator.Between(1, 65535),
				},
			},
			"timeout": resourceSchema.Int64Attribute{
				Description: "How long, in milliseconds, Octopus waits for the SMTP server to accept a message. Leaving it out lets Octopus use the timeout of the SMTP library it sends mail with, which it reports as null. A value that is too small is not reported when the configuration is saved; the mail step that needs longer fails when it runs.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(0, math.MaxInt32),
				},
			},
		},
	}
}

func (s SmtpConfigurationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(SmtpConfigurationResourceDescription + "s. There is one SMTP configuration per Octopus Deploy instance, it is system wide, so it belongs to no space, and it is reported without its password, which Octopus never returns"),
		Attributes: map[string]datasourceSchema.Attribute{
			"credentials": datasourceSchema.SingleNestedAttribute{
				Description: "The credentials Octopus authenticates with when it sends mail, or null when it connects to the SMTP server anonymously. The password is never reported.",
				Computed:    true,
				Attributes: map[string]datasourceSchema.Attribute{
					"azure_audience": datasourceSchema.StringAttribute{
						Description: "The Azure audience the credentials authenticate against.",
						Computed:    true,
					},
					"azure_client_id": datasourceSchema.StringAttribute{
						Description: "The client ID of the Azure application Octopus authenticates as.",
						Computed:    true,
					},
					"azure_scopes": datasourceSchema.StringAttribute{
						Description: "The scopes requested from Azure, which is null when Octopus asks Azure for a default scope.",
						Computed:    true,
					},
					"azure_tenant_id": datasourceSchema.StringAttribute{
						Description: "The tenant the Azure application belongs to.",
						Computed:    true,
					},
					"credential_type": datasourceSchema.StringAttribute{
						Description: "How Octopus authenticates with the SMTP server, which is `UsernamePassword`, `GoogleOAuth` or `AzureOAuth`.",
						Computed:    true,
					},
					"google_audience": datasourceSchema.StringAttribute{
						Description: "The Google workspace the credentials authenticate against.",
						Computed:    true,
					},
					"google_service_account": datasourceSchema.StringAttribute{
						Description: "The email address of the Google service account Octopus impersonates.",
						Computed:    true,
					},
					"username": datasourceSchema.StringAttribute{
						Description: "The user Octopus authenticates as, which is empty when the credentials have no user.",
						Computed:    true,
					},
				},
			},
			"enable_ssl": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus secures its connection to the SMTP server with TLS.",
				Computed:    true,
			},
			"id": GetIdDatasourceSchema(true),
			"send_email_from": datasourceSchema.StringAttribute{
				Description: "The address mail is sent from, or null when no SMTP host is configured.",
				Computed:    true,
			},
			"smtp_host": datasourceSchema.StringAttribute{
				Description: "The host of the SMTP server Octopus sends mail through, or null when no SMTP server is configured.",
				Computed:    true,
			},
			"smtp_port": datasourceSchema.Int64Attribute{
				Description: "The port of the SMTP server Octopus connects to, which is the port of an unconfigured instance rather than the port of a server it sends mail through.",
				Computed:    true,
			},
			"timeout": datasourceSchema.Int64Attribute{
				Description: "How long, in milliseconds, Octopus waits for the SMTP server to accept a message, or null when it uses the timeout of the SMTP library it sends mail with.",
				Computed:    true,
			},
		},
	}
}

// smtpCredentialsValidator requires the attributes each credential type needs.
//
// Octopus reports an incomplete Google or Azure credential as a validation
// failure only for part of the combinations, and silently discards the rest: a
// Google credential naming neither workspace nor service account answers with no
// credentials at all, which leaves the configuration without the credential the
// configuration asked for. Requiring the whole set of each type here keeps that
// from happening.
type smtpCredentialsValidator struct{}

func NewSmtpCredentialsValidator() smtpCredentialsValidator {
	return smtpCredentialsValidator{}
}

func (v smtpCredentialsValidator) Description(ctx context.Context) string {
	return "validates that the attributes a credential type needs are present"
}

func (v smtpCredentialsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v smtpCredentialsValidator) ValidateObject(ctx context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	var credentials SmtpCredentialsResourceModel
	resp.Diagnostics.Append(req.ConfigValue.As(ctx, &credentials, basetypes.ObjectAsOptions{})...)
	if resp.Diagnostics.HasError() {
		return
	}

	rejected := func(missing string) {
		resp.Diagnostics.AddAttributeError(
			path.Root("credentials"),
			"incomplete "+credentials.CredentialType.ValueString()+" credentials",
			"The credentials name no "+missing+"; Octopus would either refuse them or discard them, so the configuration has to name them.",
		)
	}

	isBlank := func(value types.String) bool {
		return value.IsNull() || value.IsUnknown() || strings.TrimSpace(value.ValueString()) == ""
	}

	switch credentials.CredentialType.ValueString() {
	case SmtpCredentialTypeGoogleOAuth:
		if isBlank(credentials.GoogleAudience) {
			rejected("Google workspace in google_audience")
		} else if isBlank(credentials.GoogleServiceAccount) {
			rejected("Google service account in google_service_account")
		}
	case SmtpCredentialTypeAzureOAuth:
		if isBlank(credentials.AzureAudience) || isBlank(credentials.AzureClientID) || isBlank(credentials.AzureTenantID) {
			rejected("an azure_audience, an azure_client_id and an azure_tenant_id")
		}
	}
}
