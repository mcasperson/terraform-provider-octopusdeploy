package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const AmazonWebServicesAccountResourceDescription = "AWS account"

type AmazonWebServicesAccountSchema struct{}

type AmazonWebServicesAccountModel struct {
	AccessKey                       types.String `tfsdk:"access_key"`
	Description                     types.String `tfsdk:"description"`
	Environments                    types.List   `tfsdk:"environments"`
	Name                            types.String `tfsdk:"name"`
	Region                          types.String `tfsdk:"region"`
	SecretKey                       types.String `tfsdk:"secret_key"`
	SpaceId                         types.String `tfsdk:"space_id"`
	TenantedDeploymentParticipation types.String `tfsdk:"tenanted_deployment_participation"`
	Tenants                         types.List   `tfsdk:"tenants"`
	TenantTags                      types.List   `tfsdk:"tenant_tags"`

	ResourceModel
}

func (a AmazonWebServicesAccountSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(AmazonWebServicesAccountResourceDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"access_key": resourceSchema.StringAttribute{
				Description: "The access key associated with this AWS account. Octopus trims surrounding " +
					"whitespace and requires what is left to be non-empty, answering `Access Key is required.` " +
					"otherwise, so write the value without padding - a padded value is stored trimmed and the " +
					"apply fails with `Provider produced inconsistent result after apply`.",
				Required: true,
			},
			"description": GetDescriptionResourceSchema(AmazonWebServicesAccountResourceDescription),
			"environments": resourceSchema.ListAttribute{
				Description: "A list of environment IDs associated with this AWS account. Every ID must name an " +
					"environment in the account's space: an unknown ID is refused with `The following resources " +
					"were not found: Environments-…` and an environment from another space with `Resource is not " +
					"found or it doesn't exist in the current space context.`. Octopus stores the list as part of " +
					"the account document, so the order written here is the order that comes back, and an empty " +
					"list clears the scope.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"name": GetNameResourceSchema(true),
			"region": resourceSchema.StringAttribute{
				Description: "The AWS region for this account, for example `us-east-2`. Octopus stores any value " +
					"and checks none of it when the account is saved - the region is only consulted when a step " +
					"uses the account - so a misspelled region is stored until then. Leave this attribute out " +
					"when no region is wanted; an empty string is answered as null, which fails the apply with " +
					"`Provider produced inconsistent result after apply`.",
				Optional: true,
			},
			"secret_key": resourceSchema.StringAttribute{
				Description: "The secret key associated with this AWS account. Octopus never returns the value - " +
					"it answers `{\"HasValue\": true, \"NewValue\": null}` - and requires a secret on create and on " +
					"every modify, answering `Secret Key is required.` when none is sent, so the secret cannot be " +
					"cleared by leaving it out. `terraform import` therefore adopts everything else and the first " +
					"plan after the import writes this value back.",
				Sensitive: true,
				Required:  true,
			},
			"space_id": GetSpaceIdResourceSchema(AmazonWebServicesAccountResourceDescription),
			"tenanted_deployment_participation": resourceSchema.StringAttribute{
				Description: "The tenanted deployment mode of the resource. Valid account types are `Untenanted`, `TenantedOrUntenanted`, or `Tenanted`. Defaults to `Untenanted`.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("Untenanted", "TenantedOrUntenanted", "Tenanted"),
				},
			},
			"tenants": resourceSchema.ListAttribute{
				Description: "A list of tenant IDs associated with this AWS account. Every ID must name a tenant " +
					"in the account's space, otherwise the request is refused with `The following resources were " +
					"not found: Tenants-…`. Octopus stores the list as part of the account document, so the order " +
					"written here is the order that comes back, and an empty list clears the scope.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
			"tenant_tags": resourceSchema.ListAttribute{
				Description: "A list of tenant tags associated with this AWS account. Each entry is a canonical " +
					"tag name in the form `TagSetName/TagName` naming a tag that exists in the account's space. " +
					"A tag name written any other way is refused with `'…' is not a valid tag. Tags must be in " +
					"the form 'TagSetName/TagName' (for example 'Region/APAC')`; one that names no tag is " +
					"refused with `Unable to find matching tag from canonical tag name …`.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
		},
	}
}
