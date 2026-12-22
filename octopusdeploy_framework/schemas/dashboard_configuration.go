package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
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

func (s DashboardConfigurationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(DashboardConfigurationResourceDescription) + " Octopus holds one dashboard configuration per space for each user who filters that space's project dashboard, and this resource manages the configuration of the user the provider authenticates as. Octopus replaces the whole configuration with every change, so a filter left out of this resource is cleared in Octopus as well, and it reports the canonical casing of a tag back to the state. Destroying this resource leaves the configuration in Octopus, because Octopus offers no way to remove the document; it only offers to empty it.",
		Attributes: map[string]resourceSchema.Attribute{
			"hide_inactive_projects": resourceSchema.BoolAttribute{
				Description: "Whether the dashboard hides the projects that have no releases in the environments it shows. Octopus leaves the value it holds untouched when a change names no value for this flag, so the provider always writes one.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"id": resourceSchema.StringAttribute{
				Description: "The space whose dashboard configuration this is. Octopus addresses the configuration of a space by the space itself - the ID it allocates for the document it stores is not one the API reports anywhere a user can read it from - so this attribute, and the ID this resource is imported by, is the ID of the space.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"included_environment_ids": util.ResourceList(types.StringType).
				Description("The environments the dashboard shows, as a list of environment IDs. Octopus keeps the filters in the order they are given and keeps one copy of each, so a list naming the same filter twice is rejected before Octopus is asked to store it. It checks none of these IDs against the environments it holds, so an ID it does not have is stored and ignored by the dashboard, and an environment that is deleted later is removed from this filter here - which is not what Octopus does with a project or project group filter. An empty list shows every environment.").
				Optional().
				Computed().
				DefaultEmpty().
				Validators(listvalidator.UniqueValues()).
				Build(),
			"included_environment_tags": util.ResourceList(types.StringType).
				Description("The environments the dashboard shows, as a list of canonical environment tag names, which are written `TagSetName/TagName`. Octopus refuses a name that does not match a tag it holds - an ID such as `Tags-11` is not a canonical name - and reports the name in the casing the tag set and the tag were created with, which is the casing this attribute holds once the change is applied, so a name written in another casing is a change Terraform cannot make. Octopus matches the name against every tag of the space without regard to its scope, so a project tag named here is stored and the dashboard then matches nothing, and a tag that is deleted later is removed from this filter. An empty list filters the dashboard by no environment tag.").
				Optional().
				Computed().
				DefaultEmpty().
				Validators(listvalidator.UniqueValues()).
				Build(),
			"included_project_group_ids": util.ResourceList(types.StringType).
				Description("The project groups the dashboard shows, as a list of project group IDs. Octopus keeps the filters in the order they are given and keeps one copy of each, so a list naming the same filter twice is rejected before Octopus is asked to store it. It checks none of these IDs against the groups it holds, so an ID it does not have is stored and ignored by the dashboard, and a group that is deleted later keeps its ID here - which is not what Octopus does with an environment or tenant filter. An empty list shows every project group.").
				Optional().
				Computed().
				DefaultEmpty().
				Validators(listvalidator.UniqueValues()).
				Build(),
			"included_project_ids": util.ResourceList(types.StringType).
				Description("The projects the dashboard shows, as a list of project IDs. Octopus keeps the filters in the order they are given, keeps one copy of each - so a list naming the same filter twice is rejected here - and applies no filter of its own to them, so an ID it does not hold is kept until the dashboard ignores it, as is the ID of a project that is deleted later, where an environment or tenant ID is dropped from its filter. An empty list shows every project.").
				Optional().
				Computed().
				DefaultEmpty().
				Validators(listvalidator.UniqueValues()).
				Build(),
			"included_project_tags": util.ResourceList(types.StringType).
				Description("The projects the dashboard shows, as a list of canonical project tag names, which are written `TagSetName/TagName`. Octopus refuses a name that does not match a tag it holds - an ID such as `Tags-11` is not a canonical name - and reports the name in the casing the tag set and the tag were created with, which is the casing this attribute holds once the change is applied, so a name written in another casing is a change Terraform cannot make. Octopus matches the name against every tag of the space without regard to its scope, so an environment or tenant tag named here is stored and the dashboard then matches nothing, and a tag that is deleted later is removed from this filter. An empty list filters the dashboard by no project tag.").
				Optional().
				Computed().
				DefaultEmpty().
				Validators(listvalidator.UniqueValues()).
				Build(),
			"included_tenant_ids": util.ResourceList(types.StringType).
				Description("The tenants the dashboard shows, as a list of tenant IDs. Octopus keeps the filters in the order they are given, keeps one copy of each - so a list naming the same filter twice is rejected here - and applies no filter of its own to them, so an ID it does not hold is kept until the dashboard ignores it, while a tenant that is deleted later is removed from this filter, where a project or project group ID is left behind. An empty list shows every tenant.").
				Optional().
				Computed().
				DefaultEmpty().
				Validators(listvalidator.UniqueValues()).
				Build(),
			"included_tenant_tags": util.ResourceList(types.StringType).
				Description("The tenants the dashboard shows, as a list of canonical tenant tag names, which are written `TagSetName/TagName`. Octopus refuses a name that does not match a tag it holds - an ID such as `Tags-11` is not a canonical name - and reports the name in the casing the tag set and the tag were created with, which is the casing this attribute holds once the change is applied, so a name written in another casing is a change Terraform cannot make. Octopus matches the name against every tag of the space without regard to its scope, so a project or environment tag named here is stored and the dashboard then matches nothing, and a tag that is deleted later is removed from this filter. An empty list filters the dashboard by no tenant tag.").
				Optional().
				Computed().
				DefaultEmpty().
				Validators(listvalidator.UniqueValues()).
				Build(),
			"project_limit": resourceSchema.Int64Attribute{
				Description: "The number of projects the dashboard shows before it stops. Leaving this attribute out, which is the same as naming no limit, lets Octopus show every project the other filters leave. Octopus stores any number given to it, so a limit of zero or less leaves the dashboard with no projects to show.",
				Optional:    true,
			},
			"space_id": resourceSchema.StringAttribute{
				Description: "The space this " + DashboardConfigurationResourceDescription + " belongs to. Octopus holds one configuration per space, so changing this manages the configuration of another space rather than changing this one. Leaving it out uses the space the provider is configured with, which Octopus resolves to the default space when the provider names none.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (s DashboardConfigurationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(DashboardConfigurationResourceDescription+"s") + " Octopus holds one dashboard configuration per space for each user who filters that space's project dashboard, so this data source reports the configuration of the user the provider authenticates as. A space that has never been filtered is reported with the defaults Octopus applies to it, which are no filters at all, no limit, and inactive projects shown.",
		Attributes: map[string]datasourceSchema.Attribute{
			"hide_inactive_projects": datasourceSchema.BoolAttribute{
				Description: "Whether the dashboard hides the projects that have no releases in the environments it shows.",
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
				Description: "The number of projects the dashboard shows before it stops, or null when Octopus places no limit on it.",
				Computed:    true,
			},
			"space_id": GetSpaceIdDatasourceSchema(DashboardConfigurationResourceDescription, false),
		},
	}
}
