package octopusdeploy_framework

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	projectTemplateValuesTemplate    = "/api/{spaceId}/projects/{id}/template/parameters"
	projectTemplateGitValuesTemplate = "/api/{spaceId}/projects/{id}/{gitRef}/template/parameters"
)

const (
	parameterValueString    = "String"
	parameterValueProject   = "Project"
	parameterValuePackage   = "Package"
	parameterValueSensitive = "Sensitive"
)

// projectTemplateDetails links a project to a Platform Hub project template. The client library does not model it.
type projectTemplateDetails struct {
	Slug                         string `json:"Slug"`
	VersionMask                  string `json:"VersionMask"`
	ManagedChannelsAndLifecycles bool   `json:"ManagedChannelsAndLifecycles,omitempty"`
}

type projectTemplateParameters struct {
	Parameters      []projectTemplateParameter
	ParameterValues []projectTemplateParameterValue
}

type projectTemplateParameter struct {
	Name            string
	DisplaySettings map[string]string
}

// projectTemplateParameterValue is one value of a templated project. Value is text for the types String and Project,
// and an object for Sensitive. A package has the other three fields instead.
type projectTemplateParameterValue struct {
	Name      string  `json:"Name"`
	Type      string  `json:"Type"`
	Value     any     `json:"Value,omitempty"`
	PackageID string  `json:"PackageId,omitempty"`
	Feed      string  `json:"Feed,omitempty"`
	Version   *string `json:"Version,omitempty"`
}

type projectTemplateModel struct {
	Slug                     types.String `tfsdk:"slug"`
	VersionMask              types.String `tfsdk:"version_mask"`
	ParameterValues          types.Map    `tfsdk:"parameter_values"`
	SensitiveParameterValues types.Map    `tfsdk:"sensitive_parameter_values"`
	PackageParameterValues   types.Map    `tfsdk:"package_parameter_values"`
}

func getProjectTemplatePackageAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"package_id": types.StringType,
		"feed_id":    types.StringType,
		"version":    types.StringType,
	}
}

func getProjectTemplateAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"slug":                       types.StringType,
		"version_mask":               types.StringType,
		"parameter_values":           types.MapType{ElemType: types.StringType},
		"sensitive_parameter_values": types.MapType{ElemType: types.StringType},
		"package_parameter_values":   types.MapType{ElemType: types.ObjectType{AttrTypes: getProjectTemplatePackageAttrTypes()}},
	}
}

func getProjectTemplateDataSourceAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"slug":         types.StringType,
		"version_mask": types.StringType,
	}
}

// readProjectTemplateModel answers nil when the object is null or unknown.
func readProjectTemplateModel(object types.Object) *projectTemplateModel {
	if object.IsNull() || object.IsUnknown() {
		return nil
	}

	attributes := object.Attributes()
	model := &projectTemplateModel{}
	model.Slug, _ = attributes["slug"].(types.String)
	model.VersionMask, _ = attributes["version_mask"].(types.String)
	model.ParameterValues, _ = attributes["parameter_values"].(types.Map)
	model.SensitiveParameterValues, _ = attributes["sensitive_parameter_values"].(types.Map)
	model.PackageParameterValues, _ = attributes["package_parameter_values"].(types.Map)
	return model
}

func (m *projectTemplateModel) valueMaps() []types.Map {
	return []types.Map{m.ParameterValues, m.SensitiveParameterValues, m.PackageParameterValues}
}

func (m *projectTemplateModel) tracksValues() bool {
	return slices.ContainsFunc(m.valueMaps(), func(values types.Map) bool { return len(values.Elements()) > 0 })
}

// parameterNames is empty for a nil model.
func (m *projectTemplateModel) parameterNames() map[string]bool {
	names := map[string]bool{}
	if m != nil {
		for _, values := range m.valueMaps() {
			for name := range values.Elements() {
				names[name] = true
			}
		}
	}
	return names
}

func expandProjectTemplateDetails(object types.Object) *projectTemplateDetails {
	model := readProjectTemplateModel(object)
	if model == nil {
		return nil
	}
	return &projectTemplateDetails{Slug: model.Slug.ValueString(), VersionMask: model.VersionMask.ValueString()}
}

func flattenProjectTemplateForDataSource(details *projectTemplateDetails) types.Object {
	if details == nil {
		return types.ObjectNull(getProjectTemplateDataSourceAttrTypes())
	}
	return util.ObjectValue(getProjectTemplateDataSourceAttrTypes(), map[string]attr.Value{
		"slug":         types.StringValue(details.Slug),
		"version_mask": types.StringValue(details.VersionMask),
	})
}

// validateProjectTemplate checks what the schema cannot express. It runs again before a request is sent, because a
// value can be unknown while planning.
func validateProjectTemplate(config projectResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if config.LifecycleID.IsNull() && config.ProjectTemplate.IsNull() {
		diags.AddAttributeError(
			path.Root("lifecycle_id"),
			"Missing lifecycle_id",
			"A project needs a lifecycle_id, unless project_template names a template that manages the lifecycles of its projects.",
		)
	}

	model := readProjectTemplateModel(config.ProjectTemplate)
	if model == nil {
		return diags
	}

	seen := map[string]bool{}
	for _, values := range model.valueMaps() {
		for _, name := range slices.Sorted(maps.Keys(values.Elements())) {
			if seen[name] {
				diags.AddAttributeError(
					path.Root("project_template"),
					"Parameter with more than one value",
					fmt.Sprintf("Parameter %q is named by more than one of parameter_values, sensitive_parameter_values and package_parameter_values.", name),
				)
			}
			seen[name] = true
		}
	}

	versionControlled := slices.ContainsFunc([]types.List{
		config.GitAnonymousPersistenceSettings,
		config.GitGitHubAppPersistenceSettings,
		config.GitLibraryPersistenceSettings,
		config.GitUsernamePasswordPersistenceSettings,
	}, func(settings types.List) bool { return len(settings.Elements()) > 0 })
	if versionControlled && len(model.SensitiveParameterValues.Elements()) > 0 {
		diags.AddAttributeError(
			path.Root("project_template").AtName("sensitive_parameter_values"),
			"Secret in a version controlled project",
			"Octopus keeps the parameter values of a version controlled project in its repository, and refuses a secret there. Bind the parameter to a variable with parameter_values instead, such as \"#{MyVariable}\".",
		)
	}
	return diags
}

// planProjectTemplate plans a new project when the template changes, because Octopus cannot move a project to another
// template. An unknown slug does not replace the project: it is most often the same one, and Octopus refuses it otherwise.
func (r *projectResource) planProjectTemplate(ctx context.Context, config projectResourceModel, plan *projectResourceModel, state projectResourceModel, resp *resource.ModifyPlanResponse) {
	planned := readProjectTemplateModel(plan.ProjectTemplate)
	if planned == nil {
		return
	}

	current := readProjectTemplateModel(state.ProjectTemplate)
	if current == nil {
		// The state also names no template for a project that was linked to one outside Terraform.
		document, err := getProject(r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
		if err != nil {
			if !errors.IsNotFound(err) {
				resp.Diagnostics.AddAttributeError(path.Root("project_template"), "Error reading the project template of the project", err.Error())
			}
			return
		}
		if !planned.Slug.IsUnknown() && (document.ProjectTemplateDetails == nil || !strings.EqualFold(document.ProjectTemplateDetails.Slug, planned.Slug.ValueString())) {
			resp.RequiresReplace = append(resp.RequiresReplace, path.Root("project_template"))
		}
	} else if !planned.Slug.IsUnknown() && !strings.EqualFold(planned.Slug.ValueString(), current.Slug.ValueString()) {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("project_template").AtName("slug"))
	}

	// The version of the template decides this one.
	if config.TenantedDeploymentParticipation.IsNull() && (current == nil || !planned.VersionMask.Equal(current.VersionMask)) {
		plan.TenantedDeploymentParticipation = types.StringUnknown()
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("tenanted_deployment_participation"), plan.TenantedDeploymentParticipation)...)
	}
}

// projectTemplateValuesPath is the address of the values. A version controlled project keeps them in its repository.
func projectTemplateValuesPath(client newclient.Client, project *projects.Project) (string, error) {
	values := map[string]any{"spaceId": project.SpaceID, "id": project.ID}
	if !isGitProject(project) {
		return client.URITemplateCache().Expand(projectTemplateValuesTemplate, values)
	}

	branch, err := gitDefaultBranch(project.PersistenceSettings)
	if err != nil {
		return "", err
	}
	values["gitRef"] = branch
	return client.URITemplateCache().Expand(projectTemplateGitValuesTemplate, values)
}

func readProjectTemplateParameters(client newclient.Client, project *projects.Project) (*projectTemplateParameters, error) {
	address, err := projectTemplateValuesPath(client, project)
	if err != nil {
		return nil, err
	}
	return newclient.Get[projectTemplateParameters](client.HttpSession(), address)
}

// writeProjectTemplateValues brings the parameter values of a project in line with the plan. The request replaces every
// value, so the ones the configuration never named are sent back. Those it named before, and no longer does, are left out,
// which returns them to the default of the template.
func writeProjectTemplateValues(client newclient.Client, project *projects.Project, planned, prior types.Object) error {
	plan, state := readProjectTemplateModel(planned), readProjectTemplateModel(prior)
	if plan == nil || (!plan.tracksValues() && (state == nil || !state.tracksValues())) {
		return nil
	}

	held, err := readProjectTemplateParameters(client, project)
	if err != nil {
		return fmt.Errorf("error reading the parameters of the project template: %w", err)
	}

	values, err := mergeProjectTemplateValues(*held, plan, state)
	if err != nil {
		return err
	}
	if !projectTemplateValuesChanged(held.ParameterValues, values, plan, state, isGitProject(project)) {
		return nil
	}

	address, err := projectTemplateValuesPath(client, project)
	if err != nil {
		return err
	}
	if _, err := newclient.Put[[]projectTemplateParameterValue](client.HttpSession(), address, map[string]any{"ParameterValues": values}); err != nil {
		return fmt.Errorf("error writing the parameter values of the project template: %w", err)
	}
	return nil
}

// writeProjectTemplateValuesBeforeConversion writes the values of a project that is about to be converted to version
// control. Octopus refuses to convert a project that holds a secret, so a value the plan binds to a variable has to be
// written first. A project without values is left alone, because an empty one can still adopt an existing repository. So
// is one that changes version, because Octopus does not know the parameters of the new one yet.
func (r *projectResource) writeProjectTemplateValuesBeforeConversion(existing *projectDocument, plan, state projectResourceModel) error {
	held, planned := existing.ProjectTemplateDetails, expandProjectTemplateDetails(plan.ProjectTemplate)
	if held == nil || planned == nil || held.VersionMask != planned.VersionMask {
		return nil
	}
	parameters, err := readProjectTemplateParameters(r.Client, &existing.Project)
	if err != nil {
		return fmt.Errorf("error reading the parameters of the project template: %w", err)
	}
	if len(parameters.ParameterValues) == 0 {
		return nil
	}
	return writeProjectTemplateValues(r.Client, &existing.Project, plan.ProjectTemplate, state.ProjectTemplate)
}

func mergeProjectTemplateValues(held projectTemplateParameters, plan, state *projectTemplateModel) ([]projectTemplateParameterValue, error) {
	controlTypes := map[string]string{}
	for _, parameter := range held.Parameters {
		controlTypes[parameter.Name] = parameter.DisplaySettings["Octopus.ControlType"]
	}

	configured, removed := plan.parameterNames(), state.parameterNames()
	values := []projectTemplateParameterValue{}
	for _, value := range held.ParameterValues {
		// Octopus refuses a value that is left over from another version of the template.
		controlType, defined := controlTypes[value.Name]
		if configured[value.Name] || removed[value.Name] || !defined || !acceptsParameterValue(controlType, value.Type) {
			continue
		}
		values = append(values, value)
	}

	for _, name := range slices.Sorted(maps.Keys(plan.ParameterValues.Elements())) {
		text, _ := plan.ParameterValues.Elements()[name].(types.String)
		value := projectTemplateParameterValue{Name: name, Type: parameterValueString, Value: text.ValueString()}
		switch controlTypes[name] {
		case parameterValueProject:
			value.Type = parameterValueProject
		case parameterValueSensitive:
			if !strings.Contains(text.ValueString(), "#{") {
				return nil, fmt.Errorf("parameter %q is sensitive, and Octopus would store this value as plain text. Move it to sensitive_parameter_values, or bind it to a variable such as #{MyVariable}", name)
			}
		}
		values = append(values, value)
	}
	for _, name := range slices.Sorted(maps.Keys(plan.SensitiveParameterValues.Elements())) {
		secret, _ := plan.SensitiveParameterValues.Elements()[name].(types.String)
		values = append(values, projectTemplateParameterValue{
			Name:  name,
			Type:  parameterValueSensitive,
			Value: map[string]any{"HasValue": true, "NewValue": secret.ValueString()},
		})
	}
	for _, name := range slices.Sorted(maps.Keys(plan.PackageParameterValues.Elements())) {
		object, _ := plan.PackageParameterValues.Elements()[name].(types.Object)
		packageID, _ := object.Attributes()["package_id"].(types.String)
		feedID, _ := object.Attributes()["feed_id"].(types.String)
		version, _ := object.Attributes()["version"].(types.String)
		values = append(values, projectTemplateParameterValue{
			Name:      name,
			Type:      parameterValuePackage,
			PackageID: packageID.ValueString(),
			Feed:      feedID.ValueString(),
			Version:   version.ValueStringPointer(),
		})
	}
	return values, nil
}

func acceptsParameterValue(controlType, valueType string) bool {
	switch controlType {
	case parameterValueProject, parameterValuePackage:
		return valueType == controlType
	case parameterValueSensitive:
		return valueType == parameterValueSensitive || valueType == parameterValueString
	default:
		return valueType == parameterValueString
	}
}

// projectTemplateValuesChanged keeps an update that changes no value from writing them, which would be a commit for a
// version controlled project. Octopus never answers a secret, so that is compared with the state.
func projectTemplateValuesChanged(held, values []projectTemplateParameterValue, plan, state *projectTemplateModel, isGit bool) bool {
	if len(held) != len(values) {
		return true
	}
	if len(plan.SensitiveParameterValues.Elements()) > 0 && (state == nil || !plan.SensitiveParameterValues.Equal(state.SensitiveParameterValues)) {
		return true
	}

	current := indexParameterValues(held)
	for _, value := range values {
		existing, found := current[value.Name]
		if !found || existing.Type != value.Type {
			return true
		}
		switch value.Type {
		case parameterValueSensitive:
		case parameterValuePackage:
			if !flattenProjectTemplatePackage(existing).Equal(flattenProjectTemplatePackage(value)) {
				return true
			}
		default:
			if !sameParameterText(existing.text(), value.text(), isGit) {
				return true
			}
		}
	}
	return false
}

func indexParameterValues(values []projectTemplateParameterValue) map[string]projectTemplateParameterValue {
	index := make(map[string]projectTemplateParameterValue, len(values))
	for _, value := range values {
		index[value.Name] = value
	}
	return index
}

func (v projectTemplateParameterValue) text() string {
	text, _ := v.Value.(string)
	return text
}

// sameParameterText ignores the line endings of a version controlled project, which the repository rewrites.
func sameParameterText(a, b string, isGit bool) bool {
	if isGit {
		a, b = strings.ReplaceAll(a, "\r\n", "\n"), strings.ReplaceAll(b, "\r\n", "\n")
	}
	return a == b
}

func flattenProjectTemplatePackage(value projectTemplateParameterValue) types.Object {
	return util.ObjectValue(getProjectTemplatePackageAttrTypes(), map[string]attr.Value{
		"package_id": types.StringValue(value.PackageID),
		"feed_id":    types.StringValue(value.Feed),
		"version":    types.StringPointerValue(value.Version),
	})
}

// readProjectTemplate answers the project_template of a refresh. Only the parameters in the state are followed, so that a
// value set in Octopus, or a default of the template, is not a change. An import reads every value.
func readProjectTemplate(client newclient.Client, document *projectDocument, state projectResourceModel) (types.Object, error) {
	details, isImport := document.ProjectTemplateDetails, state.Name.IsNull()
	prior := readProjectTemplateModel(state.ProjectTemplate)
	if details == nil || (prior == nil && !isImport) {
		return types.ObjectNull(getProjectTemplateAttrTypes()), nil
	}

	var parameters projectTemplateParameters
	if isImport || prior.tracksValues() {
		answer, err := readProjectTemplateParameters(client, &document.Project)
		if err != nil {
			return state.ProjectTemplate, err
		}
		parameters = *answer
	}

	if prior == nil {
		return flattenImportedProjectTemplate(*details, parameters.ParameterValues), nil
	}
	return flattenProjectTemplate(*details, parameters.ParameterValues, *prior, isGitProject(&document.Project)), nil
}

func flattenImportedProjectTemplate(details projectTemplateDetails, held []projectTemplateParameterValue) types.Object {
	texts, packages := map[string]attr.Value{}, map[string]attr.Value{}
	for _, value := range held {
		switch value.Type {
		case parameterValueString, parameterValueProject:
			texts[value.Name] = types.StringValue(value.text())
		case parameterValuePackage:
			packages[value.Name] = flattenProjectTemplatePackage(value)
		}
	}

	attributes := map[string]attr.Value{
		"slug":         types.StringValue(details.Slug),
		"version_mask": types.StringValue(details.VersionMask),
	}
	if len(texts) > 0 {
		attributes["parameter_values"] = types.MapValueMust(types.StringType, texts)
	} else {
		attributes["parameter_values"] = types.MapNull(types.StringType)
	}
	attributes["sensitive_parameter_values"] = types.MapNull(types.StringType)
	packageType := types.ObjectType{AttrTypes: getProjectTemplatePackageAttrTypes()}
	if len(packages) > 0 {
		attributes["package_parameter_values"] = types.MapValueMust(packageType, packages)
	} else {
		attributes["package_parameter_values"] = types.MapNull(packageType)
	}
	return util.ObjectValue(getProjectTemplateAttrTypes(), attributes)
}

func flattenProjectTemplate(details projectTemplateDetails, held []projectTemplateParameterValue, prior projectTemplateModel, isGit bool) types.Object {
	slug := types.StringValue(details.Slug)
	if strings.EqualFold(prior.Slug.ValueString(), details.Slug) {
		slug = prior.Slug
	}

	values := indexParameterValues(held)
	return util.ObjectValue(getProjectTemplateAttrTypes(), map[string]attr.Value{
		"slug":         slug,
		"version_mask": types.StringValue(details.VersionMask),
		"parameter_values": refreshParameterMap(prior.ParameterValues, types.StringType, func(name string, prior attr.Value) attr.Value {
			value := values[name]
			if value.Type != parameterValueString && value.Type != parameterValueProject {
				return nil
			}
			if known, ok := prior.(types.String); ok && sameParameterText(known.ValueString(), value.text(), isGit) {
				return known
			}
			return types.StringValue(value.text())
		}),
		// Octopus only says that it holds a secret. One it holds as plain text, or not at all, has to be written again.
		"sensitive_parameter_values": refreshParameterMap(prior.SensitiveParameterValues, types.StringType, func(name string, prior attr.Value) attr.Value {
			if values[name].Type != parameterValueSensitive {
				return nil
			}
			return prior
		}),
		"package_parameter_values": refreshParameterMap(prior.PackageParameterValues, types.ObjectType{AttrTypes: getProjectTemplatePackageAttrTypes()}, func(name string, _ attr.Value) attr.Value {
			if values[name].Type != parameterValuePackage {
				return nil
			}
			return flattenProjectTemplatePackage(values[name])
		}),
	})
}

// refreshParameterMap reads each parameter in the prior map again, and leaves out those for which read answers nil. A null
// map stays null and an empty one stays empty.
func refreshParameterMap(prior types.Map, elementType attr.Type, read func(name string, prior attr.Value) attr.Value) types.Map {
	if prior.IsNull() || prior.IsUnknown() {
		return types.MapNull(elementType)
	}
	elements := map[string]attr.Value{}
	for name, value := range prior.Elements() {
		if current := read(name, value); current != nil {
			elements[name] = current
		}
	}
	return types.MapValueMust(elementType, elements)
}

// checkProjectTemplateApplied reports what a template decides against the configuration. Terraform would otherwise report
// it as a defect of the provider.
func checkProjectTemplateApplied(document *projectDocument, plan projectResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	details := document.ProjectTemplateDetails
	if details == nil {
		if !plan.ProjectTemplate.IsNull() {
			diags.AddAttributeError(
				path.Root("project_template"),
				"The project is not linked to the project template",
				"Octopus ignored the project template. The Octopus Server may be too old to support Platform Hub project templates.",
			)
		}
		return diags
	}

	mode := plan.TenantedDeploymentParticipation
	if held := string(document.TenantedDeploymentMode); !mode.IsNull() && !mode.IsUnknown() && mode.ValueString() != held {
		diags.AddAttributeError(
			path.Root("tenanted_deployment_participation"),
			"The project template decides the tenanted deployment mode",
			fmt.Sprintf("Project template %q sets the mode of its projects to %q, and Octopus ignores the configured %q. Remove tenanted_deployment_participation, or set it to %q.", details.Slug, held, mode.ValueString(), held),
		)
	}
	return diags
}

// keepConfiguredLifecycle keeps the lifecycle of the configuration when the template manages the lifecycles. Octopus then
// ignores it, and answers the slug of a lifecycle in the template.
func keepConfiguredLifecycle(target *projectResourceModel, details *projectTemplateDetails, reference types.String) {
	if details != nil && details.ManagedChannelsAndLifecycles && strings.HasPrefix(strings.ToLower(reference.ValueString()), "lifecycles-") {
		target.LifecycleID = reference
	}
}
