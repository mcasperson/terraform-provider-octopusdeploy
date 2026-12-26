package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/spaces"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	communityEntryTemplate        = "/api/communityactiontemplates/{id}"
	communityInstallationTemplate = "/api/communityactiontemplates/{id}/installation{/spaceId}"
	communityInstalledTemplate    = "/api/communityactiontemplates/{id}/actiontemplate{/spaceId}"
	packagePropertyPrefix         = "Octopus.Action.Package."
)

var communityStepTemplateImportID = regexp.MustCompile(`^((?i:spaces)-\d+:)?(?i:actiontemplates)-\d+$`)

// ModifyPlan refuses an entry that cannot be installed, because a replacement uninstalls the old step template first. For
// a version that is named, it plans what will be installed, so that the script can be reviewed.
func (r *communityStepTemplateTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.Config == nil || r.Client == nil || req.Plan.Raw.IsNull() {
		return
	}
	var config, plan, state schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	exists := !req.State.Raw.IsNull()
	if exists {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	isSame := func(planned, current types.String) bool {
		return !planned.IsUnknown() && strings.EqualFold(planned.ValueString(), current.ValueString())
	}
	installs := !exists || !isSame(plan.CommunityActionTemplateId, state.CommunityActionTemplateId) || !isSame(plan.SpaceID, state.SpaceID)
	if !installs && plan.Version.Equal(state.Version) {
		return
	}
	markInstalledUnknown(&plan)
	if installs && config.Version.IsNull() {
		plan.Version = types.Int32Unknown() // Not the version of the step template that is replaced
	}
	if installs && !config.SpaceID.IsNull() && !config.SpaceID.IsUnknown() {
		if _, err := spaces.GetByID(r.Client, config.SpaceID.ValueString()); errors.IsNotFound(err) {
			resp.Diagnostics.AddAttributeError(path.Root("space_id"), "The space does not exist",
				fmt.Sprintf("Octopus has no space %s, or the user of the provider cannot see it.", config.SpaceID.ValueString()))
			return
		}
	}

	if !plan.CommunityActionTemplateId.IsUnknown() {
		entry, err := r.libraryEntry(plan.CommunityActionTemplateId.ValueString())
		pinned := !plan.Version.IsUnknown()
		switch {
		case errors.IsNotFound(err) && installs:
			resp.Diagnostics.AddAttributeError(path.Root("community_action_template_id"), "The community library has no such entry", missingEntryMessage(plan)+
				" To destroy a step template that no longer exists, use terraform destroy -refresh=false.")
			return
		case err != nil: // The apply reports it
		case pinned && entry.Version != plan.Version.ValueInt32() && (installs || state.Version.ValueInt32() < plan.Version.ValueInt32()):
			resp.Diagnostics.AddAttributeError(path.Root("version"), "The community library holds another version", otherVersionMessage(plan, entry))
			return
		case pinned && entry.Version != plan.Version.ValueInt32():
			// Somebody upgraded it in Octopus. Not an error, because that would also stop terraform destroy.
			resp.Diagnostics.AddAttributeWarning(path.Root("version"), "The step template cannot be changed to this version",
				fmt.Sprintf("Octopus holds version %d of the installed step template. %s The apply will fail.", state.Version.ValueInt32(), otherVersionMessage(plan, entry)))
		case pinned:
			planLibraryEntry(&plan, entry)
		}
		if err == nil && installs && !config.SpaceID.IsUnknown() {
			if problem := r.installationConflict(plan, entry.Name); problem != "" {
				resp.Diagnostics.AddAttributeWarning(path.Root("community_action_template_id"), "The step template may not be installed",
					problem+" The apply fails, unless it also removes that step template.")
			}
		}
	}
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

func markInstalledUnknown(plan *schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel) {
	plan.Name, plan.Description, plan.ActionType = types.StringUnknown(), types.StringUnknown(), types.StringUnknown()
	plan.Properties = types.MapUnknown(types.StringType)
	plan.Packages = types.ListUnknown(types.ObjectType{AttrTypes: schemas.GetStepTemplatePackageTypeAttributes()})
	plan.Parameters = types.ListUnknown(types.ObjectType{AttrTypes: schemas.GetStepTemplateParameterTypeAttributes()})
}

// planLibraryEntry plans the values that Octopus copies as they are. It rewrites the properties about packages and trims
// the description, so these stay unknown.
func planLibraryEntry(plan *schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel, entry *actions.CommunityActionTemplate) {
	plan.Name, plan.ActionType = types.StringValue(entry.Name), types.StringValue(entry.Type)
	properties := make(map[string]attr.Value, len(entry.Properties))
	inline := entry.Properties["Octopus.Action.Script.ScriptSource"].Value == "Inline" && len(entry.Packages) == 0
	for name, value := range entry.Properties {
		if !inline || value.IsSensitive || strings.HasPrefix(name, packagePropertyPrefix) {
			return
		}
		properties[name] = types.StringValue(value.Value)
	}
	if inline {
		plan.Properties = types.MapValueMust(types.StringType, properties)
	}
}

// installationConflict describes the step template that keeps Octopus from installing the entry, or answers nothing.
func (r *communityStepTemplateTypeResource) installationConflict(template schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel, name string) string {
	spaceID := r.installationSpace(template)
	if address, err := r.communityAddress(communityInstalledTemplate, template); err == nil {
		if installed, err := newclient.Get[actiontemplates.ActionTemplate](r.Client.HttpSession(), address); err == nil && installed.ID != "" {
			return fmt.Sprintf("%q is already installed in the space %s as %s, and a space can hold it only once. To manage that one, import %s:%s. After renaming a resource, use a moved block. To replace a step template by the same entry, do not use create_before_destroy.",
				installed.Name, installed.SpaceID, installed.ID, installed.SpaceID, installed.ID)
		}
	}
	if found, err := actiontemplates.GetByQuery(r.Client, spaceID, actiontemplates.Query{PartialName: name, Take: 100}); err == nil {
		for _, other := range found.Items {
			if strings.EqualFold(other.Name, name) {
				return fmt.Sprintf("The space %s already has the step template %s with the name %q, and names must be unique.", other.SpaceID, other.ID, other.Name)
			}
		}
	}
	return ""
}

func (r *communityStepTemplateTypeResource) installationSpace(template schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel) string {
	if spaceID := template.SpaceID.ValueString(); spaceID != "" {
		return spaceID
	}
	return r.Client.GetSpaceID()
}

func (r *communityStepTemplateTypeResource) communityAddress(template string, plan schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel) (string, error) {
	values := map[string]any{"id": plan.CommunityActionTemplateId.ValueString()}
	if spaceID := r.installationSpace(plan); spaceID != "" {
		values["spaceId"] = spaceID
	}
	return r.Client.URITemplateCache().Expand(template, values)
}

func (r *communityStepTemplateTypeResource) libraryEntry(id string) (*actions.CommunityActionTemplate, error) {
	address, err := r.Client.URITemplateCache().Expand(communityEntryTemplate, map[string]any{"id": id})
	if err != nil {
		return nil, err
	}
	return newclient.Get[actions.CommunityActionTemplate](r.Client.HttpSession(), address)
}

// checkLibraryEntry reports why the entry cannot be installed. Octopus fails with an exception for one that is missing.
func (r *communityStepTemplateTypeResource) checkLibraryEntry(plan schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel) (*actions.CommunityActionTemplate, error) {
	entry, err := r.libraryEntry(plan.CommunityActionTemplateId.ValueString())
	switch {
	case errors.IsNotFound(err):
		return nil, fmt.Errorf("%s", missingEntryMessage(plan))
	case err != nil:
		return nil, err
	case isOtherVersion(plan.Version, entry.Version):
		return nil, fmt.Errorf("%s", otherVersionMessage(plan, entry))
	}
	return entry, nil
}

func isOtherVersion(planned types.Int32, version int32) bool {
	return !planned.IsNull() && !planned.IsUnknown() && planned.ValueInt32() != version
}

func missingEntryMessage(plan schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel) string {
	return fmt.Sprintf("The copy of the community library that this Octopus instance holds has no entry %s. The IDs are different on every instance, and an entry disappears when it is removed from library.octopus.com. Use the octopusdeploy_community_step_template data source to find the ID.",
		plan.CommunityActionTemplateId.ValueString())
}

func otherVersionMessage(plan schemas.StepTemplateFromCommunityStepTemplateTypeResourceModel, entry *actions.CommunityActionTemplate) string {
	return fmt.Sprintf("The library holds version %d of %q, and the configuration names version %d. Octopus can only install the version that the library holds. Review that version, and then set version = %d.",
		entry.Version, entry.Name, plan.Version.ValueInt32(), entry.Version)
}

// isInstallationConflict reports whether another step template is in the way. It can be one that the same apply is
// about to delete, for example after the resource was renamed.
func isInstallationConflict(err error) bool {
	return strings.Contains(err.Error(), "is already installed") || strings.Contains(err.Error(), "An action template with this name already exists")
}

// ImportState accepts the ID of a step template in the provider's space, or <space-id>:<step-template-id>.
func (*communityStepTemplateTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !communityStepTemplateImportID.MatchString(req.ID) {
		resp.Diagnostics.AddError("Incorrect Import Identifier",
			fmt.Sprintf("%q is not the ID of an installed step template, such as ActionTemplates-1, or <space-id>:<step-template-id>, such as Spaces-1:ActionTemplates-1. The ID of the entry in the community library cannot be imported.", req.ID))
		return
	}
	importFromTriggerSpace(ctx, req, resp, "id", "ActionTemplateId", "ActionTemplates-1")
}
