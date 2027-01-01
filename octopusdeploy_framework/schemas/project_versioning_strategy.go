package schemas

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type ProjectVersioningStrategySchema struct{}

var _ EntitySchemaWithResourceValidators = ProjectVersioningStrategySchema{}

const ProjectVersioningStrategyResourceName = "project_versioning_strategy"

func (p ProjectVersioningStrategySchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Attributes: map[string]resourceSchema.Attribute{
			"project_id": util.ResourceString().
				Description("The associated project ID.").
				PlanModifiers(stringplanmodifier.RequiresReplace()).
				Validators(versioningStrategyIDValidator{}).
				Required().
				Build(),
			"space_id": util.ResourceString().
				Description("Space ID of the associated project. When omitted, the space the project belongs to is used.").
				Optional().
				Computed().
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
				Validators(versioningStrategyIDValidator{}).
				Build(),
			"donor_package_step_id": util.ResourceString().
				Description("The donor package step ID. Octopus also reports it for a `donor_package`. Cannot be combined with `donor_package` or `template`.").
				Optional().
				Computed().
				PlanModifiers(
					keepStateWhenOmitted{},
					stringplanmodifier.RequiresReplace(),
				).
				Validators(versioningStrategyIDValidator{}).
				Build(),
			"template": util.ResourceString().
				Description("The version template, such as `#{Octopus.Version.LastMajor}.#{Octopus.Version.NextMinor}-alpha`. Cannot be combined with `donor_package` or `donor_package_step_id`.").
				Optional().
				Validators(versioningStrategyNonBlankValidator{}).
				Build(),
			"donor_package": resourceSchema.SingleNestedAttribute{
				Optional:    true,
				Description: "Donor Packages. Cannot be combined with `template` or `donor_package_step_id`.",
				Attributes: map[string]resourceSchema.Attribute{
					"deployment_action": util.ResourceString().
						Description("Deployment action.").
						Validators(versioningStrategyNonBlankValidator{}).
						Required().
						Build(),
					"package_reference": util.ResourceString().
						Description("Package reference.").
						Required().
						Build(),
				},
			},
		},
	}
}

// keepStateWhenOmitted plans donor_package_step_id when the configuration leaves it out. Octopus derives the step
// from donor_package, so the value follows that attribute:
//   - no donor_package configured: null, which is what Octopus holds for a template;
//   - donor_package unchanged from state: the value already in state, which may be null;
//   - donor_package changed: unknown, because Octopus derives a new step.
//
// The framework's UseStateForUnknown skips a null prior value, so a template strategy planned the attribute unknown,
// and RequiresReplace treated that as a change on every template edit.
type keepStateWhenOmitted struct{}

func (m keepStateWhenOmitted) Description(_ context.Context) string {
	return "Follows donor_package when the configuration leaves the attribute out."
}

func (m keepStateWhenOmitted) MarkdownDescription(_ context.Context) string {
	return "Follows donor_package when the configuration leaves the attribute out."
}

func (m keepStateWhenOmitted) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if !req.ConfigValue.IsNull() || req.State.Raw.IsNull() {
		return
	}

	var donorConfig, donorState types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("donor_package"), &donorConfig)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("donor_package"), &donorState)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if donorConfig.IsNull() {
		resp.PlanValue = types.StringNull()
		return
	}
	if donorConfig.Equal(donorState) {
		resp.PlanValue = req.StateValue
	}
}

func (p ProjectVersioningStrategySchema) GetResourceConfigValidators() []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.Conflicting(
			path.MatchRelative().AtName("donor_package").AtName("deployment_action"),
			path.MatchRoot("donor_package_step_id"),
		),
		resourcevalidator.Conflicting(
			path.MatchRoot("template"),
			path.MatchRoot("donor_package"),
		),
		resourcevalidator.Conflicting(
			path.MatchRoot("template"),
			path.MatchRoot("donor_package_step_id"),
		),
	}
}

func (p ProjectVersioningStrategySchema) GetDatasourceSchema() datasourceSchema.Schema {
	// no datasource required, returned as part of project datasource
	return datasourceSchema.Schema{}
}

type ProjectVersioningStrategyModel struct {
	ProjectID          types.String `tfsdk:"project_id"`
	SpaceID            types.String `tfsdk:"space_id"`
	DonorPackageStepID types.String `tfsdk:"donor_package_step_id"`
	Template           types.String `tfsdk:"template"`
	DonorPackage       types.Object `tfsdk:"donor_package"`
}

type DonorPackageModel struct {
	DeploymentAction types.String `tfsdk:"deployment_action"`
	PackageReference types.String `tfsdk:"package_reference"`
}

func ProjectVersioningStrategyDonorPackageAttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"deployment_action": types.StringType,
		"package_reference": types.StringType,
	}
}
