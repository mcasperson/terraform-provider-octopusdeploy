package octopusdeploy_framework

import (
	"context"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type communityStepTemplateTypeResource struct {
	*Config
}

var (
	_ resource.ResourceWithImportState = &communityStepTemplateTypeResource{}
	_ resource.ResourceWithModifyPlan  = &communityStepTemplateTypeResource{}
)

func NewCommunityStepTemplateResource() resource.Resource {
	return &communityStepTemplateTypeResource{}
}

func (r *communityStepTemplateTypeResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("community_step_template")
}

func (r *communityStepTemplateTypeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.CommunityStepTemplateSchema{}.GetResourceSchema()
}

func (r *communityStepTemplateTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *communityStepTemplateTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	const summary = "unable to install community step template"
	entry, err := r.checkLibraryEntry(data)
	if err != nil {
		resp.Diagnostics.AddError(summary, err.Error())
		return
	}
	address, err := r.communityAddress(communityInstallationTemplate, data)
	if err != nil {
		resp.Diagnostics.AddError(summary, err.Error())
		return
	}

	// Installing a community step template creates a read only step template in the space, which is what Octopus answers.
	var installed *actiontemplates.ActionTemplate
	err = errors.RetryWhile(ctx, "Installing "+data.CommunityActionTemplateId.ValueString(), isInstallationConflict, func() error {
		installed, err = newclient.Post[actiontemplates.ActionTemplate](r.Client.HttpSession(), address, nil)
		return err
	})
	if err != nil {
		detail := err.Error()
		if isInstallationConflict(err) {
			detail += "\n\n" + r.installationConflict(data, entry.Name)
		}
		resp.Diagnostics.AddError(summary, detail)
		return
	}

	// The library can be updated between the check and the installation.
	if planned := data.Version; isOtherVersion(planned, installed.Version) {
		detail := fmt.Sprintf("The library was updated during the apply, and Octopus installed version %d instead of version %d.", installed.Version, planned.ValueInt32())
		if err := actiontemplates.DeleteByID(r.Client, installed.SpaceID, installed.ID); err != nil {
			recordCreatedEntity(ctx, resp, installed.ID, installed.SpaceID)
			detail += fmt.Sprintf(" It could not be uninstalled: %s", err)
		} else {
			detail += " It was uninstalled again."
		}
		resp.Diagnostics.AddError(summary, detail)
		return
	}

	resp.Diagnostics.Append(mapCommunityStepTemplateToResourceModel(ctx, &data, installed)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *communityStepTemplateTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Unlike the Create function, we read a community step template just like a regular action template.
	// This is because the community step template is installed in the current space and is accessed via the action templates API.
	actionTemplate, err := actiontemplates.GetByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "action template"); err != nil {
			resp.Diagnostics.AddError("unable to load community step template", err.Error())
		}
		return
	}

	// The next plan would replace it, which deletes the work of somebody else for good.
	if actionTemplate.CommunityActionTemplateID == "" {
		resp.Diagnostics.AddError("The step template was not installed from the community library",
			fmt.Sprintf("%s (%q) is a custom step template. Manage it with the resource octopusdeploy_step_template. If it is already in the state of this resource, remove it with terraform state rm.", actionTemplate.ID, actionTemplate.Name))
		return
	}

	resp.Diagnostics.Append(mapCommunityStepTemplateToResourceModel(ctx, &data, actionTemplate)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Update upgrades the installed step template to the version the library holds. Nothing else about it can change.
func (r *communityStepTemplateTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.Version.Equal(state.Version) {
		// Only the case of an ID differs. Octopus accepts both.
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}

	const summary = "unable to upgrade community step template"
	installed, err := actiontemplates.GetByID(r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err == nil && isOtherVersion(plan.Version, installed.Version) {
		if _, err = r.checkLibraryEntry(plan); err == nil {
			var address string
			if address, err = r.communityAddress(communityInstallationTemplate, plan); err == nil {
				installed, err = newclient.Put[actiontemplates.ActionTemplate](r.Client.HttpSession(), address, nil)
			}
		}
	}
	if err != nil {
		resp.Diagnostics.AddError(summary, err.Error())
		return
	}

	planned := plan.Version
	resp.Diagnostics.Append(mapCommunityStepTemplateToResourceModel(ctx, &plan, installed)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if isOtherVersion(planned, installed.Version) {
		resp.Diagnostics.AddError(summary, fmt.Sprintf("The library was updated during the apply, and Octopus installed version %d instead of version %d. An upgrade cannot be undone, so review that version.", installed.Version, planned.ValueInt32()))
	}
}

// Delete is used to uninstall the community step template by deleting the action template that was created when the community step template was installed.
func (r *communityStepTemplateTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := errors.RetryOnTransientFailure(ctx, "Deleting "+data.ID.ValueString(), func() error {
		return actiontemplates.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
	})
	if err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete step template", err.Error())
	}
}

// The act of creating a community step template is actually installing a step template into the space.
// The thing we return to the user is a regular action template, which is what they will use in their deployments.
func mapCommunityStepTemplateToResourceModel(ctx context.Context, data *schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel, at *actiontemplates.ActionTemplate) diag.Diagnostics {
	resp := diag.Diagnostics{}

	data.ID = types.StringValue(at.ID)
	data.SpaceID = keepIDCase(data.SpaceID, at.SpaceID)
	data.Name = types.StringValue(at.Name)
	data.Version = types.Int32Value(at.Version)
	data.Description = types.StringValue(at.Description)
	data.CommunityActionTemplateId = keepIDCase(data.CommunityActionTemplateId, at.CommunityActionTemplateID)
	data.ActionType = types.StringValue(at.ActionType)

	// Parameters
	sParams, dg := convertStepTemplateToParameterAttributes(ctx, at.Parameters, data.Parameters)
	resp.Append(dg...)
	data.Parameters = sParams

	// Properties
	stringProps := make(map[string]attr.Value, len(at.Properties))
	for keys, value := range at.Properties {
		stringProps[keys] = types.StringValue(value.Value)
	}
	props, dg := types.MapValue(types.StringType, stringProps)
	resp.Append(dg...)
	data.Properties = props

	// Packages
	pkgs, dg := convertStepTemplateToPackageAttributes(at.Packages)
	resp.Append(dg...)
	data.Packages = pkgs

	return resp
}
