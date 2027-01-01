package schemas

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type UsernamePasswordAccountSchema struct{}

var _ EntitySchema = UsernamePasswordAccountSchema{}

var usernamePasswordNotBlank = regexp.MustCompile(`\S`)

func (u UsernamePasswordAccountSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

func (u UsernamePasswordAccountSchema) GetResourceSchema() resourceSchema.Schema {
	members := []validator.List{
		noNullListElementsValidator{},
		listvalidator.ValueStringsAre(stringvalidator.RegexMatches(usernamePasswordNotBlank, "must not be blank")),
	}
	return resourceSchema.Schema{
		Description: "This resource manages username-password accounts in Octopus Deploy.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"space_id": resourceSchema.StringAttribute{
				Description:   "The space ID associated with this resource. Defaults to the space of the provider. Changing this replaces the account.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{stringvalidator.RegexMatches(usernamePasswordNotBlank, "must not be blank")},
				PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name of the username-password account. It must not be blank, have at most 200 characters, and not be `all`. Octopus removes surrounding white space.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(usernamePasswordNotBlank, "must not be blank"),
					stringvalidator.UTF8LengthAtMost(200),
					stringvalidator.NoneOfCaseInsensitive("all"),
				},
			},
			"description": resourceSchema.StringAttribute{
				Description:   "The description of this username/password account.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			},
			"environments": resourceSchema.ListAttribute{
				Description: "The IDs of the environments whose deployments can use this account. **An account without environments can be used in every environment of the space**, so leaving this out or setting it to `[]` opens the account instead of closing it, and the plan warns when that happens. When this is left out, the environments that Octopus holds stay. Octopus ignores the order, the case and repeated IDs.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Validators:  members,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"password": resourceSchema.StringAttribute{
				Description: "The password associated with this resource. Octopus never returns it, so a password changed in Octopus is not shown in a plan, and the first plan after an import writes this value. When this is left out on an update, the password Octopus holds stays. It must not be blank when set.",
				Optional:    true,
				Sensitive:   true,
				Validators:  []validator.String{stringvalidator.RegexMatches(usernamePasswordNotBlank, "must not be blank")},
			},
			"tenanted_deployment_participation": resourceSchema.StringAttribute{
				Description: "The kind of deployments that can use this account. `Untenanted` allows only deployments without a tenant, and cannot be combined with `tenants` or `tenant_tags` (Octopus silently rewrites it to `Tenanted`). `Tenanted` allows only deployments for the tenants in `tenants` and `tenant_tags`, and needs at least one of them. `TenantedOrUntenanted` allows both. When this is left out, a new account is `Tenanted` if it names tenants or tenant tags and `Untenanted` if not, and an existing `TenantedOrUntenanted` account stays that way.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("Untenanted", "TenantedOrUntenanted", "Tenanted"),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			},
			"tenants": resourceSchema.ListAttribute{
				Description: "The IDs of the tenants whose deployments can use this account. Every ID must name a tenant in the account's space. Leaving this out keeps the tenants Octopus holds; use `[]` to remove them. Octopus ignores the order, the case and repeated IDs.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Validators:  members,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"tenant_tags": resourceSchema.ListAttribute{
				Description: "The tenant tags of this account, in the form `TagSetName/TagName`. Leaving this out keeps the tags Octopus holds; use `[]` to remove them. Octopus ignores the order, the case and repeated tags.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Validators:  members,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"username": resourceSchema.StringAttribute{
				Description: "The username associated with this resource. It must not be blank. Octopus removes surrounding white space.",
				Required:    true,
				Sensitive:   true,
				Validators:  []validator.String{stringvalidator.RegexMatches(usernamePasswordNotBlank, "must not be blank")},
			},
		},
	}
}

type UsernamePasswordAccountResourceModel struct {
	SpaceID                         types.String `tfsdk:"space_id"`
	Name                            types.String `tfsdk:"name"`
	Description                     types.String `tfsdk:"description"`
	Environments                    types.List   `tfsdk:"environments"`
	Password                        types.String `tfsdk:"password"`
	TenantedDeploymentParticipation types.String `tfsdk:"tenanted_deployment_participation"`
	Tenants                         types.List   `tfsdk:"tenants"`
	TenantTags                      types.List   `tfsdk:"tenant_tags"`
	Username                        types.String `tfsdk:"username"`

	ResourceModel
}
