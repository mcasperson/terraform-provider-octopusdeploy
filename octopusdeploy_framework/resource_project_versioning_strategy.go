package octopusdeploy_framework

import (
	"context"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/packages"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.ResourceWithConfigValidators = &projectVersioningStrategyResource{}

type projectVersioningStrategyResource struct {
	*Config
}

func NewProjectVersioningStrategyResource() resource.Resource {
	return &projectVersioningStrategyResource{}
}

func (r *projectVersioningStrategyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ProjectVersioningStrategyResourceName)
}

func (r *projectVersioningStrategyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.ProjectVersioningStrategySchema{}.GetResourceSchema()
}

func (r *projectVersioningStrategyResource) ConfigValidators(context.Context) []resource.ConfigValidator {
	return schemas.ProjectVersioningStrategySchema{}.GetResourceConfigValidators()
}

func (r *projectVersioningStrategyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *projectVersioningStrategyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.ProjectVersioningStrategyModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	defer lockProject(plan.ProjectID.ValueString())()
	project, err := projects.GetByID(r.Client, plan.SpaceID.ValueString(), plan.ProjectID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read associated project", err.Error())
		return
	}
	if isVersionControlled(project) {
		resp.Diagnostics.AddError("The versioning strategy is kept in the repository", versionControlledStrategyMessage(project))
		return
	}

	versioningStrategy, mappingDiags := mapStateToProjectVersioningStrategy(ctx, &plan)
	if mappingDiags.HasError() {
		resp.Diagnostics.Append(mappingDiags...)
		return
	}

	project.VersioningStrategy = versioningStrategy

	_, err = projects.Update(r.Client, project)
	if err != nil {
		resp.Diagnostics.AddError("Error updating associated project", err.Error())
		return
	}

	updatedProject, err := projects.GetByID(r.Client, plan.SpaceID.ValueString(), plan.ProjectID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read associated project", err.Error())
		return
	}

	if updatedProject.VersioningStrategy == nil {
		resp.Diagnostics.AddError("Octopus did not store the versioning strategy", "Octopus answered project "+updatedProject.GetID()+" without a versioning strategy.")
		return
	}
	resolveVersioningStrategySpaceID(&plan, updatedProject)
	mapProjectVersioningStrategyToState(updatedProject.VersioningStrategy, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *projectVersioningStrategyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.ProjectVersioningStrategyModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	project, err := projects.GetByID(r.Client, state.SpaceID.ValueString(), state.ProjectID.ValueString())
	if err != nil {
		if errors.IsNotFound(err) {
			log.Printf("[INFO] associated project (%s) not found; deleting version strategy from state", state.ProjectID.ValueString())
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read associated project", err.Error())
		return
	}
	if project.VersioningStrategy == nil {
		// The project was converted to version control, so Octopus moved the strategy to the repository.
		log.Printf("[INFO] project (%s) holds no versioning strategy; deleting it from state", state.ProjectID.ValueString())
		resp.State.RemoveResource(ctx)
		return
	}
	resolveVersioningStrategySpaceID(&state, project)
	mapProjectVersioningStrategyToState(project.VersioningStrategy, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// resolveVersioningStrategySpaceID fills an omitted space_id from the project Octopus answered,
// so a project in a space other than the provider default is still found on refresh. A
// configured space_id is kept as written.
func resolveVersioningStrategySpaceID(model *schemas.ProjectVersioningStrategyModel, project *projects.Project) {
	if (model.SpaceID.IsNull() || model.SpaceID.IsUnknown()) && project.SpaceID != "" {
		model.SpaceID = types.StringValue(project.SpaceID)
	}
}

func (r *projectVersioningStrategyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.ProjectVersioningStrategyModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	defer lockProject(plan.ProjectID.ValueString())()
	existingProject, err := projects.GetByID(r.Client, plan.SpaceID.ValueString(), plan.ProjectID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error retrieving associated project", err.Error())
		return
	}

	if isVersionControlled(existingProject) {
		resp.Diagnostics.AddError("The versioning strategy is kept in the repository", versionControlledStrategyMessage(existingProject))
		return
	}

	versioningStrategy, mappingDiags := mapStateToProjectVersioningStrategy(ctx, &plan)
	if mappingDiags.HasError() {
		resp.Diagnostics.Append(mappingDiags...)
		return
	}
	existingProject.VersioningStrategy = versioningStrategy

	_, err = projects.Update(r.Client, existingProject)
	if err != nil {
		resp.Diagnostics.AddError("Error updating associated project", err.Error())
		return
	}

	updatedProject, err := projects.GetByID(r.Client, plan.SpaceID.ValueString(), plan.ProjectID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error retrieving associated project", err.Error())
		return
	}

	if updatedProject.VersioningStrategy == nil {
		resp.Diagnostics.AddError("Octopus did not store the versioning strategy", "Octopus answered project "+updatedProject.GetID()+" without a versioning strategy.")
		return
	}
	resolveVersioningStrategySpaceID(&plan, updatedProject)
	mapProjectVersioningStrategyToState(updatedProject.VersioningStrategy, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *projectVersioningStrategyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.ProjectVersioningStrategyModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	defer lockProject(state.ProjectID.ValueString())()
	project, err := projects.GetByID(r.Client, state.SpaceID.ValueString(), state.ProjectID.ValueString())
	if errors.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error retrieving project", err.Error())
		return
	}
	if isVersionControlled(project) {
		// The strategy in the repository is not the one that this resource wrote.
		return
	}

	project.VersioningStrategy = &projects.VersioningStrategy{}
	_, err = projects.Update(r.Client, project)
	if err != nil {
		resp.Diagnostics.AddError("Error updating project to remove versioning strategy", err.Error())
		return
	}

	resp.State.RemoveResource(ctx)
}

func isVersionControlled(project *projects.Project) bool {
	return project.PersistenceSettings != nil && project.PersistenceSettings.Type() == projects.PersistenceSettingsTypeVersionControlled
}

func versionControlledStrategyMessage(project *projects.Project) string {
	return "Project " + project.GetID() + " is version controlled, and this resource can only write to the database. " +
		"Remove this resource, and use versioning_strategy of octopusdeploy_project instead."
}

func mapStateToProjectVersioningStrategy(ctx context.Context, state *schemas.ProjectVersioningStrategyModel) (*projects.VersioningStrategy, diag.Diagnostics) {
	projectVersioningStrategy := &projects.VersioningStrategy{}
	diags := diag.Diagnostics{}

	if !(state.Template.IsNull()) {
		projectVersioningStrategy.Template = state.Template.ValueString()
	}
	if !(state.DonorPackageStepID.IsNull()) {
		projectVersioningStrategy.DonorPackageStepID = state.DonorPackageStepID.ValueStringPointer()
	}

	if !state.DonorPackage.IsNull() && !state.DonorPackage.IsUnknown() {
		donorPackage := schemas.DonorPackageModel{}
		diags.Append(state.DonorPackage.As(ctx, &donorPackage, basetypes.ObjectAsOptions{})...)
		if diags.HasError() {
			return projectVersioningStrategy, diags
		}

		projectVersioningStrategy.DonorPackage = &packages.DeploymentActionPackage{
			DeploymentAction: donorPackage.DeploymentAction.ValueString(),
			PackageReference: donorPackage.PackageReference.ValueString(),
		}
	}

	return projectVersioningStrategy, diags
}

func mapProjectVersioningStrategyToState(versioningStrategy *projects.VersioningStrategy, state *schemas.ProjectVersioningStrategyModel) {
	if versioningStrategy.DonorPackageStepID != nil {
		state.DonorPackageStepID = types.StringValue(*versioningStrategy.DonorPackageStepID)
	} else {
		state.DonorPackageStepID = types.StringNull()
	}

	// Template and Donor Package are mutually exclusive options. We won't always have DonorPackage information.
	// Octopus answers an empty template when the strategy uses a donor package, and the attribute is only set when configured.
	if versioningStrategy.Template == "" {
		state.Template = types.StringNull()
	} else {
		state.Template = types.StringValue(versioningStrategy.Template)
	}

	// Octopus also fills in a donor package for a strategy that names a donor step, which the configuration never
	// writes. The donor package is only taken from Octopus when state already holds one, so that answer is not
	// reported as drift, and a configured donor package is reported as Octopus stores it.
	if versioningStrategy.DonorPackage == nil || state.DonorPackage.IsNull() {
		state.DonorPackage = types.ObjectNull(schemas.ProjectVersioningStrategyDonorPackageAttributeTypes())
	} else {
		state.DonorPackage = util.ObjectValue(
			schemas.ProjectVersioningStrategyDonorPackageAttributeTypes(),
			map[string]attr.Value{
				"deployment_action": types.StringValue(versioningStrategy.DonorPackage.DeploymentAction),
				"package_reference": types.StringValue(versioningStrategy.DonorPackage.PackageReference),
			},
		)
	}
}
