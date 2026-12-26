package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/channels"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	channelTemplate      = "/api/{spaceId}/channels{/id}"
	channelTypeEphemeral = channels.ChannelType("EphemeralEnvironment")
)

var (
	channelImportID = regexp.MustCompile(`^((?i:spaces)-\d+:)?(?i:channels)-\d+$`)

	_ resource.ResourceWithModifyPlan     = &channelResource{}
	_ resource.ResourceWithValidateConfig = &channelResource{}
)

// ValidateConfig refuses what Octopus refuses. A replacement deletes the old channel before Octopus sees the new values.
func (*channelResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config schemas.ChannelModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	for i, element := range config.Rule.Elements() {
		rule, ok := element.(types.Object)
		if !ok || rule.IsNull() || rule.IsUnknown() {
			continue
		}
		at := path.Root("rule").AtListIndex(i)
		attributes := rule.Attributes()
		isBlank := func(name string) bool {
			value, _ := attributes[name].(types.String)
			return !value.IsUnknown() && strings.TrimSpace(value.ValueString()) == ""
		}
		strategy, _ := attributes["versioning_strategy"].(types.String)
		needsCondition := !strategy.IsUnknown() && !strings.EqualFold(strategy.ValueString(), schemas.ChannelRuleMostRecentlyPublished)
		if needsCondition && isBlank("version_range") && isBlank("tag") {
			resp.Diagnostics.AddAttributeError(at, "The rule has no condition",
				"Set version_range, tag, or versioning_strategy = \""+schemas.ChannelRuleMostRecentlyPublished+"\".")
		}
		packages, _ := attributes["action_package"].(types.List)
		if !packages.IsUnknown() && len(packages.Elements()) == 0 {
			resp.Diagnostics.AddAttributeError(at, "The rule names no package", "Add an action_package block with the name of a step.")
		}
		for _, element := range packages.Elements() {
			if name, _ := element.(types.Object).Attributes()["deployment_action"].(types.String); !name.IsUnknown() && name.ValueString() == "" {
				resp.Diagnostics.AddAttributeError(at, "The rule names no step", "Set deployment_action to the name of a step.")
			}
		}
	}

	seen := map[string]bool{}
	for _, field := range expandChannelCustomFieldDefinitions(config.CustomFieldDefinitions) {
		if name := strings.ToLower(field.FieldName); name != "" && seen[name] {
			resp.Diagnostics.AddAttributeError(path.Root("custom_field_definitions"), "Two custom fields have the same name",
				fmt.Sprintf("Octopus ignores case when it compares the names, and %q is there twice.", field.FieldName))
		} else {
			seen[name] = true
		}
	}

	if !config.Type.IsNull() {
		checkChannelType(config, &resp.Diagnostics)
	}
}

// checkChannelType refuses attributes that do not belong to the type of the channel.
func checkChannelType(channel schemas.ChannelModel, diags *diag.Diagnostics) {
	if channel.Type.IsUnknown() {
		return
	}
	isSet := func(value types.String) bool { return !value.IsUnknown() && value.ValueString() != "" }
	refuse := func(attribute, detail string) {
		diags.AddAttributeError(path.Root(attribute), "The attribute does not fit the type of the channel", detail)
	}
	if strings.EqualFold(channel.Type.ValueString(), string(channelTypeEphemeral)) {
		if isSet(channel.LifecycleId) {
			refuse("lifecycle_id", "A channel of type EphemeralEnvironment has no lifecycle_id. It uses the one of its parent environment.")
		}
		if !channel.ParentEnvironmentID.IsUnknown() && !isSet(channel.ParentEnvironmentID) {
			refuse("parent_environment_id", "A channel of type EphemeralEnvironment needs a parent_environment_id.")
		}
		return
	}
	if isSet(channel.ParentEnvironmentID) {
		refuse("parent_environment_id", "Only a channel of type EphemeralEnvironment can have a parent_environment_id.")
	}
	if isSet(channel.EphemeralEnvironmentNameTemplate) {
		refuse("ephemeral_environment_name_template", "Only a channel of type EphemeralEnvironment can have an ephemeral_environment_name_template.")
	}
}

func (r *channelResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.Config == nil || r.Client == nil {
		return
	}

	var config, plan, state schemas.ChannelModel
	exists := !req.State.Raw.IsNull()
	if exists {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if req.Plan.Raw.IsNull() {
		if !resp.Diagnostics.HasError() {
			r.warnAboutScopedToChannel(state, &resp.Diagnostics)
		}
		return
	}
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	typed := plan
	if typed.Type.IsUnknown() && config.Type.IsNull() {
		typed.Type = types.StringNull()
	}
	checkChannelType(typed, &resp.Diagnostics)
	if err := r.claimDefaultChannel(config); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("is_default"), "Two channels cannot both be the default", err.Error())
	}
	if resp.Diagnostics.HasError() {
		return
	}

	switch {
	case !exists:
	case replacesChannel(plan, state):
		r.warnAboutScopedToChannel(state, &resp.Diagnostics)
	default:
		if !config.IsDefault.IsNull() && !config.IsDefault.IsUnknown() && !config.IsDefault.ValueBool() && state.IsDefault.ValueBool() {
			resp.Diagnostics.AddAttributeWarning(path.Root("is_default"), "The project may be left without a default channel",
				fmt.Sprintf("%s is the default channel of the project. Unless another channel becomes the default, Octopus puts releases that name no channel into the first channel by name, with its lifecycle and rules. Leave is_default out to keep the default channel.", state.ID.ValueString()))
		}
	}

	// The deployment process can still change in this apply, so these are only refused when the channel is written.
	refused, warnings := r.channelRuleProblems(plan)
	for _, problem := range append(refused, warnings...) {
		resp.Diagnostics.AddWarning("A rule of the channel does not apply", problem)
	}
}

// replacesChannel reports whether the change deletes the channel. The plan modifiers of the attributes have asked for the
// replacement already, but ModifyPlan is not told.
func replacesChannel(plan, state schemas.ChannelModel) bool {
	for _, change := range [][2]types.String{{plan.ProjectId, state.ProjectId}, {plan.SpaceId, state.SpaceId}, {plan.Type, state.Type}} {
		if change[1].ValueString() != "" && (change[0].IsUnknown() || !strings.EqualFold(change[0].ValueString(), change[1].ValueString())) {
			return true
		}
	}
	return false
}

// claimDefaultChannel refuses two resources that both make their channel the default of one project, because each apply
// would take it away from the other.
func (r *channelResource) claimDefaultChannel(config schemas.ChannelModel) error {
	if !config.IsDefault.ValueBool() || config.ProjectId.IsUnknown() || config.Name.IsUnknown() {
		return nil
	}
	name := strings.ToLower(strings.TrimSpace(config.Name.ValueString()))
	claimed, found := r.Config.defaultChannelClaims.LoadOrStore(strings.ToLower(config.ProjectId.ValueString()), name)
	if found && claimed != name {
		return fmt.Errorf("the channels %q and %q of project %s both have is_default = true. A project has only one default channel, so set it for one of them", claimed, name, config.ProjectId.ValueString())
	}
	return nil
}

// channelAction is an action of a deployment process, with what the rules of a channel can refer to.
type channelAction struct {
	ID              string `json:"Id"`
	Name            string
	Slug            string
	Channels        []string
	Packages        []struct{ ID, Name string }
	GitDependencies []struct{ Name string }
}

// channelActions answers the steps of a project, or nothing when they cannot be read. Octopus does not need permission to
// view the process for a write to the channel, so a failure is not an error. A version controlled project has a process
// for each branch, so nothing can be said about it.
func (r *channelResource) channelActions(channel schemas.ChannelModel) []channelAction {
	process := channelProjectDocument[struct {
		Steps []struct{ Actions []channelAction }
	}](r, channel, "/api/{spaceId}/projects/{id}/deploymentprocesses")
	if process == nil {
		return nil
	}
	var actions []channelAction
	for _, step := range process.Steps {
		actions = append(actions, step.Actions...)
	}
	return actions
}

func channelProjectDocument[T any](r *channelResource, channel schemas.ChannelModel, template string) *T {
	if channel.ProjectId.IsUnknown() || channel.SpaceId.IsUnknown() && r.Client.GetSpaceID() == "" {
		return nil
	}
	spaceID := channel.SpaceId.ValueString()
	if spaceID == "" {
		spaceID = r.Client.GetSpaceID()
	}
	address, err := r.Client.URITemplateCache().Expand(template, map[string]any{"spaceId": spaceID, "id": channel.ProjectId.ValueString()})
	if err != nil {
		return nil
	}
	document, err := newclient.Get[T](r.Client.HttpSession(), address)
	if err != nil {
		return nil
	}
	return document
}

// channelRuleProblems finds rules that Octopus stores and never applies. The first list are values with a correct
// alternative or without any use, the second can still become right when a step is added later.
func (r *channelResource) channelRuleProblems(channel schemas.ChannelModel) (refused, warnings []string) {
	if len(channel.Rule.Elements())+len(channel.GitResourceRules.Elements()) == 0 {
		return nil, nil
	}
	actions := r.channelActions(channel)
	if len(actions) == 0 {
		return nil, nil
	}

	for _, element := range channel.Rule.Elements() {
		rule, ok := element.(types.Object)
		if !ok {
			continue
		}
		packages, _ := rule.Attributes()["action_package"].(types.List)
		for _, element := range packages.Elements() {
			attributes := element.(types.Object).Attributes()
			step, _ := attributes["deployment_action"].(types.String)
			reference, _ := attributes["package_reference"].(types.String)
			if step.IsUnknown() || reference.IsUnknown() {
				continue
			}
			if problem := channelPackageProblem(actions, step.ValueString(), reference.ValueString()); problem != "" {
				refused = append(refused, problem)
			}
		}
	}

	for _, element := range channel.GitResourceRules.Elements() {
		rule, ok := element.(types.Object)
		if !ok {
			continue
		}
		dependencies, _ := rule.Attributes()["git_dependency_actions"].(types.List)
		for _, element := range dependencies.Elements() {
			attributes := element.(types.Object).Attributes()
			slug, _ := attributes["deployment_action_slug"].(types.String)
			name, _ := attributes["git_dependency_name"].(types.String)
			if slug.IsUnknown() || name.IsUnknown() || hasGitDependency(actions, slug.ValueString(), name.ValueString()) {
				continue
			}
			warnings = append(warnings, fmt.Sprintf("The deployment process has no step with the slug %q and the Git dependency %q, so the rule in git_resource_rules never applies and the step may use every Git reference. Both are case-sensitive.", slug.ValueString(), name.ValueString()))
		}
	}
	return refused, warnings
}

func channelPackageProblem(actions []channelAction, step, reference string) string {
	for _, action := range actions {
		// Octopus finds a step by its name or ID, and answers the name.
		if action.Name != step && action.ID != step {
			continue
		}
		if action.Name != step {
			return fmt.Sprintf("deployment_action = %q is the ID of the step %q. Use the name.", step, action.Name)
		}
		var names []string
		hint := ""
		for _, held := range action.Packages {
			if strings.EqualFold(held.Name, reference) {
				return ""
			}
			if held.ID == reference {
				return fmt.Sprintf("package_reference = %q is the ID of the package %q of the step %q. Use the name.", reference, held.Name, step)
			}
			if held.Name == "" {
				names, hint = append(names, "the primary package"), " Leave package_reference out for the primary package."
			} else {
				names = append(names, fmt.Sprintf("%q", held.Name))
			}
		}
		switch {
		case len(names) == 0:
			return "" // For example a step that deploys a release
		case reference == "":
			return fmt.Sprintf("The step %q has no primary package, so a rule without package_reference never applies and every version is allowed. Set package_reference to one of %s.", step, strings.Join(names, ", "))
		default:
			return fmt.Sprintf("The step %q has no package %q, so the rule never applies and every version is allowed. It has %s.%s", step, reference, strings.Join(names, ", "), hint)
		}
	}
	return "" // Octopus refuses a step that does not exist
}

func hasGitDependency(actions []channelAction, slug, name string) bool {
	for _, action := range actions {
		if action.Slug != slug {
			continue
		}
		for _, dependency := range action.GitDependencies {
			if dependency.Name == name {
				return true
			}
		}
	}
	return false
}

func (r *channelResource) checkChannelRules(plan schemas.ChannelModel, diags *diag.Diagnostics) {
	refused, warnings := r.channelRuleProblems(plan)
	for _, problem := range refused {
		diags.AddError("A rule of the channel would not apply", problem)
	}
	for _, problem := range warnings {
		diags.AddWarning("A rule of the channel does not apply", problem)
	}
}

// warnAboutScopedToChannel names the steps and variables that Octopus deletes together with the channel.
func (r *channelResource) warnAboutScopedToChannel(state schemas.ChannelModel, diags *diag.Diagnostics) {
	isOnly := func(ids []string) bool { return len(ids) == 1 && strings.EqualFold(ids[0], state.ID.ValueString()) }
	var lost []string
	for _, action := range r.channelActions(state) {
		if isOnly(action.Channels) {
			lost = append(lost, fmt.Sprintf("the step %q", action.Name))
		}
	}
	if variables := channelProjectDocument[struct {
		Variables []struct {
			Name  string
			Scope struct{ Channel []string }
		}
	}](r, state, "/api/{spaceId}/projects/{id}/variables"); variables != nil {
		for _, variable := range variables.Variables {
			if isOnly(variable.Scope.Channel) {
				lost = append(lost, fmt.Sprintf("the variable %q", variable.Name))
			}
		}
	}
	if len(lost) > 0 {
		diags.AddWarning("Deleting the channel also deletes steps or variables",
			fmt.Sprintf("Octopus deletes what is only for the channel %s: %s. To keep them, change their channels in an apply of its own first.", state.ID.ValueString(), strings.Join(lost, ", ")))
	}
}

// channelUpdate describes the update of a channel. Octopus keeps a list that a request leaves out, and clears the other
// values. What the configuration leaves out keeps the value of Octopus, unless the plan removes it.
func channelUpdate(channel, current *channels.Channel, config, plan, state schemas.ChannelModel) *newclient.UpdateRequest[channels.Channel] {
	channel.ID, channel.SpaceID = current.ID, current.SpaceID
	if config.IsDefault.IsNull() {
		channel.IsDefault = current.IsDefault
	}
	if config.LifecycleId.IsNull() && state.LifecycleId.ValueString() == "" {
		channel.LifecycleID = current.LifecycleID
	}
	if config.Description.IsNull() && state.Description.ValueString() == "" {
		channel.Description = current.Description
	}
	if keepsList(config.CustomFieldDefinitions, state.CustomFieldDefinitions) {
		channel.CustomFieldDefinitions, plan.CustomFieldDefinitions = nil, types.ListUnknown(types.StringType)
	}
	if keepsList(config.GitReferenceRules, state.GitReferenceRules) {
		channel.GitReferenceRules, plan.GitReferenceRules = nil, types.ListUnknown(types.StringType)
	}
	if keepsList(config.GitResourceRules, state.GitResourceRules) {
		channel.GitResourceRules, plan.GitResourceRules = nil, types.ListUnknown(types.StringType)
	}
	if keepsList(config.Rule, state.Rule) {
		channel.Rules, plan.Rule = nil, types.ListUnknown(types.StringType)
	}
	if config.TenantTags.IsNull() && len(state.TenantTags.Elements()) == 0 {
		channel.TenantTags, plan.TenantTags = nil, types.SetUnknown(types.StringType)
	}

	request := buildChannelUpdateRequest(channel, plan)
	if channel.EphemeralEnvironmentNameTemplate == "" && state.EphemeralEnvironmentNameTemplate.ValueString() != "" {
		request.Clear("AutomaticEphemeralEnvironmentDeployments")
	}
	return request
}

// keepsList reports whether the configuration has no list and the plan does not show one that is removed. A block that is
// left out is an empty list.
func keepsList(config, state types.List) bool {
	return !config.IsUnknown() && (config.IsNull() || isChannelRuleList(config) && len(config.Elements()) == 0) && len(state.Elements()) == 0
}

func isChannelRuleList(list types.List) bool {
	return list.ElementType(context.Background()).Equal(types.ObjectType{AttrTypes: getChannelRuleAttrTypes()})
}

// answerPlannedChannel answers what was planned for the values that were kept. The next refresh reads the real ones.
func answerPlannedChannel(config, plan, state schemas.ChannelModel, answer *schemas.ChannelModel) {
	if config.IsDefault.IsNull() && !plan.IsDefault.IsUnknown() {
		answer.IsDefault = plan.IsDefault
	}
	if config.LifecycleId.IsNull() {
		answer.LifecycleId = plan.LifecycleId
	}
	if config.Description.IsNull() {
		answer.Description = plan.Description
	}
	if keepsList(config.CustomFieldDefinitions, state.CustomFieldDefinitions) {
		answer.CustomFieldDefinitions = plan.CustomFieldDefinitions
	}
	if keepsList(config.GitReferenceRules, state.GitReferenceRules) {
		answer.GitReferenceRules = plan.GitReferenceRules
	}
	if keepsList(config.GitResourceRules, state.GitResourceRules) {
		answer.GitResourceRules = plan.GitResourceRules
	}
	if keepsList(config.Rule, state.Rule) {
		answer.Rule = plan.Rule
	}
	if config.TenantTags.IsNull() {
		answer.TenantTags = plan.TenantTags
	}
	if config.EphemeralEnvironmentNameTemplate.IsNull() {
		answer.EphemeralEnvironmentNameTemplate = plan.EphemeralEnvironmentNameTemplate
	}
}

// How long a destroy of the default channel waits for the rest of the apply to delete the other channels, or to make
// another one the default.
const (
	defaultChannelAttempts = 11
	defaultChannelDelay    = 500 * time.Millisecond
)

// deleteChannel deletes the channel. Octopus refuses to delete the default channel, which also stops the destroy of a whole
// project. When one other channel is left, that one becomes the default first: Octopus would use it for releases that name
// no channel anyway.
func (r *channelResource) deleteChannel(ctx context.Context, state schemas.ChannelModel, diags *diag.Diagnostics) {
	for attempt := 1; ; attempt++ {
		done, reason, err := r.tryDeleteChannel(state, diags)
		if err != nil {
			diags.AddError("Error deleting channel", err.Error())
			return
		}
		if done {
			return
		}
		if attempt == defaultChannelAttempts || ctx.Err() != nil {
			diags.AddError("Octopus does not delete this channel", reason)
			return
		}
		time.Sleep(defaultChannelDelay)
	}
}

func (r *channelResource) tryDeleteChannel(state schemas.ChannelModel, diags *diag.Diagnostics) (done bool, reason string, err error) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	spaceID, id := state.SpaceId.ValueString(), state.ID.ValueString()
	channel, err := channels.GetByID(r.Client, spaceID, id)
	if errors.IsNotFound(err) {
		return true, "", nil
	}
	if err != nil {
		return false, "", err
	}

	if channel.IsDefault {
		others, err := r.otherChannels(channel)
		if err != nil {
			return false, "", err
		}
		switch len(others) {
		case 0:
			return false, fmt.Sprintf("%s is the only channel of project %s, and a project needs one. Octopus deletes it together with the project. Run terraform state rm for this resource, and then destroy the rest.", id, channel.ProjectID), nil
		case 1:
			next := others[0]
			next["IsDefault"] = true
			nextID, _ := next["Id"].(string)
			if _, err := newclient.Update[channels.Channel](r.Client, channelTemplate, spaceID, nextID, next); err != nil {
				return false, "", fmt.Errorf("the channel %v could not be made the default of the project instead of %s: %w", next["Name"], id, err)
			}
			diags.AddWarning("Another channel is now the default",
				fmt.Sprintf("%s was the default channel of project %s. %v, the only other one, is the default now.", id, channel.ProjectID, next["Name"]))
		default:
			return false, fmt.Sprintf("%s is the default channel of project %s, which has %d other channels. Make one of them the default first, in an apply of its own.", id, channel.ProjectID, len(others)), nil
		}
	}

	if err := channels.DeleteByID(r.Client, spaceID, id); err != nil && !errors.IsNotFound(err) {
		return false, "", err
	}
	return true, "", nil
}

// otherChannels answers the other channels of the project, with every field that Octopus holds.
func (r *channelResource) otherChannels(channel *channels.Channel) ([]map[string]any, error) {
	address, err := r.Client.URITemplateCache().Expand("/api/{spaceId}/projects/{id}/channels{?take}", map[string]any{"spaceId": channel.SpaceID, "id": channel.ProjectID, "take": 1000})
	if err != nil {
		return nil, err
	}
	answer, err := newclient.Get[struct{ Items []map[string]any }](r.Client.HttpSession(), address)
	if err != nil {
		return nil, err
	}
	var others []map[string]any
	for _, item := range answer.Items {
		if item["Id"] != channel.ID {
			others = append(others, item)
		}
	}
	return others, nil
}

// keepChannelText keeps an ID in another case, and "" where Octopus holds nothing.
func keepChannelText(current types.String, answered string) types.String {
	if !current.IsNull() && !current.IsUnknown() && strings.EqualFold(current.ValueString(), answered) {
		return current
	}
	return util.StringOrNull(answered)
}

// sameStringSet compares two sets of names in which Octopus ignores case.
func sameStringSet(one, other types.Set) bool {
	if one.IsNull() || one.IsUnknown() || other.IsNull() {
		return false
	}
	names := func(set types.Set) map[string]bool {
		result := map[string]bool{}
		for _, name := range util.ExpandStringSet(set) {
			result[strings.ToLower(name)] = true
		}
		return result
	}
	left, right := names(one), names(other)
	for name := range left {
		if !right[name] {
			return false
		}
	}
	return len(left) == len(right)
}

// keepChannelRuleSpelling keeps the texts of the current rule that Octopus answers in another form: without the white
// space around them, null for "", or in another case.
func keepChannelRuleSpelling(current attr.Value, answered types.Object) types.Object {
	rule, ok := current.(types.Object)
	if !ok || rule.IsNull() || rule.IsUnknown() {
		return answered
	}
	isTrimmed := func(one, other string) bool { return strings.TrimSpace(one) == other }
	before, after := rule.Attributes(), answered.Attributes()
	for _, name := range []string{"tag", "version_range", "version_tag_regex"} {
		after[name] = keepIfSame(before[name], after[name], isTrimmed)
	}
	after["versioning_strategy"] = keepIfSame(before["versioning_strategy"], after["versioning_strategy"], strings.EqualFold)

	beforePackages, _ := before["action_package"].(types.List)
	afterPackages, _ := after["action_package"].(types.List)
	if elements := afterPackages.Elements(); len(elements) == len(beforePackages.Elements()) && len(elements) > 0 {
		for i, element := range beforePackages.Elements() {
			held := elements[i].(types.Object).Attributes()
			held["package_reference"] = keepIfSame(element.(types.Object).Attributes()["package_reference"], held["package_reference"], strings.EqualFold)
			elements[i] = util.ObjectValue(getChannelRuleDeploymentActionPackageAttrTypes(), held)
		}
		after["action_package"] = types.ListValueMust(types.ObjectType{AttrTypes: getChannelRuleDeploymentActionPackageAttrTypes()}, elements)
	}
	return util.ObjectValue(getChannelRuleAttrTypes(), after)
}

func keepIfSame(current, answered attr.Value, same func(string, string) bool) attr.Value {
	before, isString := current.(types.String)
	after, _ := answered.(types.String)
	if isString && !before.IsNull() && !before.IsUnknown() && same(before.ValueString(), after.ValueString()) {
		return before
	}
	return answered
}
