package schemas

import (
	"context"
	"fmt"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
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

func (a AzureSubscriptionAccountSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(AzureSubscriptionAccountDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"azure_environment": resourceSchema.StringAttribute{
				Description: "The isolated Azure cloud this Azure subscription account authenticates against: `AzureCloud`, `AzureChinaCloud`, `AzureGermanCloud`, or `AzureUSGovernment`. Octopus stores the name without checking it, so only this provider rejects a misspelling. When it is set, Octopus requires both `management_endpoint` and `storage_endpoint_suffix` as well (`Service Management Endpoint Base URI can't be empty if an isolated Azure Environment was selected`, and the same for the suffix), which this provider enforces while planning. Octopus trims it as it maps the request, so a padded value never reaches an empty plan.",
				Optional:    true,
				Computed:    true,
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
				Description: "The management certificate, as a base64 encoded PFX file that includes the private key and has no password. Octopus refuses one whose certificate has no private key (`The X509 Certificate file lacks the private key. Please provide a file that includes the private key.`) and anything that is not base64 (`The input is not a valid Base-64 string as it contains a non-base 64 character…`), and it never returns the content, so an import cannot read it. When a write names no certificate Octopus generates a self-signed one instead, whose common name is `Octopus Deploy - <account name>`: that is why an account which never names a certificate cannot be named longer than 47 characters (`commonName length 65 exceeds RFC 5280 ub-common-name (64)`, the account cap otherwise being 200), and why Octopus replaces that certificate - and its thumbprint - on every later write, while a certificate this configuration holds is re-sent and kept.",
				Computed:    true,
				Optional:    true,
				Sensitive:   true,
			},
			"certificate_thumbprint": resourceSchema.StringAttribute{
				Description: "The thumbprint of the management certificate. Octopus computes it from the certificate it holds - the one supplied through `certificate`, or the self-signed one it generates when the write names none - and discards any value the configuration supplies, so a configured thumbprint that does not match ends the apply with `Provider produced inconsistent result after apply … .certificate_thumbprint: inconsistent values for sensitive attribute`. Omit this attribute.",
				Computed:    true,
				Optional:    true,
				Sensitive:   true,
			},
			"description": GetDescriptionResourceSchema(AzureSubscriptionAccountDescription),
			"environments": resourceSchema.ListAttribute{
				Description: "A list of environment IDs associated with this Azure subscription account. Octopus keeps them in the account document, so they round-trip in the order written. An ID it cannot resolve in the account's space is refused with `The following resources were not found: Environments-…`.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Validators:  []validator.List{noNullListElementsValidator{}},
			},
			"management_endpoint": resourceSchema.StringAttribute{
				Description: "The service management endpoint base URI of the isolated Azure cloud named by `azure_environment`. Nothing checks it as a URI - neither this provider nor Octopus, which stores `not a uri` without complaint and never contacts Azure when the account is saved, so a wrong endpoint only fails when a step uses the account. Octopus trims it as it maps the request, so a padded value never reaches an empty plan.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("azure_environment")),
				},
			},
			"name":     GetNameResourceSchema(true),
			"space_id": GetSpaceIdResourceSchema(AzureSubscriptionAccountDescription),
			"storage_endpoint_suffix": resourceSchema.StringAttribute{
				Description: "The storage endpoint suffix of the isolated Azure cloud named by `azure_environment`, for example `core.chinacloudapi.cn`. Octopus stores it unchecked and trims it as it maps the request, so a padded value never reaches an empty plan.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("azure_environment")),
				},
			},
			"subscription_id": resourceSchema.StringAttribute{
				Description: "The ID of the Azure subscription, a GUID Octopus stores as text in the form `xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`. Write it in that form and in lower case: the subscription ID travels as a GUID, so Octopus always stores the canonical lower-case form and any other spelling ends the apply with `Provider produced inconsistent result after apply … .subscription_id`.",
				Required:    true,
				Validators: []validator.String{
					UUIDValidator{},
				},
			},
			"tenanted_deployment_participation": resourceSchema.StringAttribute{
				Description: "The tenanted deployment mode of the resource. Valid account types are `Untenanted`, `TenantedOrUntenanted`, or `Tenanted`. An account naming `tenants` or `tenant_tags` cannot be `Untenanted`: Octopus rewrites it - to `Tenanted` when the account was `Untenanted`, otherwise leaving the mode it already had - without reporting an error, so such a configuration never reaches an empty plan. `Tenanted` naming neither is refused (`You must associate this item with tenants to use Tenanted deployment mode.…`).",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(
						"Untenanted",
						"TenantedOrUntenanted",
						"Tenanted",
					),
				},
			},
			"tenants": resourceSchema.ListAttribute{
				Description: "A list of tenant IDs associated with this Azure subscription account. Octopus keeps them in the account document, so they round-trip in the order written. An ID the space does not hold is refused (`The following resources were not found: Tenants-…`) and a tenant in use cannot be deleted before the account (`The tenant is used on the following accounts: …`).",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Validators:  []validator.List{noNullListElementsValidator{}},
			},
			"tenant_tags": resourceSchema.ListAttribute{
				Description: "A list of tenant tags associated with this Azure subscription account, each written as the canonical name of a tag the space holds: `<tag set name>/<tag name>`. Anything else is refused (`'…' is not a valid tag. Tags must be in the form 'TagSetName/TagName' (for example 'Region/APAC').`) as is a tag the space does not have (`Unable to find matching tag from canonical tag name '…'`). The tag set of a tag the account uses cannot be deleted before the account (`A tag you have attempted to remove is in use in the following Accounts: …`).",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Validators:  []validator.List{noNullListElementsValidator{}},
			},
		},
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
