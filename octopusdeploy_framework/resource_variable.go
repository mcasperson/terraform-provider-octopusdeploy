package octopusdeploy_framework

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/variables"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const variableUnconfirmedSummary = "the variable was written, but Octopus could not be asked whether it is still there"

type variableTypeResource struct {
	*Config
}

var _ resource.ResourceWithImportState = &variableTypeResource{}
var _ resource.ResourceWithModifyPlan = &variableTypeResource{}
var _ resource.ResourceWithValidateConfig = &variableTypeResource{}

func NewVariableResource() resource.Resource {
	return &variableTypeResource{}
}

func (r *variableTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tflog.Info(ctx, fmt.Sprintf("importing variable (%s)", req.ID))

	idParts := strings.Split(req.ID, ":")
	valid := len(idParts) == 2 || len(idParts) == 3
	for _, part := range idParts {
		valid = valid && strings.TrimSpace(part) != ""
	}
	if !valid {
		resp.Diagnostics.AddError(
			"unexpected import identifier",
			fmt.Sprintf("%s_variable import must be in the form of OwnerID:VariableID (e.g. Projects-62:0906031f-68ba-4a15-afaa-657c1564e07b), or SpaceID:OwnerID:VariableID for a variable outside the space of the provider", util.GetProviderName()))
		return
	}

	if len(idParts) == 3 {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), idParts[0])...)
		idParts = idParts[1:]
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("owner_id"), idParts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), idParts[1])...)
}

func (r *variableTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetProviderName() + "_variable"
}

func (r *variableTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.VariableSchema{}.GetResourceSchema()
}

func (r *variableTypeResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *variableTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data schemas.VariableTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	variableOwnerId, err := getVariableOwnerID(&data)
	if err != nil {
		resp.Diagnostics.AddError("invalid resource configuration", err.Error())
		return
	}

	name := data.Name.ValueString()
	newVariable := variables.NewVariable(name)
	newVariable.Description = data.Description.ValueString()
	newVariable.IsSensitive = data.IsSensitive.ValueBool()
	newVariable.Type = data.Type.ValueString()
	newVariable.Scope = schemas.MapToVariableScope(data.Scope)
	newVariable.Prompt = schemas.MapToVariablePromptOptions(data.Prompt)
	newVariable.SpaceID = data.SpaceID.ValueString()

	if newVariable.IsSensitive {
		newVariable.Type = schemas.VariableTypeNames.Sensitive
		newVariable.Value = data.SensitiveValue.ValueString()
	} else {
		newVariable.Value = data.Value.ValueString()
	}

	// The variable itself must stay out of the log, because it can hold a secret.
	tflog.Info(ctx, fmt.Sprintf("creating variable (%s)", name))

	if newVariable.IsSensitive && newVariable.Value == "" {
		resp.Diagnostics.AddError("create variable failed", fmt.Sprintf("the sensitive variable %s has no value", name))
		return
	}

	change := addVariableChange(uuid.NewString(), newVariable)
	spaceID, unconfirmed, err := writeVariableSet(ctx, r.Config.Client, data.SpaceID.ValueString(), variableOwnerId.ValueString(), change)
	if err != nil {
		resp.Diagnostics.AddError("create variable failed", err.Error())
		return
	}
	if unconfirmed != nil {
		resp.Diagnostics.AddWarning(variableUnconfirmedSummary, unconfirmed.Error())
	}
	newVariable.SpaceID = spaceID

	mapVariableToState(&data, newVariable)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *variableTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var data schemas.VariableTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading variable (%s)", data.ID))

	variableOwnerID, err := getVariableOwnerID(&data)
	if err != nil {
		resp.Diagnostics.AddError("invalid resource configuration", err.Error())
		return
	}

	variableSet, err := variables.GetAll(r.Config.Client, data.SpaceID.ValueString(), variableOwnerID.ValueString())
	if err != nil && !isVariableNotFound(err) {
		// Anything else says nothing about the variable, so it has to stay in the state.
		resp.Diagnostics.AddError("unable to load variable", err.Error())
		return
	}

	variable := findVariableByID(variableSet.Variables, data.ID.ValueString())
	if err != nil || variable == nil {
		tflog.Info(ctx, fmt.Sprintf("variable (%s) not found; deleting from state", data.ID.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}

	variable.SpaceID = variableSet.SpaceID

	// The name is required, so only an import leaves it empty.
	if data.Name.IsNull() {
		mapImportedVariableToState(&data, variable)
	}
	mapVariableToState(&data, variable)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *variableTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state schemas.VariableTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("updating variable (%s)", plan.ID))

	variableOwnerId, err := getVariableOwnerID(&plan)
	if err != nil {
		resp.Diagnostics.AddError("invalid resource configuration", err.Error())
		return
	}

	name := plan.Name.ValueString()
	updatedVariable := variables.NewVariable(name)
	updatedVariable.Description = plan.Description.ValueString()
	updatedVariable.IsSensitive = plan.IsSensitive.ValueBool()
	updatedVariable.Type = plan.Type.ValueString()
	updatedVariable.Scope = schemas.MapToVariableScope(plan.Scope)
	updatedVariable.Prompt = schemas.MapToVariablePromptOptions(plan.Prompt)
	updatedVariable.SpaceID = plan.SpaceID.ValueString()

	if updatedVariable.IsSensitive {
		updatedVariable.Type = schemas.VariableTypeNames.Sensitive
		updatedVariable.Value = plan.SensitiveValue.ValueString()
	} else {
		updatedVariable.Value = plan.Value.ValueString()
	}

	updatedVariable.ID = state.ID.ValueString()

	spaceID, unconfirmed, err := writeVariableSet(ctx, r.Config.Client, plan.SpaceID.ValueString(), variableOwnerId.ValueString(), updateVariableChange(updatedVariable))
	if err != nil {
		resp.Diagnostics.AddError("update variable failed", err.Error())
		return
	}
	if unconfirmed != nil {
		resp.Diagnostics.AddWarning(variableUnconfirmedSummary, unconfirmed.Error())
	}

	updatedVariable.SpaceID = spaceID

	tflog.Info(ctx, fmt.Sprintf("variable updated (%s)", plan.ID))

	mapVariableToState(&plan, updatedVariable)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *variableTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.VariableTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("deleting variable (%s)", data.ID.ValueString()))
	variableOwnerID, err := getVariableOwnerID(&data)
	if err != nil {
		resp.Diagnostics.AddError("invalid resource configuration", err.Error())
		return
	}

	_, unconfirmed, err := writeVariableSet(ctx, r.Config.Client, data.SpaceID.ValueString(), variableOwnerID.ValueString(), deleteVariableChange(data.ID.ValueString()))
	if err != nil && !isVariableNotFound(err) {
		resp.Diagnostics.AddError("unable to delete variable", err.Error())
		return
	}
	// The variable set is gone together with its owner.
	if unconfirmed != nil && !isVariableNotFound(unconfirmed) {
		resp.Diagnostics.AddWarning(variableUnconfirmedSummary, unconfirmed.Error())
	}

	tflog.Info(ctx, fmt.Sprintf("variable deleted (%s)", data.ID))
}

func (r *variableTypeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data schemas.VariableTypeResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	names := schemas.VariableSchemaAttributeNames
	if schemas.VariablePromptHasUnusedSelectOptions(data.Prompt) {
		resp.Diagnostics.AddAttributeError(path.Root(names.Prompt), "invalid resource configuration",
			fmt.Sprintf("%s can only be used when %s is 'Select'", names.SelectOption, names.ControlType))
	}
	validateVariableName(data.Name, resp)
	validateVariableScopeAndPrompt(data, resp)
	validateVariableSelectOptions(data.Prompt, resp)

	// Validation runs again during the apply, when these are known.
	if data.IsSensitive.IsUnknown() || data.Type.IsUnknown() {
		return
	}

	if data.IsSensitive.ValueBool() && (data.SensitiveValue.IsNull() || (!data.SensitiveValue.IsUnknown() && data.SensitiveValue.ValueString() == "")) {
		resp.Diagnostics.AddAttributeError(path.Root(names.SensitiveValue), "invalid resource configuration",
			fmt.Sprintf("a sensitive variable takes its value from %s, so %s must be set", names.SensitiveValue, names.SensitiveValue))
		return
	}

	isSensitive := data.IsSensitive.ValueBool()
	hasSensitiveType := data.Type.ValueString() == schemas.VariableTypeNames.Sensitive

	if isSensitive && !hasSensitiveType {
		resp.Diagnostics.AddError(
			"invalid resource configuration",
			fmt.Sprintf("when %s is set to true, type needs to be '%s'", names.IsSensitive, schemas.VariableTypeNames.Sensitive),
		)
		return
	}

	if !isSensitive && hasSensitiveType {
		resp.Diagnostics.AddError(
			"invalid resource configuration",
			fmt.Sprintf("when type is set to '%s', %s needs to be true", schemas.VariableTypeNames.Sensitive, names.IsSensitive),
		)
		return
	}

	if isSensitive && !data.Value.IsNull() && !data.Value.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root(names.Value), "invalid resource configuration",
			fmt.Sprintf("a sensitive variable takes its value from %s, not from %s", names.SensitiveValue, names.Value))
	}

	if !isSensitive && !data.SensitiveValue.IsNull() {
		resp.Diagnostics.AddAttributeWarning(path.Root(names.SensitiveValue), "value is ignored",
			fmt.Sprintf("%s is only used when type is '%s', so it is not sent to Octopus", names.SensitiveValue, schemas.VariableTypeNames.Sensitive))
	}
}

// Octopus trims the name before checking it, so a blank or over-long name fails at the apply.
func validateVariableName(name types.String, resp *resource.ValidateConfigResponse) {
	if name.IsNull() || name.IsUnknown() {
		return
	}
	trimmed := strings.TrimSpace(name.ValueString())
	if trimmed == "" {
		resp.Diagnostics.AddAttributeError(path.Root(schemas.SchemaAttributeNames.Name), "invalid resource configuration",
			"the name must not be blank")
		return
	}
	if utf8.RuneCountInString(trimmed) > 200 {
		resp.Diagnostics.AddAttributeError(path.Root(schemas.SchemaAttributeNames.Name), "invalid resource configuration",
			"the name must be between 1 and 200 characters")
	}
}

func validateVariableScopeAndPrompt(data schemas.VariableTypeResourceModel, resp *resource.ValidateConfigResponse) {
	if data.Scope.IsNull() || data.Scope.IsUnknown() {
		return
	}
	scope := schemas.MapToVariableScope(data.Scope)
	fields := []struct {
		name   string
		values []string
	}{
		{"actions", scope.Actions}, {"channels", scope.Channels}, {"environments", scope.Environments},
		{"machines", scope.Machines}, {"processes", scope.ProcessOwners}, {"roles", scope.Roles}, {"tenant_tags", scope.TenantTags},
	}
	known := knownVariableScopeValues(data.Scope)
	for _, field := range fields {
		// An ID created in the same apply is unknown here, and MapToVariableScope answers it as "", so only the known
		// values can be checked. Terraform validates again during the apply, when every value is known.
		for _, value := range known[field.name] {
			if strings.TrimSpace(value) == "" {
				resp.Diagnostics.AddAttributeError(path.Root(schemas.VariableSchemaAttributeNames.Scope), "invalid resource configuration",
					fmt.Sprintf("scope %s must not be blank; Octopus drops empty scope members", field.name))
			}
			if field.name == "tenant_tags" {
				parts := strings.Split(value, "/")
				if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
					resp.Diagnostics.AddAttributeError(path.Root(schemas.VariableSchemaAttributeNames.Scope), "invalid resource configuration",
						fmt.Sprintf("tenant tag %q must be in the form 'TagSetName/TagName'", value))
				}
			}
		}
	}
	if !data.Prompt.IsNull() && !data.Prompt.IsUnknown() && len(data.Prompt.Elements()) > 0 {
		for _, field := range fields {
			switch field.name {
			case "actions", "machines", "roles", "tenant_tags":
				if len(field.values) > 0 {
					resp.Diagnostics.AddAttributeError(path.Root(schemas.VariableSchemaAttributeNames.Scope), "invalid resource configuration",
						"Prompted variables cannot be scoped to anything except environment, processes and channels; remove the "+field.name+" scope")
				}
			}
		}
	}
	if !data.Type.IsNull() && !data.Type.IsUnknown() && data.Type.ValueString() == schemas.VariableTypeNames.WorkerPool {
		if len(scope.Roles) > 0 || len(scope.Machines) > 0 {
			resp.Diagnostics.AddAttributeError(path.Root(schemas.VariableSchemaAttributeNames.Scope), "invalid resource configuration",
				"WorkerPool variables cannot be scoped to roles or machines")
		}
	}
}

// knownVariableScopeValues answers the known values of each scope field, keyed by attribute name, skipping the
// elements that are not known until the apply.
func knownVariableScopeValues(scope types.List) map[string][]string {
	known := map[string][]string{}
	if scope.IsNull() || scope.IsUnknown() || len(scope.Elements()) == 0 {
		return known
	}
	scopeObject, ok := scope.Elements()[0].(types.Object)
	if !ok || scopeObject.IsNull() || scopeObject.IsUnknown() {
		return known
	}
	for name, value := range scopeObject.Attributes() {
		list, ok := value.(types.List)
		if !ok || list.IsNull() || list.IsUnknown() {
			continue
		}
		for _, element := range list.Elements() {
			if text, ok := element.(types.String); ok && !text.IsNull() && !text.IsUnknown() {
				known[name] = append(known[name], text.ValueString())
			}
		}
	}
	return known
}

// Select options reach Octopus as one "value|display name" per line, so a delimiter or a line
// break inside either part corrupts the option on the way back.
func validateVariableSelectOptions(prompt types.List, resp *resource.ValidateConfigResponse) {
	if prompt.IsNull() || prompt.IsUnknown() {
		return
	}
	for _, element := range prompt.Elements() {
		promptObject, ok := element.(types.Object)
		if !ok {
			continue
		}
		displaySettings, _ := promptObject.Attributes()[schemas.VariableSchemaAttributeNames.DisplaySettings].(types.List)
		if displaySettings.IsNull() || displaySettings.IsUnknown() {
			continue
		}
		for _, setting := range displaySettings.Elements() {
			settingObject, ok := setting.(types.Object)
			if !ok {
				continue
			}
			options, _ := settingObject.Attributes()[schemas.VariableSchemaAttributeNames.SelectOption].(types.List)
			if options.IsNull() || options.IsUnknown() {
				continue
			}
			for _, option := range options.Elements() {
				attrs := option.(types.Object).Attributes()
				value, _ := attrs[schemas.VariableSchemaAttributeNames.Value].(types.String)
				displayName, _ := attrs[schemas.VariableSchemaAttributeNames.DisplayName].(types.String)
				if !value.IsNull() && !value.IsUnknown() && (strings.ContainsAny(value.ValueString(), "|\r\n")) {
					resp.Diagnostics.AddAttributeError(path.Root(schemas.VariableSchemaAttributeNames.Prompt), "invalid resource configuration",
						"select_option value must not contain '|' or a line break")
				}
				if !displayName.IsNull() && !displayName.IsUnknown() && strings.ContainsAny(displayName.ValueString(), "\r\n") {
					resp.Diagnostics.AddAttributeError(path.Root(schemas.VariableSchemaAttributeNames.Prompt), "invalid resource configuration",
						"select_option display_name must not contain a line break")
				}
			}
		}
	}
}

// ModifyPlan replaces a variable that moves to another owner or space. Octopus keeps a variable inside
// its owner's variable set, so it cannot be moved by an update.
func (r *variableTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var plan, state schemas.VariableTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Switching between project_id and owner_id is not a move when both name the same owner.
	planOwner, planErr := getVariableOwnerID(&plan)
	stateOwner, stateErr := getVariableOwnerID(&state)
	if planErr == nil && stateErr == nil && (planOwner.IsUnknown() || !strings.EqualFold(planOwner.ValueString(), stateOwner.ValueString())) {
		names := schemas.VariableSchemaAttributeNames
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root(names.OwnerID), path.Root(names.ProjectID))
	}

	// Earlier versions kept an empty space ID when the configuration left it out.
	if state.SpaceID.ValueString() != "" && (plan.SpaceID.IsUnknown() || !strings.EqualFold(plan.SpaceID.ValueString(), state.SpaceID.ValueString())) {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root(schemas.SchemaAttributeNames.SpaceID))
	}
}

func getVariableOwnerID(data *schemas.VariableTypeResourceModel) (*basetypes.StringValue, error) {
	if data.ProjectID.IsNull() && data.OwnerID.IsNull() {
		return nil, fmt.Errorf("one of %s or %s must be configured", schemas.VariableSchemaAttributeNames.ProjectID, schemas.VariableSchemaAttributeNames.OwnerID)
	} else if !data.ProjectID.IsNull() {
		return &data.ProjectID, nil
	} else {
		return &data.OwnerID, nil
	}
}

// findCreatedVariable returns the variable that was not there before. The name and the scope decide when
// there are several.
func findCreatedVariable(existingIDs map[string]bool, answered []*variables.Variable, created *variables.Variable) (*variables.Variable, error) {
	var added []*variables.Variable
	for _, candidate := range answered {
		if !existingIDs[candidate.GetID()] {
			added = append(added, candidate)
		}
	}

	if len(added) == 1 {
		return added[0], nil
	}

	for _, candidate := range added {
		if candidate.Name != strings.TrimSpace(created.Name) {
			continue
		}
		// The comparison only checks that the first scope covers the second.
		covers, err := variables.MatchesScopeStrict(&candidate.Scope, &created.Scope)
		if err != nil {
			return nil, err
		}
		covered, err := variables.MatchesScopeStrict(&created.Scope, &candidate.Scope)
		if err != nil {
			return nil, err
		}
		if covers && covered {
			return candidate, nil
		}
	}

	return nil, errors.New("unable to locate variable")
}

func findVariableByID(items []*variables.Variable, id string) *variables.Variable {
	for _, variable := range items {
		if variable.GetID() == id {
			return variable
		}
	}
	return nil
}

func isVariableNotFound(err error) bool {
	var apiError *core.APIError
	return errors.As(err, &apiError) && apiError.StatusCode == http.StatusNotFound
}

// mapImportedVariableToState fills in the attributes that mapVariableToState leaves alone while they
// are null. The secret of a sensitive variable cannot be read.
func mapImportedVariableToState(data *schemas.VariableTypeResourceModel, variable *variables.Variable) {
	data.IsSensitive = types.BoolValue(variable.IsSensitive)

	if !variable.IsSensitive && variable.Value != "" {
		data.Value = types.StringValue(variable.Value)
	}

	if variable.Prompt != nil {
		prompt := *variable.Prompt
		// Octopus answers empty display settings for a prompt that has none.
		if prompt.DisplaySettings != nil && prompt.DisplaySettings.ControlType == "" {
			prompt.DisplaySettings = nil
		}
		promptType := types.ObjectType{AttrTypes: schemas.VariablePromptOptionsObjectType()}
		data.Prompt = types.ListValueMust(promptType, []attr.Value{schemas.MapFromVariablePromptOptions(&prompt, types.ListNull(promptType))})
	}
}

func mapVariableToState(data *schemas.VariableTypeResourceModel, variable *variables.Variable) {
	// Octopus accepts an ID in any case and answers its own spelling.
	if data.SpaceID.IsUnknown() || (variable.SpaceID != "" && !strings.EqualFold(data.SpaceID.ValueString(), variable.SpaceID)) {
		data.SpaceID = types.StringValue(variable.SpaceID)
	}
	data.Name = keepUntrimmedValue(data.Name, variable.Name)
	data.Description = types.StringValue(variable.Description)
	// Octopus reports whether the calling user can edit the variable, so the answer depends on the API
	// key and must not reach the state.
	if data.IsEditable.IsNull() || data.IsEditable.IsUnknown() {
		data.IsEditable = types.BoolValue(true)
	}
	if !data.IsSensitive.IsNull() {
		data.IsSensitive = types.BoolValue(variable.IsSensitive)
	}
	data.Type = types.StringValue(variable.Type)

	if variable.IsSensitive {
		data.Value = types.StringNull()
	} else {
		if !data.Value.IsNull() {
			data.Value = types.StringValue(variable.Value)
		}
	}

	if variable.Prompt == nil {
		data.Prompt = types.ListNull(types.ObjectType{AttrTypes: schemas.VariablePromptOptionsObjectType()})
	} else if !data.Prompt.IsNull() {
		data.Prompt = types.ListValueMust(
			types.ObjectType{AttrTypes: schemas.VariablePromptOptionsObjectType()},
			[]attr.Value{schemas.MapFromVariablePromptOptions(variable.Prompt, data.Prompt)},
		)
	}

	data.Scope = schemas.MapFromVariableScopeKeepingShape(variable.Scope, data.Scope)

	data.ID = types.StringValue(variable.GetID())
}
