package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/gitdependencies"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/packages"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type stepTemplateTypeResource struct {
	*Config
}

var (
	_ resource.ResourceWithImportState    = &stepTemplateTypeResource{}
	_ resource.ResourceWithValidateConfig = &stepTemplateTypeResource{}
	_ resource.ResourceWithModifyPlan     = &stepTemplateTypeResource{}
)

func NewStepTemplateResource() resource.Resource {
	return &stepTemplateTypeResource{}
}

func (r *stepTemplateTypeResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("step_template")
}

func (r *stepTemplateTypeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.StepTemplateSchema{}.GetResourceSchema()
}

func (r *stepTemplateTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// stepTemplateImportID is an action template ID, or a space ID and an action template ID.
// A bare ID leaves space_id unset, so Read falls back to the provider's space.
var stepTemplateImportID = regexp.MustCompile(`^((?i:spaces)-\d+:)?(?i:actiontemplates)-\d+$`)

func (*stepTemplateTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !stepTemplateImportID.MatchString(req.ID) {
		resp.Diagnostics.AddError("Incorrect Import Identifier",
			fmt.Sprintf("%q is not an action template ID, such as ActionTemplates-1, or <space-id>:<action-template-id>, such as Spaces-1:ActionTemplates-1.", req.ID))
		return
	}
	importFromTriggerSpace(ctx, req, resp, "id", "ActionTemplateId", "ActionTemplates-1")
}

func (r *stepTemplateTypeResource) ValidateConfig(ctx context.Context, request resource.ValidateConfigRequest, response *resource.ValidateConfigResponse) {
	var data schemas.StepTemplateTypeResourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &data)...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(validateStepTemplateParameters(ctx, &data)...)
	response.Diagnostics.Append(validateStepTemplateGitDependencies(ctx, &data)...)

	if !data.StepPackageId.IsNull() && !data.StepPackageId.IsUnknown() && !data.ActionType.IsUnknown() && !data.StepPackageId.Equal(data.ActionType) {
		response.Diagnostics.AddAttributeWarning(
			path.Root("step_package_id"),
			"The step package ID is ignored",
			fmt.Sprintf("Octopus derives the step package from action_type (%q), so %q is not sent. Remove step_package_id from the configuration.", data.ActionType.ValueString(), data.StepPackageId.ValueString()),
		)
	}
}

// ModifyPlan fills in the step package ID, which Octopus derives from the action type. It leaves
// a known value alone: removing step_package_id from the configuration changes nothing in Octopus,
// and an update that starts here would keep the version planned as it was.
func (r *stepTemplateTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	// An update cannot move a step template between spaces: the write goes to the
	// space recorded in state, so a changed space_id must recreate the template.
	if !req.State.Raw.IsNull() {
		var state, plan schemas.StepTemplateTypeResourceModel
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
		if !resp.Diagnostics.HasError() && state.SpaceID.ValueString() != "" && !plan.SpaceID.IsUnknown() && !strings.EqualFold(plan.SpaceID.ValueString(), state.SpaceID.ValueString()) {
			resp.RequiresReplace = append(resp.RequiresReplace, path.Root("space_id"))
		}
	}

	var configured, planned, actionType types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("step_package_id"), &configured)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("step_package_id"), &planned)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("action_type"), &actionType)...)
	if resp.Diagnostics.HasError() || !configured.IsNull() || !planned.IsUnknown() {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("step_package_id"), actionType)...)
}

func (r *stepTemplateTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data schemas.StepTemplateTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	newActionTemplate, dg := mapStepTemplateResourceModelToActionTemplate(ctx, data)
	resp.Diagnostics.Append(dg...)
	if resp.Diagnostics.HasError() {
		return
	}

	actionTemplate, err := actiontemplates.Add(r.Config.Client, newActionTemplate)
	if err != nil {
		resp.Diagnostics.AddError("unable to create step template", err.Error())
		return
	}

	resp.Diagnostics.Append(mapStepTemplateToResourceModel(ctx, &data, actionTemplate)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *stepTemplateTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data schemas.StepTemplateTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := data.SpaceID.ValueString()
	if spaceID == "" {
		// A bare import leaves space_id unset; read from the provider's space.
		spaceID = r.Config.SpaceID
	}
	actionTemplate, err := actiontemplates.GetByID(r.Config.Client, spaceID, data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "action template"); err != nil {
			resp.Diagnostics.AddError("unable to load step template", err.Error())
		}
		return
	}

	resp.Diagnostics.Append(mapStepTemplateToResourceModel(ctx, &data, actionTemplate)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *stepTemplateTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state schemas.StepTemplateTypeResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	at, err := actiontemplates.GetByID(r.Config.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load step template", err.Error())
		return
	}

	actionTemplateUpdate, dg := mapStepTemplateResourceModelToActionTemplate(ctx, data)
	resp.Diagnostics.Append(dg...)
	if resp.Diagnostics.HasError() {
		return
	}
	actionTemplateUpdate.ID = at.ID
	actionTemplateUpdate.SpaceID = at.SpaceID
	actionTemplateUpdate.Version = at.Version

	updatedActionTemplate, err := actiontemplates.Update(r.Config.Client, actionTemplateUpdate)
	if err != nil {
		resp.Diagnostics.AddError("unable to update step template", err.Error())
		return
	}

	resp.Diagnostics.Append(mapStepTemplateToResourceModel(ctx, &data, updatedActionTemplate)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *stepTemplateTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.StepTemplateTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := actiontemplates.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil {
		// Destroying a template already deleted outside Terraform is a success.
		if !errors.IsNotFound(err) {
			resp.Diagnostics.AddError("unable to delete step template", err.Error())
		}
		return
	}
}

func mapStepTemplateToResourceModel(ctx context.Context, data *schemas.StepTemplateTypeResourceModel, at *actiontemplates.ActionTemplate) diag.Diagnostics {
	resp := diag.Diagnostics{}

	data.ID = types.StringValue(at.ID)
	data.SpaceID = types.StringValue(at.SpaceID)
	data.Name = keepUntrimmedValue(data.Name, at.Name)
	data.Version = types.Int32Value(at.Version)
	data.Description = keepUntrimmedValue(data.Description, at.Description)
	data.CommunityActionTemplateId = types.StringValue(at.CommunityActionTemplateID)
	data.ActionType = types.StringValue(at.ActionType)
	if data.StepPackageId.IsNull() || data.StepPackageId.IsUnknown() {
		data.StepPackageId = data.ActionType
	}

	// Parameters
	sParams, dg := convertStepTemplateToParameterAttributes(ctx, at.Parameters, data.Parameters)
	resp.Append(dg...)
	data.Parameters = sParams

	// Properties
	stringProps := make(map[string]attr.Value, len(at.Properties))
	for keys, value := range at.Properties {
		stringProps[keys] = types.StringValue(value.Value)
	}
	if !data.Properties.IsNull() && !data.Properties.IsUnknown() {
		configuredProps := make(map[string]types.String, len(data.Properties.Elements()))
		resp.Append(data.Properties.ElementsAs(ctx, &configuredProps, false)...)
		keepConfiguredEmptyValues(stringProps, configuredProps)
	}
	props, dg := types.MapValue(types.StringType, stringProps)
	resp.Append(dg...)
	data.Properties = props

	// Packages
	pkgs, dg := convertStepTemplateToPackageAttributes(at.Packages)
	resp.Append(dg...)
	data.Packages = pkgs

	//GitDependencies
	gitDepends, dg := convertStepTemplateToGitDependencyAttributes(at.GitDependencies)
	resp.Append(dg...)
	data.GitDependencies = gitDepends

	return resp
}

func mapStepTemplateResourceModelToActionTemplate(ctx context.Context, data schemas.StepTemplateTypeResourceModel) (*actiontemplates.ActionTemplate, diag.Diagnostics) {
	resp := diag.Diagnostics{}
	at := actiontemplates.NewActionTemplate(data.Name.ValueString(), data.ActionType.ValueString())

	at.SpaceID = data.SpaceID.ValueString()
	at.Description = data.Description.ValueString()
	if !data.CommunityActionTemplateId.IsNull() {
		at.CommunityActionTemplateID = data.CommunityActionTemplateId.ValueString()
	}

	pkgs := make([]schemas.StepTemplatePackageType, 0, len(data.Packages.Elements()))
	resp.Append(data.Packages.ElementsAs(ctx, &pkgs, false)...)
	if resp.HasError() {
		return at, resp
	}

	props := make(map[string]types.String, len(data.Properties.Elements()))
	resp.Append(data.Properties.ElementsAs(ctx, &props, false)...)
	if resp.HasError() {
		return at, resp
	}

	params := make([]schemas.StepTemplateParameterType, 0, len(data.Parameters.Elements()))
	resp.Append(data.Parameters.ElementsAs(ctx, &params, false)...)
	if resp.HasError() {
		return at, resp
	}

	gitDepends := make([]schemas.StepTemplateGitDependencyType, 0, len(data.GitDependencies.Elements()))
	resp.Append(data.GitDependencies.ElementsAs(ctx, &gitDepends, false)...)
	if resp.HasError() {
		return at, resp
	}

	if len(props) > 0 {
		templateProps := make(map[string]core.PropertyValue, len(props))
		for key, val := range props {
			templateProps[key] = core.NewPropertyValue(val.ValueString(), false)
		}
		at.Properties = templateProps
	} else {
		at.Properties = make(map[string]core.PropertyValue)
	}

	at.Packages = make([]packages.PackageReference, len(pkgs))
	if len(pkgs) > 0 {
		for i, val := range pkgs {
			pkgProps := convertAttributeStepTemplatePackageProperty(val.Properties.Attributes())
			pkgRef := packages.PackageReference{
				AcquisitionLocation: val.AcquisitionLocation.ValueString(),
				FeedID:              val.FeedID.ValueString(),
				Properties:          pkgProps,
				Name:                val.Name.ValueString(),
				PackageID:           val.PackageID.ValueString(),
				Version:             val.Version.ValueString(),
			}
			pkgRef.ID = val.ID.ValueString()
			at.Packages[i] = pkgRef
		}
	}

	parameters, parameterDiags := mapStepTemplateParametersFromState(params)
	resp.Append(parameterDiags...)
	at.Parameters = parameters

	at.GitDependencies = make([]gitdependencies.GitDependency, len(gitDepends))
	if len(gitDepends) > 0 {
		for i, val := range gitDepends {
			var filePathFilters []string
			if err := val.FilePathFilters.ElementsAs(context.Background(), &filePathFilters, false); err != nil {
				return at, resp
			}
			at.GitDependencies[i] = gitdependencies.GitDependency{
				Name:              val.Name.ValueString(),
				RepositoryUri:     val.RepositoryUri.ValueString(),
				DefaultBranch:     val.DefaultBranch.ValueString(),
				GitCredentialType: val.GitCredentialType.ValueString(),
				FilePathFilters:   filePathFilters,
				GitCredentialId:   val.GitCredentialId.ValueString(),
			}
		}
	}

	if resp.HasError() {
		return at, resp
	}
	return at, resp
}

func mapStepTemplateParametersFromState(stateParameters []schemas.StepTemplateParameterType) ([]actiontemplates.ActionTemplateParameter, diag.Diagnostics) {
	diags := diag.Diagnostics{}

	templateParameters := make([]actiontemplates.ActionTemplateParameter, len(stateParameters))
	if len(stateParameters) == 0 {
		return templateParameters, diags
	}

	paramIDMap := make(map[string]bool, len(stateParameters))
	for i, val := range stateParameters {
		// Values that were unknown while planning have not been through ValidateConfig.
		diags.Append(validateStepTemplateParameterDefaultValue(val)...)

		templateParameter := actiontemplates.ActionTemplateParameter{
			Name:            val.Name.ValueString(),
			Label:           val.Label.ValueString(),
			HelpText:        val.HelpText.ValueString(),
			DisplaySettings: util.ConvertAttrStringMapToStringMap(val.DisplaySettings.Elements()),
		}

		// Determine default value
		defaultValue := val.DefaultValue.ValueString()
		isSensitive := false
		if val.DefaultSensitiveValue.ValueString() != "" {
			// An empty sensitive value tells Octopus to keep the default it holds, so clearing the secret has
			// to be sent as an empty plain value instead.
			defaultValue = val.DefaultSensitiveValue.ValueString()
			isSensitive = true
		}
		value := core.NewPropertyValue(defaultValue, isSensitive)
		templateParameter.DefaultValue = &value

		// Confirm unique Id
		id := val.ID.ValueString()
		if _, ok := paramIDMap[id]; ok {
			diags.AddError("ID conflict", fmt.Sprintf("conflicting UUID's within parameters list: %s", id))
		}
		paramIDMap[id] = true
		templateParameter.ID = id

		templateParameters[i] = templateParameter
	}

	return templateParameters, diags
}

func convertStepTemplateToPackageAttributes(atPackage []packages.PackageReference) (types.List, diag.Diagnostics) {
	resp := diag.Diagnostics{}
	pkgs := make([]attr.Value, len(atPackage))
	for key, val := range atPackage {
		mapVal, dg := convertStepTemplatePackageAttribute(val)
		resp.Append(dg...)
		if resp.HasError() {
			return types.ListNull(types.ObjectType{AttrTypes: schemas.GetStepTemplatePackageTypeAttributes()}), resp
		}
		pkgs[key] = mapVal
	}
	pkgSet, dg := types.ListValue(types.ObjectType{AttrTypes: schemas.GetStepTemplatePackageTypeAttributes()}, pkgs)
	resp.Append(dg...)
	if resp.HasError() {
		return types.ListNull(types.ObjectType{AttrTypes: schemas.GetStepTemplatePackageTypeAttributes()}), resp
	}
	return pkgSet, dg
}

func convertStepTemplateToParameterAttributes(ctx context.Context, atParams []actiontemplates.ActionTemplateParameter, stateParameters types.List) (types.List, diag.Diagnostics) {
	diags := diag.Diagnostics{}

	lookup := make(map[string]*schemas.StepTemplateParameterType)
	if !(stateParameters.IsNull() || stateParameters.IsUnknown()) {
		stateElements := make([]schemas.StepTemplateParameterType, 0, len(stateParameters.Elements()))
		diags.Append(stateParameters.ElementsAs(ctx, &stateElements, false)...)
		if diags.HasError() {
			return types.ListNull(types.ObjectType{AttrTypes: schemas.GetStepTemplateParameterTypeAttributes()}), diags
		}

		for _, stateParameter := range stateElements {
			lookup[stateParameter.ID.ValueString()] = &stateParameter
		}
	}

	parameters := make([]attr.Value, len(atParams))
	for i, val := range atParams {
		objVal, dg := convertStepTemplateParameterAttribute(val, lookup[val.ID])
		diags.Append(dg...)
		if diags.HasError() {
			return types.ListNull(types.ObjectType{AttrTypes: schemas.GetStepTemplateParameterTypeAttributes()}), diags
		}
		parameters[i] = objVal
	}

	parametersList, dg := types.ListValue(types.ObjectType{AttrTypes: schemas.GetStepTemplateParameterTypeAttributes()}, parameters)
	diags.Append(dg...)

	if diags.HasError() {
		return types.ListNull(types.ObjectType{AttrTypes: schemas.GetStepTemplateParameterTypeAttributes()}), diags
	}

	return parametersList, diags
}

func convertStepTemplateToGitDependencyAttributes(atParams []gitdependencies.GitDependency) (types.List, diag.Diagnostics) {
	resp := diag.Diagnostics{}
	params := make([]attr.Value, len(atParams))
	for i, val := range atParams {
		objVal, dg := convertStepTemplateGitDependencyAttribute(val)
		resp.Append(dg...)
		if resp.HasError() {
			return types.ListNull(types.ObjectType{AttrTypes: schemas.GetStepTemplateGitDependencyTypeAttributes()}), resp
		}
		params[i] = objVal
	}
	sParams, dg := types.ListValue(types.ObjectType{AttrTypes: schemas.GetStepTemplateGitDependencyTypeAttributes()}, params)
	resp.Append(dg...)
	if resp.HasError() {
		return types.ListNull(types.ObjectType{AttrTypes: schemas.GetStepTemplateGitDependencyTypeAttributes()}), resp
	}
	return sParams, resp
}

func convertStepTemplateGitDependencyAttribute(atp gitdependencies.GitDependency) (types.Object, diag.Diagnostics) {
	filePathFilters, dg := types.ListValue(types.StringType, util.ToValueSlice(atp.FilePathFilters))
	if dg.HasError() {
		return types.ObjectNull(schemas.GetStepTemplateGitDependencyTypeAttributes()), dg
	}
	return types.ObjectValue(schemas.GetStepTemplateGitDependencyTypeAttributes(), map[string]attr.Value{
		"name":                types.StringValue(atp.Name),
		"repository_uri":      types.StringValue(atp.RepositoryUri),
		"default_branch":      types.StringValue(atp.DefaultBranch),
		"git_credential_type": types.StringValue(atp.GitCredentialType),
		"file_path_filters":   filePathFilters,
		"git_credential_id":   types.StringValue(atp.GitCredentialId),
	})
}

func convertStepTemplateParameterAttribute(atp actiontemplates.ActionTemplateParameter, stateParameter *schemas.StepTemplateParameterType) (types.Object, diag.Diagnostics) {
	displaySettings, dg := types.MapValue(types.StringType, util.ConvertStringMapToAttrStringMap(atp.DisplaySettings))

	if dg.HasError() {
		return types.ObjectNull(schemas.GetStepTemplateParameterTypeAttributes()), dg
	}

	// Set sensitive value to the value from current state.
	// This to avoid difference between planned and applied values ("unexpected new value"),
	// because Server never returns sensitive values from the API
	defaultValue := types.StringValue("")
	defaultSensitiveValue := types.StringNull()
	if atp.DefaultValue == nil {
		defaultValue = types.StringValue("")
	} else if atp.DefaultValue.IsSensitive && stateParameter != nil {
		// Octopus holds a secret, so an empty value in the state is out of date: leave it null to plan the change
		if stateParameter.DefaultSensitiveValue.ValueString() != "" {
			defaultSensitiveValue = stateParameter.DefaultSensitiveValue
		}
	} else {
		defaultValue = types.StringValue(atp.DefaultValue.Value)
	}

	name := types.StringValue(atp.Name)
	label := types.StringValue(atp.Label)
	if stateParameter != nil {
		// Octopus doesn't distinguish an empty secret from no default
		hasNoDefault := atp.DefaultValue == nil || (!atp.DefaultValue.IsSensitive && atp.DefaultValue.Value == "")
		if hasNoDefault && stateParameter.DefaultSensitiveValue.Equal(types.StringValue("")) {
			defaultSensitiveValue = stateParameter.DefaultSensitiveValue
		}

		name = keepUntrimmedValue(stateParameter.Name, atp.Name)
		label = keepUntrimmedValue(stateParameter.Label, atp.Label)
	}

	return types.ObjectValue(schemas.GetStepTemplateParameterTypeAttributes(), map[string]attr.Value{
		"id":                      types.StringValue(atp.ID),
		"name":                    name,
		"label":                   label,
		"help_text":               types.StringValue(atp.HelpText),
		"default_value":           defaultValue,
		"default_sensitive_value": defaultSensitiveValue,
		"display_settings":        displaySettings,
	})
}

func convertStepTemplatePackageAttribute(atp packages.PackageReference) (types.Object, diag.Diagnostics) {
	props, dg := convertStepTemplatePackagePropertyAttribute(atp.Properties)
	if dg.HasError() {
		return types.ObjectNull(schemas.GetStepTemplatePackageTypeAttributes()), dg
	}
	return types.ObjectValue(schemas.GetStepTemplatePackageTypeAttributes(), map[string]attr.Value{
		"id":                   types.StringValue(atp.ID),
		"acquisition_location": types.StringValue(atp.AcquisitionLocation),
		"name":                 types.StringValue(atp.Name),
		"feed_id":              types.StringValue(atp.FeedID),
		"package_id":           types.StringValue(atp.PackageID),
		"version":              types.StringValue(atp.Version),
		"properties":           props,
	})
}

func convertStepTemplatePackagePropertyAttribute(atpp map[string]string) (types.Object, diag.Diagnostics) {
	prop := make(map[string]attr.Value)
	diags := diag.Diagnostics{}

	// We need to manually convert the string map to ensure all fields are set.
	if extract, ok := atpp["Extract"]; ok {
		prop["extract"] = types.StringValue(extract)
	} else {
		diags.AddWarning("Package property missing value.", "extract value missing from package property")
		prop["extract"] = types.StringNull()
	}

	if purpose, ok := atpp["Purpose"]; ok {
		prop["purpose"] = types.StringValue(purpose)
	} else {
		diags.AddWarning("Package property missing value.", "purpose value missing from package property")
		prop["purpose"] = types.StringNull()
	}

	if purpose, ok := atpp["PackageParameterName"]; ok {
		prop["package_parameter_name"] = types.StringValue(purpose)
	} else {
		diags.AddWarning("Package property missing value.", "package_parameter_name value missing from package property")
		prop["package_parameter_name"] = types.StringNull()
	}

	if selectionMode, ok := atpp["SelectionMode"]; ok {
		prop["selection_mode"] = types.StringValue(selectionMode)
	} else {
		diags.AddWarning("Package property missing value.", "selection_mode value missing from package property")
		prop["selection_mode"] = types.StringNull()
	}

	propMap, dg := types.ObjectValue(schemas.GetStepTemplatePackagePropertiesTypeAttributes(), prop)
	if dg.HasError() {
		diags.Append(dg...)
		return types.ObjectNull(schemas.GetStepTemplatePackagePropertiesTypeAttributes()), diags
	}
	return propMap, diags
}

func convertAttributeStepTemplatePackageProperty(prop map[string]attr.Value) map[string]string {
	atpp := make(map[string]string)

	if extract, ok := prop["extract"]; ok {
		atpp["Extract"] = extract.(types.String).ValueString()
	}

	if purpose, ok := prop["purpose"]; ok {
		atpp["Purpose"] = purpose.(types.String).ValueString()
	}

	if purpose, ok := prop["package_parameter_name"]; ok {
		atpp["PackageParameterName"] = purpose.(types.String).ValueString()
	}

	if selectionMode, ok := prop["selection_mode"]; ok {
		atpp["SelectionMode"] = selectionMode.(types.String).ValueString()
	}
	return atpp
}

func validateStepTemplateParameters(ctx context.Context, data *schemas.StepTemplateTypeResourceModel) diag.Diagnostics {
	diags := diag.Diagnostics{}

	if data.Parameters.IsUnknown() {
		return diags
	}

	if data.Parameters.IsNull() {
		return diags
	}

	parameters := make([]schemas.StepTemplateParameterType, 0, len(data.Parameters.Elements()))
	appendDiags := data.Parameters.ElementsAs(ctx, &parameters, false)
	diags.Append(appendDiags...)
	if diags.HasError() {
		return diags
	}

	// Octopus rejects a repeated parameter name, and the server accepts repeated
	// IDs, which then make every parameter indistinguishable in state. Refuse
	// both at plan. Names differing only in case are distinct to Octopus.
	seenIDs, seenNames := map[string]bool{}, map[string]bool{}
	for _, parameter := range parameters {
		if id := parameter.ID.ValueString(); id != "" {
			if seenIDs[id] {
				diags.AddError("Invalid step template parameter configuration",
					fmt.Sprintf("Parameter '%s' repeats parameter ID '%s'. Parameter IDs must be unique within the step template.", parameter.Name.ValueString(), id))
			}
			seenIDs[id] = true
		}
		if name := parameter.Name.ValueString(); name != "" {
			if seenNames[name] {
				diags.AddError("Invalid step template parameter configuration",
					fmt.Sprintf("Parameter name '%s' is already used by another parameter. Parameter names must be unique within the step template.", name))
			}
			seenNames[name] = true
		}
		diags.Append(validateStepTemplateParameterDefaultValue(parameter)...)
		// Octopus refuses a parameter without a control type; catch it at plan.
		if !parameter.DisplaySettings.IsNull() && !parameter.DisplaySettings.IsUnknown() {
			if _, ok := parameter.DisplaySettings.Elements()["Octopus.ControlType"]; !ok {
				diags.AddError("Invalid step template parameter configuration",
					fmt.Sprintf("Parameter '%s' has no 'Octopus.ControlType' display setting. Octopus requires a control type for every parameter.", parameter.Name.ValueString()))
			}
		}
	}

	return diags
}

// validateStepTemplateGitDependencies refuses the values Octopus rejects on write:
// a credential type outside Anonymous/Library/GitHub, or a blank repository URI.
func validateStepTemplateGitDependencies(ctx context.Context, data *schemas.StepTemplateTypeResourceModel) diag.Diagnostics {
	diags := diag.Diagnostics{}
	if data.GitDependencies.IsNull() || data.GitDependencies.IsUnknown() {
		return diags
	}
	dependencies := make([]schemas.StepTemplateGitDependencyType, 0, len(data.GitDependencies.Elements()))
	diags.Append(data.GitDependencies.ElementsAs(ctx, &dependencies, false)...)
	if diags.HasError() {
		return diags
	}
	for _, dependency := range dependencies {
		if !dependency.GitCredentialType.IsUnknown() {
			switch dependency.GitCredentialType.ValueString() {
			case "Anonymous", "Library", "GitHub":
			default:
				diags.AddError("Invalid step template git dependency",
					fmt.Sprintf("Git dependency '%s' has git_credential_type %q; Octopus accepts only 'Anonymous', 'Library' or 'GitHub'.", dependency.Name.ValueString(), dependency.GitCredentialType.ValueString()))
			}
		}
		if !dependency.RepositoryUri.IsUnknown() && strings.TrimSpace(dependency.RepositoryUri.ValueString()) == "" {
			diags.AddError("Invalid step template git dependency",
				fmt.Sprintf("Git dependency '%s' has an empty repository_uri. Octopus requires a repository URL or a variable binding such as '#{MyVariable}'.", dependency.Name.ValueString()))
		}
	}
	return diags
}

func validateStepTemplateParameterDefaultValue(param schemas.StepTemplateParameterType) diag.Diagnostics {
	diags := diag.Diagnostics{}

	diags.Append(validateStepTemplateParameterHasOneDefault(param)...)
	if diags.HasError() {
		return diags
	}

	isSensitive, isKnown := isSensitiveStepTemplateParameter(param)
	if !isKnown {
		return diags
	}

	if isSensitive && hasPlainDefaultValue(param) && !isVariableBinding(param.DefaultValue.ValueString()) {
		diags.AddError(
			"Invalid step template parameter configuration",
			fmt.Sprintf("Parameter '%s' has display setting 'Octopus.ControlType=Sensitive' but uses 'default_value' instead of 'default_sensitive_value'. Sensitive parameters should use the 'default_sensitive_value' attribute, unless the default is a variable binding such as '#{MyVariable}', which belongs in 'default_value'.", param.Name.ValueString()),
		)

		return diags
	}

	if !isSensitive && hasSensitiveDefaultValue(param) {
		diags.AddError(
			"Invalid step template parameter configuration",
			fmt.Sprintf("Parameter '%s' has non-sensitive display setting 'Octopus.ControlType', but uses 'default_sensitive_value'. Non-sensitive parameters should use the 'default_value' attribute.", param.Name.ValueString()),
		)
	}

	return diags
}

// validateStepTemplateParameterHasOneDefault refuses a parameter that sets both defaults. Octopus holds a
// single default for each parameter, so one of the two would be dropped.
func validateStepTemplateParameterHasOneDefault(param schemas.StepTemplateParameterType) diag.Diagnostics {
	diags := diag.Diagnostics{}

	if hasPlainDefaultValue(param) && hasSensitiveDefaultValue(param) {
		diags.AddError(
			"Invalid step template parameter configuration",
			fmt.Sprintf("Parameter '%s' sets both 'default_value' and 'default_sensitive_value', but Octopus holds one default for each parameter. Use 'default_value' for a variable binding such as '#{MyVariable}', or 'default_sensitive_value' for a secret.", param.Name.ValueString()),
		)
	}

	return diags
}

// isSensitiveStepTemplateParameter reports whether the parameter uses the Sensitive control type, and whether
// the control type is known yet.
func isSensitiveStepTemplateParameter(param schemas.StepTemplateParameterType) (isSensitive bool, isKnown bool) {
	if param.DisplaySettings.IsUnknown() {
		return false, false
	}

	controlType, ok := param.DisplaySettings.Elements()["Octopus.ControlType"].(types.String)
	if !ok {
		return false, true
	}

	return controlType.ValueString() == "Sensitive", !controlType.IsUnknown()
}

func hasPlainDefaultValue(param schemas.StepTemplateParameterType) bool {
	return param.DefaultValue.ValueString() != ""
}

func hasSensitiveDefaultValue(param schemas.StepTemplateParameterType) bool {
	return !param.DefaultSensitiveValue.IsNull() && !param.DefaultSensitiveValue.IsUnknown()
}

// isVariableBinding reports whether Octopus treats a value as bound to a variable. This is the check the
// Octopus portal makes, so a value that only contains a binding ("prefix-#{MyVariable}") counts as well.
// Octopus keeps a binding as plain text, even for a Sensitive control: it names a secret, but isn't one.
func isVariableBinding(value string) bool {
	return strings.Contains(value, "#{")
}
