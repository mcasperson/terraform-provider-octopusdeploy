package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/scriptmodules"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/variables"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/uritemplates"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type scriptModuleTypeResource struct {
	*Config
}

func NewScriptModuleResource() resource.Resource {
	return &scriptModuleTypeResource{}
}

var _ resource.ResourceWithImportState = &scriptModuleTypeResource{}
var _ resource.ResourceWithModifyPlan = &scriptModuleTypeResource{}

const (
	scriptModuleContentType    = "ScriptModule"
	scriptModuleBodyPrefix     = "Octopus.Script.Module["
	scriptModuleLanguagePrefix = "Octopus.Script.Module.Language["
)

func (r *scriptModuleTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("script_module")
}

func (r *scriptModuleTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.ScriptModuleSchema{}.GetResourceSchema()
}

func (r *scriptModuleTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ModifyPlan refuses a variable_set_id that Octopus did not assign. Octopus chooses the ID while it creates the module, so
// such a value could only fail the apply after the module exists.
func (r *scriptModuleTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var configured, planSpaceID, stateID, stateSpaceID types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("variable_set_id"), &configured)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("space_id"), &planSpaceID)...)
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("variable_set_id"), &stateID)...)
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("space_id"), &stateSpaceID)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	// Another space means another module, which gets a variable set of its own
	if !strings.EqualFold(planSpaceID.ValueString(), stateSpaceID.ValueString()) {
		stateID = types.StringNull()
	}
	if err := checkScriptModuleVariableSetID(configured, stateID); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("variable_set_id"), "Invalid variable_set_id", err.Error())
	}
}

func checkScriptModuleVariableSetID(configured types.String, assigned types.String) error {
	if configured.IsNull() || configured.IsUnknown() || (!assigned.IsNull() && strings.EqualFold(configured.ValueString(), assigned.ValueString())) {
		return nil
	}
	if assigned.ValueString() == "" {
		return fmt.Errorf("Octopus assigns the variable set when it creates the script module, so it cannot be %q. Remove variable_set_id from the configuration", configured.ValueString())
	}
	return fmt.Errorf("Octopus assigned %q to this script module, and it cannot be changed to %q. Remove variable_set_id from the configuration", assigned.ValueString(), configured.ValueString())
}

func (r *scriptModuleTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.ScriptModuleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	scriptModule, err := schemas.MapFromScriptModuleToState(data)
	if err != nil {
		resp.Diagnostics.AddError("invalid script module", err.Error())
		return
	}
	// The value can be unknown while planning
	if err := checkScriptModuleVariableSetID(data.VariableSetId, types.StringNull()); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("variable_set_id"), "Invalid variable_set_id", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating Script Module: %s", scriptModule.Name))

	created, err := createScriptModule(r.Config.Client, scriptModule)
	if err != nil {
		resp.Diagnostics.AddError("unable to create script module", err.Error())
		return
	}
	// The script is stored by a second request. When that fails, the module exists already and its name is taken.
	recordCreatedEntity(ctx, resp, created.ID, created.SpaceID)

	if err := writeScript(ctx, r.Config.Client, created, scriptModule); err != nil {
		resp.Diagnostics.AddError("unable to store the script of the script module", err.Error())
		return
	}

	setScriptModule(data, created)

	tflog.Info(ctx, fmt.Sprintf("Script Module created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *scriptModuleTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.ScriptModuleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading Script Module (%s)", data.ID))

	scriptModule, err := readScriptModule(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "Script Module"); err != nil {
			resp.Diagnostics.AddError("unable to load script module", err.Error())
		}
		return
	}

	setScriptModule(data, scriptModule)

	tflog.Info(ctx, fmt.Sprintf("Script Module read (%s)", scriptModule.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *scriptModuleTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.ScriptModuleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating script module '%s'", data.ID.ValueString()))

	scriptModule, err := schemas.MapFromScriptModuleToState(data)
	if err != nil {
		resp.Diagnostics.AddError("invalid script module", err.Error())
		return
	}
	if err := checkScriptModuleVariableSetID(data.VariableSetId, state.VariableSetId); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("variable_set_id"), "Invalid variable_set_id", err.Error())
		return
	}
	scriptModule.ID = state.ID.ValueString()

	updated, err := updateScriptModule(r.Config.Client, scriptModule)
	if err != nil {
		resp.Diagnostics.AddError("unable to update script module", err.Error())
		return
	}
	if err := writeScript(ctx, r.Config.Client, updated, scriptModule); err != nil {
		resp.Diagnostics.AddError("unable to store the script of the script module", err.Error())
		return
	}

	setScriptModule(data, updated)

	tflog.Info(ctx, fmt.Sprintf("Script Module updated (%s)", data.ID))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *scriptModuleTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var data schemas.ScriptModuleResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := scriptmodules.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete script module", err.Error())
		return
	}
}

func (*scriptModuleTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFromTriggerSpace(ctx, req, resp, "id", "ScriptModuleId", "LibraryVariableSets-123")
}

// setScriptModule stores what Octopus answered. Octopus trims the name and the description, and accepts IDs in any case.
func setScriptModule(data *schemas.ScriptModuleResourceModel, scriptModule *variables.ScriptModule) {
	configured := *data
	schemas.MapToScriptModuleFromState(data, scriptModule)
	data.Name = keepUntrimmedValue(configured.Name, scriptModule.Name)
	data.Description = keepUntrimmedValue(configured.Description, scriptModule.Description)
	data.SpaceID = keepIDCase(configured.SpaceID, scriptModule.SpaceID)
	data.VariableSetId = keepIDCase(configured.VariableSetId, scriptModule.VariableSetID)
}

// The functions of the client for script modules send several requests, and do not say which one failed. They also cannot
// write the script of a module that has none yet. So the provider sends the requests itself.

func scriptModulePath(octopus *client.Client, spaceID string, id string) (string, error) {
	if spaceID == "" {
		spaceID = octopus.GetSpaceID()
	}
	parameters := map[string]any{"spaceId": spaceID}
	if id != "" {
		parameters["id"] = id
	}
	return octopus.URITemplateCache().Expand(uritemplates.LibraryVariableSets, parameters)
}

func createScriptModule(octopus *client.Client, scriptModule *variables.ScriptModule) (*variables.ScriptModule, error) {
	uri, err := scriptModulePath(octopus, scriptModule.SpaceID, "")
	if err != nil {
		return nil, err
	}
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()
	return newclient.Post[variables.ScriptModule](octopus.HttpSession(), uri, scriptModule)
}

func updateScriptModule(octopus *client.Client, scriptModule *variables.ScriptModule) (*variables.ScriptModule, error) {
	uri, err := scriptModulePath(octopus, scriptModule.SpaceID, scriptModule.ID)
	if err != nil {
		return nil, err
	}
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()
	return newclient.Put[variables.ScriptModule](octopus.HttpSession(), uri, scriptModule)
}

func readScriptModule(octopus *client.Client, spaceID string, id string) (*variables.ScriptModule, error) {
	if id == "" {
		return nil, fmt.Errorf("the ID of the script module is empty")
	}
	uri, err := scriptModulePath(octopus, spaceID, id)
	if err != nil {
		return nil, err
	}
	answer, err := newclient.Get[struct {
		variables.ScriptModule
		ContentType string
	}](octopus.HttpSession(), uri)
	if err != nil {
		return nil, err
	}
	// Library variable sets are in the same collection. Managing one here would delete its variables with it.
	if answer.ContentType != "" && answer.ContentType != scriptModuleContentType {
		return nil, fmt.Errorf("%s is a library variable set, which this resource cannot manage. Use octopusdeploy_library_variable_set instead", id)
	}

	scriptModule := &answer.ScriptModule
	set, err := variables.GetAll(octopus, scriptModule.SpaceID, scriptModule.ID)
	if err != nil {
		return nil, err
	}
	setScriptFromVariables(scriptModule, &set)
	return scriptModule, nil
}

// writeScript stores the script of a module that Octopus has just answered, and copies it to that answer.
func writeScript(ctx context.Context, octopus *client.Client, stored *variables.ScriptModule, wanted *variables.ScriptModule) error {
	_, unconfirmed, err := writeVariableSet(ctx, octopus, stored.SpaceID, stored.ID, scriptChange(stored.Name, wanted.ScriptBody, wanted.Syntax))
	if err != nil {
		return err
	}
	if unconfirmed != nil {
		tflog.Warn(ctx, fmt.Sprintf("the script of %s was stored, but could not be read again: %s", stored.ID, unconfirmed))
	}
	stored.ScriptBody = wanted.ScriptBody
	stored.Syntax = wanted.Syntax
	return nil
}

// scriptChange stores a script. A script module keeps its script and the language in two variables that are named after it.
func scriptChange(moduleName string, body string, syntax string) variableSetChange {
	wanted := []struct{ prefix, value string }{{scriptModuleBodyPrefix, body}, {scriptModuleLanguagePrefix, syntax}}

	holds := func(set *variables.VariableSet) bool {
		for _, want := range wanted {
			found := false
			for _, variable := range set.Variables {
				if variable.Name != want.prefix+moduleName+"]" {
					continue
				}
				if variable.Value != want.value {
					return false
				}
				found = true
			}
			if !found {
				return false
			}
		}
		return true
	}

	return variableSetChange{
		edit: func(set *variables.VariableSet) (bool, error) {
			if holds(set) {
				return false, nil
			}
			for _, want := range wanted {
				// Update every variable already named for this module, and reuse the first
				// bracketed one left over from an earlier name. A variable that only shares
				// the prefix (no closing bracket) belongs to somebody else and must not be renamed.
				updated := false
				for _, variable := range set.Variables {
					if variable.Name == want.prefix+moduleName+"]" {
						variable.Value = want.value
						updated = true
					}
				}
				if !updated {
					variable := findScriptVariable(set.Variables, want.prefix)
					if variable == nil {
						variable = variables.NewVariable("")
						set.Variables = append(set.Variables, variable)
					}
					variable.Name = want.prefix + moduleName + "]"
					variable.Value = want.value
				}
			}
			return true, nil
		},
		stored: func(*variables.VariableSet) {},
		holds:  holds,
	}
}

func setScriptFromVariables(scriptModule *variables.ScriptModule, set *variables.VariableSet) {
	// Only the variable named for this module is the script. A variable that merely shares
	// the prefix belongs to somebody else and must not be read as the script.
	for _, variable := range set.Variables {
		switch variable.Name {
		case scriptModuleBodyPrefix + scriptModule.Name + "]":
			scriptModule.ScriptBody = variable.Value
		case scriptModuleLanguagePrefix + scriptModule.Name + "]":
			scriptModule.Syntax = variable.Value
		}
	}
}

// findScriptVariable returns the first variable that looks like a script variable left over
// from an earlier name of the module: the prefix plus a closing bracket. A variable with
// only the prefix is not a script variable.
func findScriptVariable(all []*variables.Variable, prefix string) *variables.Variable {
	for _, variable := range all {
		if strings.HasPrefix(variable.Name, prefix) && strings.HasSuffix(variable.Name, "]") {
			return variable
		}
	}
	return nil
}

func findVariableByPrefix(all []*variables.Variable, prefix string) *variables.Variable {
	for _, variable := range all {
		if strings.HasPrefix(variable.Name, prefix) {
			return variable
		}
	}
	return nil
}
