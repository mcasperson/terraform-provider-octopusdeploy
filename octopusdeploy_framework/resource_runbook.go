package octopusdeploy_framework

import (
	"context"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/runbooks"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.ResourceWithImportState = &runbookTypeResource{}

type runbookTypeResource struct {
	*Config
}

func NewRunbookResource() resource.Resource {
	return &runbookTypeResource{}
}

func (*runbookTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.RunbookResourceDescription)
}

func (*runbookTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.RunbookSchema{}.GetResourceSchema()
}

func (r *runbookTypeResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *runbookTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.RunbookTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := plan.Name.ValueString()
	projectId := plan.ProjectID.ValueString()

	runbook := runbooks.NewRunbook(name, projectId)
	if !plan.ID.IsNull() {
		runbook.ID = plan.ID.ValueString()
	}

	runbook.Description = plan.Description.ValueString()
	if !plan.RunbookProcessID.IsNull() && !plan.RunbookProcessID.IsUnknown() {
		runbook.RunbookProcessID = plan.RunbookProcessID.ValueString()
	}
	if !plan.PublishedRunbookSnapshotID.IsNull() && !plan.PublishedRunbookSnapshotID.IsUnknown() {
		runbook.PublishedRunbookSnapshotID = plan.PublishedRunbookSnapshotID.ValueString()
	}
	runbook.SpaceID = plan.SpaceID.ValueString()
	if !plan.MultiTenancyMode.IsNull() && !plan.MultiTenancyMode.IsUnknown() {
		runbook.MultiTenancyMode = core.TenantedDeploymentMode(plan.MultiTenancyMode.ValueString())
	}
	if !plan.ConnectivityPolicy.IsUnknown() {
		runbook.ConnectivityPolicy = schemas.MapToConnectivityPolicy(plan.ConnectivityPolicy)
	}
	if !plan.EnvironmentScope.IsNull() && !plan.EnvironmentScope.IsUnknown() {
		runbook.EnvironmentScope = plan.EnvironmentScope.ValueString()
	}
	runbook.Environments = util.ExpandStringList(plan.Environments)
	if !plan.DefaultGuidedFailureMode.IsNull() && !plan.DefaultGuidedFailureMode.IsUnknown() {
		runbook.DefaultGuidedFailureMode = plan.DefaultGuidedFailureMode.ValueString()
	}
	if !plan.RunRetentionPolicy.IsNull() {
		resp.Diagnostics.AddAttributeWarning(
			path.Root(schemas.RunbookSchemaAttributeNames.RetentionPolicy),
			"Deprecated Attribute",
			fmt.Sprintf("%s is deprecated. Please use %s instead.",
				schemas.RunbookSchemaAttributeNames.RetentionPolicy,
				schemas.RunbookSchemaAttributeNames.RetentionPolicyWithStrategy),
		)
		runbook.RunRetentionPolicy = schemas.MapToLegacyRunbookRetentionPolicy(plan.RunRetentionPolicy)
	}
	if !plan.RunRetentionPolicyWithStrategy.IsNull() {
		policy, err := schemas.MapToRunbookRetentionPolicy(plan.RunRetentionPolicyWithStrategy)
		if err != nil {
			resp.Diagnostics.AddError("failed to map runbook retention policy", err.Error())
			return
		}
		runbook.RunRetentionPolicy = policy
	}
	if !plan.ForcePackageDownload.IsUnknown() {
		runbook.ForcePackageDownload = plan.ForcePackageDownload.ValueBool()
	}

	if !plan.RunbookTags.IsNull() && !plan.RunbookTags.IsUnknown() {
		elements := plan.RunbookTags.Elements()
		runbookTags := make([]string, len(elements))
		for i, elem := range elements {
			runbookTags[i] = elem.(types.String).ValueString()
		}
		runbook.RunbookTags = runbookTags
	}

	util.Create(ctx, schemas.RunbookResourceDescription, plan)

	runbooksAreInGit, err := internal.CheckRunbookInGit(r.Config.Client, runbook.SpaceID, runbook.ProjectID)

	if err != nil {
		resp.Diagnostics.AddError("failed to check runbook git ref", err.Error())
		return
	}

	if runbooksAreInGit {
		resp.Diagnostics.AddError(
			"Unable to create a runbook in a version controlled project",
			fmt.Sprintf("Project %s keeps its runbooks in Git, which this provider does not manage. Nothing was created. Add the runbook %q to the repository, and remove it from this configuration.", runbook.ProjectID, runbook.Name),
		)
		return
	}

	createdRunbook, err := runbooks.Add(r.Config.Client, runbook)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("failed to create runbook (%s)", runbook.Name), err.Error())
		return
	}

	resp.Diagnostics.Append(plan.RefreshFromApiResponse(ctx, createdRunbook)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	util.Created(ctx, schemas.RunbookResourceDescription, createdRunbook)
}

func (r *runbookTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.RunbookTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	util.Reading(ctx, schemas.RunbookResourceDescription, state)

	runbooksAreInGit, err := internal.CheckRunbookInGit(r.Config.Client, state.SpaceID.ValueString(), state.ProjectID.ValueString())

	if err != nil {
		// Octopus deletes the runbooks of a project together with the project
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.RunbookResourceDescription); err != nil {
			resp.Diagnostics.AddError("failed to check runbook git ref", err.Error())
		}
		return
	}

	if runbooksAreInGit {
		resp.Diagnostics.AddWarning("Unable to manage CaC Runbooks via Terraform", "Runbook is in git, skipping read")
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}

	runbook, err := runbooks.GetByID(r.Config.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.RunbookResourceDescription); err != nil {
			resp.Diagnostics.AddError("failed to load runbook", err.Error())
		}
		return
	}

	resp.Diagnostics.Append(state.RefreshFromApiResponse(ctx, runbook)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)

	util.Read(ctx, schemas.RunbookResourceDescription, runbook)
}

func (r *runbookTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state schemas.RunbookTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	util.Update(ctx, schemas.RunbookResourceDescription, plan)

	runbooksAreInGit, err := internal.CheckRunbookInGit(r.Config.Client, plan.SpaceID.ValueString(), plan.ProjectID.ValueString())

	if err != nil {
		resp.Diagnostics.AddError("Unable to verify Projects Runbooks persistence settings", err.Error())
		return
	}

	if runbooksAreInGit {
		resp.Diagnostics.AddWarning("Unable to manage CaC Runbooks via Terraform", "Runbook is in git, skipping update")
		if plan.RunbookTags.IsUnknown() {
			plan.RunbookTags = state.RunbookTags
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}

	runbook, err := runbooks.GetByID(r.Config.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load runbook", err.Error())
		return
	}

	// Start from what Octopus holds, so a plan that does not know a computed
	// value does not reset it to NewRunbook's defaults.
	updatedRunbook := *runbook
	updatedRunbook.Name = plan.Name.ValueString()
	updatedRunbook.ProjectID = plan.ProjectID.ValueString()
	updatedRunbook.Description = plan.Description.ValueString()
	if !plan.RunbookProcessID.IsNull() && !plan.RunbookProcessID.IsUnknown() {
		updatedRunbook.RunbookProcessID = plan.RunbookProcessID.ValueString()
	}
	if !plan.PublishedRunbookSnapshotID.IsNull() && !plan.PublishedRunbookSnapshotID.IsUnknown() {
		updatedRunbook.PublishedRunbookSnapshotID = plan.PublishedRunbookSnapshotID.ValueString()
	}
	if !plan.MultiTenancyMode.IsNull() && !plan.MultiTenancyMode.IsUnknown() {
		updatedRunbook.MultiTenancyMode = core.TenantedDeploymentMode(plan.MultiTenancyMode.ValueString())
	}
	if !plan.ConnectivityPolicy.IsUnknown() {
		updatedRunbook.ConnectivityPolicy = schemas.MapToConnectivityPolicy(plan.ConnectivityPolicy)
	}
	if !plan.EnvironmentScope.IsNull() && !plan.EnvironmentScope.IsUnknown() {
		updatedRunbook.EnvironmentScope = plan.EnvironmentScope.ValueString()
	}
	if !plan.Environments.IsUnknown() {
		updatedRunbook.Environments = util.ExpandStringList(plan.Environments)
	}
	if !plan.DefaultGuidedFailureMode.IsNull() && !plan.DefaultGuidedFailureMode.IsUnknown() {
		updatedRunbook.DefaultGuidedFailureMode = plan.DefaultGuidedFailureMode.ValueString()
	}
	if !plan.RunRetentionPolicy.IsNull() {
		resp.Diagnostics.AddAttributeWarning(
			path.Root(schemas.RunbookSchemaAttributeNames.RetentionPolicy),
			"Deprecated Attribute",
			fmt.Sprintf("%s is deprecated. Please use %s instead.",
				schemas.RunbookSchemaAttributeNames.RetentionPolicy,
				schemas.RunbookSchemaAttributeNames.RetentionPolicyWithStrategy),
		)
		updatedRunbook.RunRetentionPolicy = schemas.MapToLegacyRunbookRetentionPolicy(plan.RunRetentionPolicy)
	}
	if !plan.RunRetentionPolicyWithStrategy.IsNull() {
		policy, err := schemas.MapToRunbookRetentionPolicy(plan.RunRetentionPolicyWithStrategy)
		if err != nil {
			resp.Diagnostics.AddError("failed to map runbook retention policy", err.Error())
			return
		}
		updatedRunbook.RunRetentionPolicy = policy
	}
	if !plan.ForcePackageDownload.IsUnknown() {
		updatedRunbook.ForcePackageDownload = plan.ForcePackageDownload.ValueBool()
	}

	if plan.RunbookTags.IsUnknown() {
		// The configuration leaves the tags to Octopus, and a request without them removes them.
		updatedRunbook.RunbookTags = runbook.RunbookTags
	}
	if !plan.RunbookTags.IsNull() && !plan.RunbookTags.IsUnknown() {
		elements := plan.RunbookTags.Elements()
		runbookTags := make([]string, len(elements))
		for i, elem := range elements {
			runbookTags[i] = elem.(types.String).ValueString()
		}
		updatedRunbook.RunbookTags = runbookTags
	}

	updatedRunbookPtr, err := runbooks.Update(r.Config.Client, &updatedRunbook)
	if err != nil {
		resp.Diagnostics.AddError("failed to update runbook", err.Error())
		return
	}
	updatedRunbook = *updatedRunbookPtr

	resp.Diagnostics.Append(plan.RefreshFromApiResponse(ctx, updatedRunbookPtr)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	util.Updated(ctx, schemas.RunbookResourceDescription, updatedRunbook)
}

func (*runbookTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *runbookTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.RunbookTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	util.Delete(ctx, schemas.RunbookResourceDescription, state)

	runbooksAreInGit, err := internal.CheckRunbookInGit(r.Config.Client, state.SpaceID.ValueString(), state.ProjectID.ValueString())

	if err != nil {
		resp.Diagnostics.AddError("Unable to verify Projects Runbooks persistence settings", err.Error())

		return
	}

	if runbooksAreInGit {
		resp.Diagnostics.AddWarning("Unable to manage CaC Runbooks via Terraform", "Runbook is in git, skipping delete")

		resp.State.RemoveResource(ctx)
		return
	}

	if err := runbooks.DeleteByID(r.Config.Client, state.SpaceID.ValueString(), state.ID.ValueString()); err != nil {
		// Already gone (e.g. deleted with its project) is a successful delete.
		if errors.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("failed to delete runbook", err.Error())
		return
	}

	util.Deleted(ctx, schemas.RunbookResourceDescription, state)
	resp.State.RemoveResource(ctx)
}
