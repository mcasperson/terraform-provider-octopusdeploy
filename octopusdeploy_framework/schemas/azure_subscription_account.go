package schemas

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const AzureSubscriptionAccountDescription = "Azure subscription account"

type AzureSubscriptionAccountSchema struct{}

type AzureSubscriptionAccountModel struct {
	AzureEnvironment                types.String `tfsdk:"azure_environment"`
	Certificate                     types.String `tfsdk:"certificate"`
	CertificateThumbprint           types.String `tfsdk:"certificate_thumbprint"`
	Description                     types.String `tfsdk:"description"`
	Environments                    types.List   `tfsdk:"environments"`
	ManagementEndpoint              types.String `tfsdk:"management_endpoint"`
	Name                            types.String `tfsdk:"name"`
	SpaceID                         types.String `tfsdk:"space_id"`
	StorageEndpointSuffix           types.String `tfsdk:"storage_endpoint_suffix"`
	SubscriptionID                  types.String `tfsdk:"subscription_id"`
	TenantedDeploymentParticipation types.String `tfsdk:"tenanted_deployment_participation"`
	Tenants                         types.List   `tfsdk:"tenants"`
	TenantTags                      types.List   `tfsdk:"tenant_tags"`

	ResourceModel
}

var (
	azureSubscriptionNotBlank = regexp.MustCompile(`\S`)
	// A certificate can be "" for none, but not only white space.
	azureSubscriptionEmptyOrNotBlank = regexp.MustCompile(`^$|\S`)
	azureStorageEndpointSuffix       = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)+$`)
)

func (a AzureSubscriptionAccountSchema) GetResourceSchema() resourceSchema.Schema {
	members := func(description string) resourceSchema.ListAttribute {
		return resourceSchema.ListAttribute{
			Description: description,
			Optional:    true,
			Computed:    true,
			ElementType: types.StringType,
			Validators: []validator.List{
				noNullListElementsValidator{},
				listvalidator.ValueStringsAre(stringvalidator.RegexMatches(azureSubscriptionNotBlank, "must not be blank")),
			},
			PlanModifiers: []planmodifier.List{listplanmodifier.UseNonNullStateForUnknown()},
		}
	}

	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(AzureSubscriptionAccountDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"azure_environment": resourceSchema.StringAttribute{
				Description: "The Azure cloud of this account: `AzureCloud`, `AzureChinaCloud`, `AzureGermanCloud` or `AzureUSGovernment`. Needs `management_endpoint` and `storage_endpoint_suffix`, which must belong to the same cloud; the plan warns when they do not. When this is left out, the next apply removes the environment that Octopus holds.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(
						"AzureCloud",
						"AzureChinaCloud",
						"AzureGermanCloud",
						"AzureUSGovernment",
					),
					stringvalidator.AlsoRequires(
						path.MatchRoot("management_endpoint"),
						path.MatchRoot("storage_endpoint_suffix"),
					),
				},
			},
			"certificate": resourceSchema.StringAttribute{
				Description: "The management certificate, as a base64 encoded PFX file that includes the private key and has no password. Octopus never returns it, so the first plan after an import writes this value. When the certificate is replaced in Octopus, the next plan writes this one again. " +
					"**When this is left out, or is an empty string, an existing account keeps the certificate it has.** A new account gets a self-signed certificate that Octopus generates. Its public part can be downloaded from `/api/<space-id>/accounts/<account-id>/pk`.",
				Optional:   true,
				Sensitive:  true,
				Validators: []validator.String{stringvalidator.RegexMatches(azureSubscriptionEmptyOrNotBlank, "must not be only white space")},
			},
			"certificate_thumbprint": resourceSchema.StringAttribute{
				Description: "The thumbprint of the management certificate, which Octopus computes. It is usually left out. When it is set, it is only compared: the apply fails when the account has a certificate with another thumbprint. Case, colons and white space are not significant.",
				Computed:    true,
				Optional:    true,
				Sensitive:   true,
				Validators:  []validator.String{stringvalidator.RegexMatches(azureSubscriptionNotBlank, "must not be blank")},
			},
			"description": resourceSchema.StringAttribute{
				Description: "The description of this " + AzureSubscriptionAccountDescription + ". Octopus removes surrounding white space.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Validators:  []validator.String{octopusDateValidator{}},
			},
			"environments": members("The IDs of the environments whose deployments can use this account. **An account without environments can be used in every environment of the space**, so `[]` opens the account instead of closing it, and the plan warns when that happens. When this is left out, the environments that Octopus holds stay. Octopus ignores the order, the case and repeated IDs."),
			"management_endpoint": resourceSchema.StringAttribute{
				Description: "The address of the service management API of `azure_environment`, such as `https://management.core.usgovcloudapi.net/`. Required together with `azure_environment`. It must be an HTTPS URL without a user name, password, query or fragment. Octopus does not check it.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("azure_environment")),
					azureManagementEndpointValidator{},
				},
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name of this resource. It must be unique in the space, have at most 200 characters, and not be `all`. Octopus removes surrounding white space. " +
					"A new account without a `certificate` can have at most 47 characters, and none of `,`, `+`, `\"` and `\\`, because Octopus puts the name into the certificate it generates.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(azureSubscriptionNotBlank, "must not be blank"),
					stringvalidator.UTF8LengthAtMost(200),
					stringvalidator.NoneOfCaseInsensitive("all"),
					octopusDateValidator{},
				},
			},
			"space_id": resourceSchema.StringAttribute{
				Description:   "The ID of the space that holds this account. Defaults to the space of the provider. Changing it replaces the account. This is refused when Octopus holds `environments`, `tenants` or `tenant_tags` that the configuration does not name, because the new account would not have these limits. Without a `certificate`, the new account gets a generated one.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{stringvalidator.RegexMatches(azureSubscriptionNotBlank, "must not be blank")},
				PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
			},
			"storage_endpoint_suffix": resourceSchema.StringAttribute{
				Description: "The host name suffix of the storage service of `azure_environment`, such as `core.usgovcloudapi.net`. Required together with `azure_environment`. It is not a URL. Octopus does not check it.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("azure_environment")),
					stringvalidator.RegexMatches(azureStorageEndpointSuffix, "must be a host name, such as core.usgovcloudapi.net"),
				},
			},
			"subscription_id": resourceSchema.StringAttribute{
				Description: "The ID of the Azure subscription. It must be a GUID with hyphens and lower-case letters, which is how it is stored. Octopus does not check that it exists.",
				Required:    true,
				Validators: []validator.String{
					UUIDValidator{},
				},
			},
			"tenanted_deployment_participation": resourceSchema.StringAttribute{
				Description: "The kind of deployments that can use this account: with a tenant (`Tenanted`), without one (`Untenanted`) or both (`TenantedOrUntenanted`). When this is left out, `TenantedOrUntenanted` stays, and otherwise the mode is `Tenanted` with `tenants` or `tenant_tags` and `Untenanted` without. `Untenanted` removes tenants and tags that the configuration does not name, and is refused together with ones that it names. `Tenanted` needs at least one of them.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(
						"Untenanted",
						"TenantedOrUntenanted",
						"Tenanted",
					),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			},
			"tenants":     members("The IDs of the tenants whose deployments can use this account. When this is left out, the tenants that Octopus holds stay. Use `[]` to remove them. An account without tenants and `tenant_tags` cannot be used for any tenant. Octopus ignores the order, the case and repeated IDs."),
			"tenant_tags": members("The canonical names of tenant tags, such as `Region/APAC`. Deployments for a tenant with one of these tags can use this account. When this is left out, the tags that Octopus holds stay. Use `[]` to remove them."),
		},
	}
}

// octopusDateValidator refuses a text that Octopus reads as a date and stores in another form.
type octopusDateValidator struct{}

func (octopusDateValidator) Description(context.Context) string {
	return "must not be a date and time in the ISO 8601 format"
}

func (v octopusDateValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (octopusDateValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if text := req.ConfigValue.ValueString(); internal.OctopusDate.MatchString(text) {
		resp.Diagnostics.AddAttributeError(req.Path, "The value looks like a date",
			fmt.Sprintf("Octopus stores a text such as %q in another form, for example 01/01/2024 00:00:00. Write the date in another way.", text))
	}
}

// azureManagementEndpointValidator refuses the URLs that Octopus stores and no client can use.
type azureManagementEndpointValidator struct{}

func (azureManagementEndpointValidator) Description(context.Context) string {
	return "must be an HTTPS URL without a user name, password, query or fragment"
}

func (v azureManagementEndpointValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v azureManagementEndpointValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	text := req.ConfigValue.ValueString()
	parsed, err := url.Parse(text)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Hostname() == "" || strings.ContainsAny(text, "@?#\\ \t\r\n") {
		// The value is not shown, because it can have a password in it.
		resp.Diagnostics.AddAttributeError(req.Path, "The management endpoint cannot be used", "The value "+v.Description(ctx)+", such as https://management.core.usgovcloudapi.net/.")
	}
}

type UUIDValidator struct{}

func (v UUIDValidator) ValidateString(ctx context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsUnknown() || request.ConfigValue.IsNull() {
		return
	}

	uuidString := request.ConfigValue.ValueString()

	parsed, err := uuid.Parse(uuidString)
	if err != nil {
		response.Diagnostics.AddAttributeError(
			request.Path,
			"Invalid UUID",
			fmt.Sprintf("The provided value '%s' is not a valid UUID: %s", uuidString, err.Error()),
		)
		return
	}

	// The subscription ID travels to Octopus as a GUID rather than as the text the
	// author wrote, so Octopus always stores the canonical form. A configuration
	// spelled any other way leaves state and configuration disagreeing, which the
	// apply reports as an inconsistent result.
	if canonical := parsed.String(); canonical != uuidString {
		response.Diagnostics.AddAttributeError(
			request.Path,
			"Invalid UUID",
			fmt.Sprintf("The provided value '%s' is stored by Octopus as '%s'. Write the UUID in the form xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx, with lower-case letters.", uuidString, canonical),
		)
	}
}

func (v UUIDValidator) Description(ctx context.Context) string {
	return "Ensures the value is a valid UUID in the canonical lower-case form Octopus stores."
}

func (v UUIDValidator) MarkdownDescription(ctx context.Context) string {
	return "Ensures the value is a valid UUID in the canonical lower-case form Octopus stores."
}
