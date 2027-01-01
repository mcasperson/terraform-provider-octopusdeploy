package schemas

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const DashboardConfigurationResourceDescription = "dashboard configuration"

const (
	DashboardConfigurationResourceName   = "dashboard_configuration"
	DashboardConfigurationDataSourceName = "dashboard_configuration"
)

type DashboardConfigurationResourceModel struct {
	HideInactiveProjects    types.Bool   `tfsdk:"hide_inactive_projects"`
	IncludedEnvironmentIDs  types.List   `tfsdk:"included_environment_ids"`
	IncludedEnvironmentTags types.List   `tfsdk:"included_environment_tags"`
	IncludedProjectGroupIDs types.List   `tfsdk:"included_project_group_ids"`
	IncludedProjectIDs      types.List   `tfsdk:"included_project_ids"`
	IncludedProjectTags     types.List   `tfsdk:"included_project_tags"`
	IncludedTenantIDs       types.List   `tfsdk:"included_tenant_ids"`
	IncludedTenantTags      types.List   `tfsdk:"included_tenant_tags"`
	ProjectLimit            types.Int64  `tfsdk:"project_limit"`
	SpaceID                 types.String `tfsdk:"space_id"`

	ResourceModel
}

type DashboardConfigurationDataSourceModel struct {
	HideInactiveProjects    types.Bool   `tfsdk:"hide_inactive_projects"`
	ID                      types.String `tfsdk:"id"`
	IncludedEnvironmentIDs  types.List   `tfsdk:"included_environment_ids"`
	IncludedEnvironmentTags types.List   `tfsdk:"included_environment_tags"`
	IncludedProjectGroupIDs types.List   `tfsdk:"included_project_group_ids"`
	IncludedProjectIDs      types.List   `tfsdk:"included_project_ids"`
	IncludedProjectTags     types.List   `tfsdk:"included_project_tags"`
	IncludedTenantIDs       types.List   `tfsdk:"included_tenant_ids"`
	IncludedTenantTags      types.List   `tfsdk:"included_tenant_tags"`
	ProjectLimit            types.Int64  `tfsdk:"project_limit"`
	SpaceID                 types.String `tfsdk:"space_id"`
}

type DashboardConfigurationSchema struct{}

var _ EntitySchema = DashboardConfigurationSchema{}

var (
	dashboardConfigurationID  = regexp.MustCompile(`^[^\s|,]+$`)
	dashboardConfigurationTag = regexp.MustCompile(`^\S(.*\S)?$`)
)

func (s DashboardConfigurationSchema) GetResourceSchema() resourceSchema.Schema {
	filter := func(description string, element *regexp.Regexp, problem string) resourceSchema.Attribute {
		return util.ResourceList(types.StringType).
			Description(description).
			Optional().
			Computed().
			DefaultEmpty().
			Validators(dashboardFilterValidator{element: element, problem: problem}).
			Build()
	}
	ids := func(kind, example, deleted string) resourceSchema.Attribute {
		return filter(fmt.Sprintf("The IDs of the %[1]s to show, such as `%[2]s`. The order has no meaning. An empty list, the default, shows all of them. Octopus does not check the IDs: one that does not exist matches nothing, so a list with only such IDs leaves the dashboard empty. The plan warns about them. %[3]s", kind, example, deleted),
			dashboardConfigurationID, "must be an ID, such as "+example+", without white space")
	}
	const (
		removed = "Octopus removes a deleted one from the list, and an empty list shows everything again."
		stays   = "Octopus keeps the ID of a deleted one."
	)
	tags := func(kind string) resourceSchema.Attribute {
		return filter(fmt.Sprintf("The canonical names (`TagSetName/TagName`) of the tags whose %[1]s are shown. The order and the case have no meaning. The tag set must allow tags on %[1]s, or nothing matches; the plan warns about that. When a tag is deleted, Octopus no longer reports it but **still filters by it**. The next plan then writes the list again.", kind),
			dashboardConfigurationTag, "must be the canonical name of a tag, such as Region/APAC, without white space around it")
	}

	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(DashboardConfigurationResourceDescription) + " These are the filters of the project dashboard. Octopus holds them for each user and space, so this resource only changes the dashboard **of the user the provider authenticates as**. It manages all filters: one that is left out is cleared. Creating the resource replaces the filters the user already has, and the plan warns about that. Destroying it clears them, because filters by deleted projects or tags would leave the dashboard empty. Use `terraform state rm` to keep them. Use one resource for each space.",
		Attributes: map[string]resourceSchema.Attribute{
			"hide_inactive_projects": resourceSchema.BoolAttribute{
				Description: "Whether the portal hides disabled projects. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"id": resourceSchema.StringAttribute{
				Description: "The ID of the space.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"included_environment_ids":   ids("environments", "Environments-1", removed),
			"included_environment_tags":  tags("environments"),
			"included_project_group_ids": ids("project groups", "ProjectGroups-1", stays+" Projects in `included_project_ids` are shown as well."),
			"included_project_ids":       ids("projects", "Projects-1", stays+" Projects in `included_project_group_ids` are shown as well."),
			"included_project_tags":      tags("projects"),
			"included_tenant_ids":        ids("tenants", "Tenants-1", removed),
			"included_tenant_tags":       tags("tenants"),
			"project_limit": resourceSchema.Int64Attribute{
				Description: "A number of projects. Octopus stores it and returns it with the dashboard, but **does not limit the dashboard to it**.",
				Optional:    true,
				Validators:  []validator.Int64{int64validator.Between(math.MinInt32, math.MaxInt32)},
			},
			"space_id": resourceSchema.StringAttribute{
				Description:   "The ID of the space, such as `Spaces-1`. Defaults to the space of the provider. Changing it replaces the resource, which clears the filters in the old space.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{stringvalidator.RegexMatches(certificateSpaceID, "must be the ID of a space, such as Spaces-1")},
				PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
			},
		},
	}
}

// dashboardFilterValidator refuses members that Octopus drops, stores in another form or can never match. Octopus
// separates them with a | in its database, and ignores their case.
type dashboardFilterValidator struct {
	element *regexp.Regexp
	problem string
}

func (v dashboardFilterValidator) Description(context.Context) string {
	return "each value " + v.problem + ", and must be named once"
}

func (v dashboardFilterValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v dashboardFilterValidator) ValidateList(_ context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	seen := map[string]bool{}
	for index, element := range req.ConfigValue.Elements() {
		value, ok := element.(types.String)
		if !ok || value.IsUnknown() {
			continue
		}
		position, key := req.Path.AtListIndex(index), strings.ToLower(value.ValueString())
		switch {
		case !v.element.MatchString(value.ValueString()):
			resp.Diagnostics.AddAttributeError(position, "Invalid dashboard filter", fmt.Sprintf("%s %s.", value, v.problem))
		case seen[key]:
			resp.Diagnostics.AddAttributeError(position, "Repeated dashboard filter", fmt.Sprintf("%s is already in the list. Octopus ignores the case and keeps one.", value))
		}
		seen[key] = true
	}
}

func (s DashboardConfigurationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(DashboardConfigurationResourceDescription+"s") + " Octopus holds one dashboard configuration per space for each user who filters that space's project dashboard, so this data source reports the configuration of the user the provider authenticates as. A space that has never been filtered is reported with the defaults Octopus applies to it, which are no filters at all, no limit, and inactive projects shown.",
		Attributes: map[string]datasourceSchema.Attribute{
			"hide_inactive_projects": datasourceSchema.BoolAttribute{
				Description: "Whether the portal hides disabled projects.",
				Computed:    true,
			},
			"id": datasourceSchema.StringAttribute{
				Description: "The space whose dashboard configuration is reported, which is how Octopus addresses it.",
				Computed:    true,
			},
			"included_environment_ids": datasourceSchema.ListAttribute{
				Description: "The environments the dashboard shows, as a list of environment IDs.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"included_environment_tags": datasourceSchema.ListAttribute{
				Description: "The environments the dashboard shows, as a list of canonical environment tag names, which are written `TagSetName/TagName`.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"included_project_group_ids": datasourceSchema.ListAttribute{
				Description: "The project groups the dashboard shows, as a list of project group IDs.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"included_project_ids": datasourceSchema.ListAttribute{
				Description: "The projects the dashboard shows, as a list of project IDs.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"included_project_tags": datasourceSchema.ListAttribute{
				Description: "The projects the dashboard shows, as a list of canonical project tag names, which are written `TagSetName/TagName`.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"included_tenant_ids": datasourceSchema.ListAttribute{
				Description: "The tenants the dashboard shows, as a list of tenant IDs.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"included_tenant_tags": datasourceSchema.ListAttribute{
				Description: "The tenants the dashboard shows, as a list of canonical tenant tag names, which are written `TagSetName/TagName`.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"project_limit": datasourceSchema.Int64Attribute{
				Description: "The number of projects that Octopus holds as the limit, or null when there is none. Octopus does not limit the dashboard to it.",
				Computed:    true,
			},
			"space_id": GetSpaceIdDatasourceSchema(DashboardConfigurationResourceDescription, false),
		},
	}
}
