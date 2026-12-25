package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/spaces"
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

type approvalRuleResource struct {
	*Config
}

var _ resource.Resource = &approvalRuleResource{}
var _ resource.ResourceWithImportState = &approvalRuleResource{}
var _ resource.ResourceWithModifyPlan = &approvalRuleResource{}
var _ resource.ResourceWithValidateConfig = &approvalRuleResource{}

func NewApprovalRuleResource() resource.Resource {
	return &approvalRuleResource{}
}

func (r *approvalRuleResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ApprovalRuleResourceName)
}

func (r *approvalRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.ApprovalRuleSchema{}.GetResourceSchema()
}

func (r *approvalRuleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *approvalRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFromTriggerSpace(ctx, req, resp, "id", "ApprovalRuleId", "ApprovalRules-1")
}

// ValidateConfig refuses while planning what Octopus refuses while applying,
// when the other resources of the configuration have already changed.
func (r *approvalRuleResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config schemas.ApprovalRuleResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isKnownEmptySet(config.ApprovingUserIDs) && isKnownEmptySet(config.ApprovingTeamIDs) {
		resp.Diagnostics.AddError("invalid approval rule approvers", "At least one approver must be specified in approving_user_ids or approving_team_ids")
	}

	if config.TagScopes.IsUnknown() || config.IdScopes.IsUnknown() || config.ScopingStrategy.IsUnknown() {
		return
	}

	tagScopeCount, idScopeCount := len(config.TagScopes.Elements()), len(config.IdScopes.Elements())
	strategy := resolveApprovalRuleScopingStrategy(config.ScopingStrategy, tagScopeCount, idScopeCount)
	if err := validateApprovalRuleScopes(strategy, tagScopeCount, idScopeCount); err != nil {
		resp.Diagnostics.AddError("invalid approval rule scopes", err.Error())
		return
	}

	if tagScopeCount == 0 && idScopeCount == 0 && !config.IsDisabled.IsUnknown() && !config.IsDisabled.ValueBool() {
		resp.Diagnostics.AddError("invalid approval rule scopes", "An enabled approval rule must have at least one scope. Add one to id_scopes or tag_scopes, or set is_disabled to true")
	}
}

func isKnownEmptySet(set types.Set) bool {
	return !set.IsUnknown() && len(set.Elements()) == 0
}

// ModifyPlan plans the scoping strategy the configuration leaves out, which
// follows from the scopes. A rule without scopes keeps the one it has.
func (r *approvalRuleResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var configured, current types.String
	var tagScopes, idScopes types.Set
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("scoping_strategy"), &configured)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("tag_scopes"), &tagScopes)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("id_scopes"), &idScopes)...)
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("scoping_strategy"), &current)...)
	}
	if resp.Diagnostics.HasError() || !configured.IsNull() || tagScopes.IsUnknown() || idScopes.IsUnknown() {
		return
	}

	if len(tagScopes.Elements()) > 0 || len(idScopes.Elements()) > 0 || current.ValueString() == "" {
		current = types.StringNull()
	}
	strategy := resolveApprovalRuleScopingStrategy(current, len(tagScopes.Elements()), len(idScopes.Elements()))
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("scoping_strategy"), strategy)...)
}

func (r *approvalRuleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.ApprovalRuleResourceDescription)

	var plan schemas.ApprovalRuleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, diags := expandApprovalRule(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateApprovalRuleScopes(request.ScopingStrategy, len(request.TagScopes), len(request.IdScopes)); err != nil {
		resp.Diagnostics.AddError("invalid approval rule scopes", err.Error())
		return
	}

	spaceID := resolveApprovalRuleSpaceID(r.Client, plan.SpaceID)
	rule, err := createApprovalRule(r.Client, spaceID, request)
	if err != nil {
		resp.Diagnostics.AddError("unable to create approval rule", describeApprovalRuleWriteError(r.Client, spaceID, "", err))
		return
	}

	flattenApprovalRule(rule, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *approvalRuleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.ApprovalRuleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveApprovalRuleSpaceID(r.Client, state.SpaceID)
	rule, err := getApprovalRule(r.Client, spaceID, state.GetID())
	if errors.IsNotFound(err) {
		hidden, hiddenErr := findHiddenApprovalRule(r.Client, spaceID, state.GetID())
		if hiddenErr != nil {
			resp.Diagnostics.AddError("unable to load approval rule", hiddenErr.Error())
			return
		}
		if hidden != "" {
			// An import only knows the ID, so there is no state to keep.
			if state.Name.IsNull() {
				resp.Diagnostics.AddError("unable to load approval rule", hidden)
				return
			}
			// Dropping the rule would plan a second one, and an error would
			// block the apply that enables approvals again.
			resp.Diagnostics.AddWarning("unable to refresh approval rule "+state.GetID(), hidden+" The rule stays in the state as it was last read.")
			return
		}
	}
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.ApprovalRuleResourceDescription); err != nil {
			resp.Diagnostics.AddError("unable to load approval rule", err.Error())
		}
		return
	}
	if rule.ID == "" || !strings.EqualFold(rule.ID, state.GetID()) {
		resp.Diagnostics.AddError("unable to load approval rule", fmt.Sprintf("Octopus answered %q when asked for approval rule %q", rule.ID, state.GetID()))
		return
	}

	flattenApprovalRule(rule, &state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *approvalRuleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.ApprovalRuleResourceDescription)

	var plan schemas.ApprovalRuleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, diags := expandApprovalRule(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateApprovalRuleScopes(request.ScopingStrategy, len(request.TagScopes), len(request.IdScopes)); err != nil {
		resp.Diagnostics.AddError("invalid approval rule scopes", err.Error())
		return
	}

	spaceID := resolveApprovalRuleSpaceID(r.Client, plan.SpaceID)
	rule, err := updateApprovalRule(r.Client, spaceID, plan.GetID(), request)
	if err != nil {
		resp.Diagnostics.AddError("unable to update approval rule", describeApprovalRuleWriteError(r.Client, spaceID, plan.GetID(), err))
		return
	}

	flattenApprovalRule(rule, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *approvalRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.ApprovalRuleResourceDescription)

	var state schemas.ApprovalRuleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveApprovalRuleSpaceID(r.Client, state.SpaceID)
	err := errors.RetryOnTransientFailure(ctx, "deleting approval rule "+state.GetID(), func() error {
		// Concurrent deletes deadlock each other in Octopus's relational
		// approval rule tables: of 30, 2 to 9 succeed. The retry alone runs out
		// for a large configuration, and is left for other clients.
		internal.KeyedMutex.Lock(approvalRuleDeleteLock)
		defer internal.KeyedMutex.Unlock(approvalRuleDeleteLock)
		return deleteApprovalRule(r.Client, spaceID, state.GetID())
	})
	if errors.IsNotFound(err) {
		// The rule is gone, unless Octopus only hides it.
		hidden, hiddenErr := findHiddenApprovalRule(r.Client, spaceID, state.GetID())
		switch {
		case hiddenErr != nil:
			err = hiddenErr
		case hidden != "":
			err = fmt.Errorf("%s", hidden)
		default:
			return
		}
	}
	if err != nil {
		resp.Diagnostics.AddError("unable to delete approval rule", err.Error())
	}
}

const approvalRuleDeleteLock = "approval-rule-delete"

// findHiddenApprovalRule explains a 404 for a rule that can still exist. Octopus
// answers one for every rule while approvals are disabled, and for a rule whose
// scopes were edited with version 2 of the API. It returns an empty string when
// the rule, or its space, is gone.
func findHiddenApprovalRule(client newclient.Client, spaceID string, id string) (string, error) {
	_, err := newclient.Get[resources.Resources[*approvalRule]](client.HttpSession(), approvalRulesPath(spaceID)+"?skip=0&take=1")
	if errors.IsNotFound(err) {
		if _, err := spaces.GetByID(client, spaceID); err != nil {
			if errors.IsNotFound(err) {
				return "", nil
			}
			return "", err
		}
		return "Octopus does not answer requests for approval rules, because Octopus Approvals is disabled or the server does not support it. Enable it, for example with octopusdeploy_octopus_approvals_configuration.", nil
	}
	if err != nil || id == "" {
		return "", err
	}

	rule, err := newclient.Get[approvalRuleV2](client.HttpSession(), approvalRulePath(spaceID, id)+"/v2")
	if errors.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Approval rule %q (%s) has scopes that only version 2 of the approval rules API supports, and this resource does not. Remove those scopes in Octopus, or remove the rule from the Terraform state.", rule.Name, rule.ID), nil
}

// describeApprovalRuleWriteError adds what a 404 can mean. Octopus answers the
// same text for approvals that are disabled and for every ID it cannot find.
func describeApprovalRuleWriteError(client newclient.Client, spaceID string, id string, err error) string {
	if !errors.IsNotFound(err) {
		return err.Error()
	}
	if hidden, hiddenErr := findHiddenApprovalRule(client, spaceID, id); hiddenErr == nil && hidden != "" {
		return hidden
	}
	return fmt.Sprintf("%s\n\nCheck that space %s exists, and that it holds the projects, environments, teams and tags the rule names.", err.Error(), spaceID)
}

// approvalRuleTagScope is one entry of the TagScopes property of an approval
// rule. The server assigns each scope an ID of its own, which is not modelled
// in the Terraform schema.
type approvalRuleTagScope struct {
	ProjectTags     []string `json:"ProjectTags"`
	EnvironmentTags []string `json:"EnvironmentTags"`
}

// approvalRuleIdScope is one entry of the IdScopes property of an approval rule.
type approvalRuleIdScope struct {
	ProjectID      string   `json:"ProjectId"`
	EnvironmentIDs []string `json:"EnvironmentIds"`
}

// approvalRule is the ApprovalRuleResource returned by the approval rule
// endpoints.
type approvalRule struct {
	ID                         string                 `json:"Id"`
	SpaceID                    string                 `json:"SpaceId"`
	Name                       string                 `json:"Name"`
	Description                string                 `json:"Description"`
	ScopingStrategy            string                 `json:"ScopingStrategy"`
	TenantApprovalStrategy     string                 `json:"TenantApprovalStrategy"`
	DeploymentApprovalStrategy string                 `json:"DeploymentApprovalStrategy"`
	TagScopes                  []approvalRuleTagScope `json:"TagScopes"`
	IdScopes                   []approvalRuleIdScope  `json:"IdScopes"`
	MinimumApproversRequired   int64                  `json:"MinimumApproversRequired"`
	AllowSelfApproval          bool                   `json:"AllowSelfApproval"`
	IsDisabled                 bool                   `json:"IsDisabled"`
	ApprovingUserIDs           []string               `json:"ApprovingUserIds"`
	ApprovingTeamIDs           []string               `json:"ApprovingTeamIds"`
}

// approvalRuleV2 is the part of a version 2 rule that identifies it.
type approvalRuleV2 struct {
	ID   string `json:"Id"`
	Name string `json:"Name"`
}

// approvalRuleRequest is the body accepted by the create and modify endpoints.
// The space and the rule ID come from the URL, so neither is sent here. Unlike
// most Octopus commands, both endpoints reject an empty ScopingStrategy, so the
// field is always populated - see resolveApprovalRuleScopingStrategy.
type approvalRuleRequest struct {
	Name                       string                 `json:"Name"`
	Description                string                 `json:"Description"`
	ScopingStrategy            string                 `json:"ScopingStrategy"`
	TenantApprovalStrategy     string                 `json:"TenantApprovalStrategy"`
	DeploymentApprovalStrategy string                 `json:"DeploymentApprovalStrategy"`
	TagScopes                  []approvalRuleTagScope `json:"TagScopes"`
	IdScopes                   []approvalRuleIdScope  `json:"IdScopes"`
	MinimumApproversRequired   int64                  `json:"MinimumApproversRequired"`
	AllowSelfApproval          bool                   `json:"AllowSelfApproval"`
	IsDisabled                 bool                   `json:"IsDisabled"`
	ApprovingUserIDs           []string               `json:"ApprovingUserIds"`
	ApprovingTeamIDs           []string               `json:"ApprovingTeamIds"`
}

// resolveApprovalRuleSpaceID falls back to the space the provider client is
// bound to, which Octopus resolves to the default space when the provider has
// no space configured.
func resolveApprovalRuleSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

func approvalRulesPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/approvalrules", url.PathEscape(spaceID))
}

func approvalRulePath(spaceID string, id string) string {
	return fmt.Sprintf("%s/%s", approvalRulesPath(spaceID), url.PathEscape(id))
}

func createApprovalRule(client newclient.Client, spaceID string, request *approvalRuleRequest) (*approvalRule, error) {
	return newclient.Post[approvalRule](client.HttpSession(), approvalRulesPath(spaceID), request)
}

func getApprovalRule(client newclient.Client, spaceID string, id string) (*approvalRule, error) {
	return newclient.Get[approvalRule](client.HttpSession(), approvalRulePath(spaceID, id))
}

func updateApprovalRule(client newclient.Client, spaceID string, id string, request *approvalRuleRequest) (*approvalRule, error) {
	return newclient.Put[approvalRule](client.HttpSession(), approvalRulePath(spaceID, id), request)
}

func deleteApprovalRule(client newclient.Client, spaceID string, id string) error {
	return newclient.Delete(client.HttpSession(), approvalRulePath(spaceID, id))
}

// listApprovalRules reads the rules of a space. The collection endpoint accepts
// skip, take and partialName only - it has no ids filter and no exact name
// filter - so callers requesting anything else read every rule and filter it
// locally.
func listApprovalRules(client newclient.Client, spaceID string) ([]*approvalRule, error) {
	path := fmt.Sprintf("%s?skip=0&take=%d", approvalRulesPath(spaceID), math.MaxInt32)

	response, err := newclient.Get[resources.Resources[*approvalRule]](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	return response.Items, nil
}

// resolveApprovalRuleScopingStrategy decides which value to send as the rule's
// ScopingStrategy. Octopus derives the strategy from whichever scope list is
// populated, so an unset attribute follows the populated list rather than a
// schema default; that keeps the stored strategy consistent with the scopes the
// configuration supplied.
func resolveApprovalRuleScopingStrategy(configured types.String, tagScopeCount int, idScopeCount int) string {
	if !configured.IsNull() && !configured.IsUnknown() {
		return configured.ValueString()
	}

	if idScopeCount > 0 {
		return schemas.ApprovalRuleScopingStrategyId
	}

	return schemas.ApprovalRuleScopingStrategyTag
}

// validateApprovalRuleScopes rejects the scope combinations that Octopus either
// refuses or resolves by silently discarding one of the scope lists, which
// Terraform would report as an inconsistent result rather than as an error the
// author can act on.
func validateApprovalRuleScopes(strategy string, tagScopeCount int, idScopeCount int) error {
	if tagScopeCount > 0 && idScopeCount > 0 {
		return fmt.Errorf("an approval rule can populate tag_scopes or id_scopes, but not both")
	}

	if tagScopeCount == 0 && idScopeCount == 0 {
		return nil
	}

	if strategy == schemas.ApprovalRuleScopingStrategyTag && tagScopeCount == 0 {
		return fmt.Errorf("a tag_scopes strategy requires at least one tag scope; scope the rule by id_scopes instead, or remove scoping_strategy to let Octopus derive it")
	}

	if strategy == schemas.ApprovalRuleScopingStrategyId && idScopeCount == 0 {
		return fmt.Errorf("an id_scopes strategy requires at least one id scope; scope the rule by tag_scopes instead, or remove scoping_strategy to let Octopus derive it")
	}

	return nil
}

// expandApprovalRuleStrings unwraps one of the collections the rule holds. An
// unset or still unknown collection expands to an empty slice rather than nil so
// the request body always carries an array the server can bind.
func expandApprovalRuleStrings(values types.Set) []string {
	if values.IsNull() || values.IsUnknown() {
		return []string{}
	}

	expanded := make([]string, 0, len(values.Elements()))
	for _, value := range values.Elements() {
		if str, ok := value.(types.String); ok {
			expanded = append(expanded, str.ValueString())
		}
	}

	return expanded
}

func expandApprovalRuleTagScopes(ctx context.Context, scopes types.Set, diags *diag.Diagnostics) []approvalRuleTagScope {
	if scopes.IsNull() || scopes.IsUnknown() {
		return []approvalRuleTagScope{}
	}

	var elements []schemas.ApprovalRuleTagScopeModel
	diags.Append(scopes.ElementsAs(ctx, &elements, false)...)
	if diags.HasError() {
		return nil
	}

	expanded := make([]approvalRuleTagScope, 0, len(elements))
	for _, element := range elements {
		expanded = append(expanded, approvalRuleTagScope{
			ProjectTags:     expandApprovalRuleStrings(element.ProjectTags),
			EnvironmentTags: expandApprovalRuleStrings(element.EnvironmentTags),
		})
	}

	return expanded
}

func expandApprovalRuleIdScopes(ctx context.Context, scopes types.Set, diags *diag.Diagnostics) []approvalRuleIdScope {
	if scopes.IsNull() || scopes.IsUnknown() {
		return []approvalRuleIdScope{}
	}

	var elements []schemas.ApprovalRuleIdScopeModel
	diags.Append(scopes.ElementsAs(ctx, &elements, false)...)
	if diags.HasError() {
		return nil
	}

	expanded := make([]approvalRuleIdScope, 0, len(elements))
	for _, element := range elements {
		expanded = append(expanded, approvalRuleIdScope{
			ProjectID:      element.ProjectID.ValueString(),
			EnvironmentIDs: expandApprovalRuleStrings(element.EnvironmentIDs),
		})
	}

	return expanded
}

func expandApprovalRule(ctx context.Context, model *schemas.ApprovalRuleResourceModel) (*approvalRuleRequest, diag.Diagnostics) {
	var diags diag.Diagnostics

	tagScopes := expandApprovalRuleTagScopes(ctx, model.TagScopes, &diags)
	if diags.HasError() {
		return nil, diags
	}

	idScopes := expandApprovalRuleIdScopes(ctx, model.IdScopes, &diags)
	if diags.HasError() {
		return nil, diags
	}

	request := &approvalRuleRequest{
		Name:                       model.Name.ValueString(),
		Description:                model.Description.ValueString(),
		ScopingStrategy:            resolveApprovalRuleScopingStrategy(model.ScopingStrategy, len(tagScopes), len(idScopes)),
		TenantApprovalStrategy:     model.TenantApprovalStrategy.ValueString(),
		DeploymentApprovalStrategy: model.DeploymentApprovalStrategy.ValueString(),
		TagScopes:                  tagScopes,
		IdScopes:                   idScopes,
		MinimumApproversRequired:   model.MinimumApproversRequired.ValueInt64(),
		AllowSelfApproval:          model.AllowSelfApproval.ValueBool(),
		IsDisabled:                 model.IsDisabled.ValueBool(),
		ApprovingUserIDs:           expandApprovalRuleStrings(model.ApprovingUserIDs),
		ApprovingTeamIDs:           expandApprovalRuleStrings(model.ApprovingTeamIDs),
	}

	return request, diags
}

// approvalRuleIDKey identifies a collection of IDs. Octopus ignores the case of
// an ID, the order of a collection and members that are repeated.
func approvalRuleIDKey(ids []string) string {
	key := make([]string, 0, len(ids))
	for _, id := range ids {
		key = append(key, strings.ToLower(id))
	}
	slices.Sort(key)
	return strings.Join(slices.Compact(key), ",")
}

func (s approvalRuleTagScope) key() string {
	return approvalRuleIDKey(s.ProjectTags) + "|" + approvalRuleIDKey(s.EnvironmentTags)
}

func (s approvalRuleIdScope) key() string {
	return strings.ToLower(s.ProjectID) + "|" + approvalRuleIDKey(s.EnvironmentIDs)
}

// distinctApprovalRuleScopes removes repeated scopes. Octopus can hold the same
// scope twice, which a Terraform set cannot.
func distinctApprovalRuleScopes[T interface{ key() string }](scopes []T) []T {
	seen := make(map[string]bool, len(scopes))
	distinct := make([]T, 0, len(scopes))
	for _, scope := range scopes {
		if key := scope.key(); !seen[key] {
			seen[key] = true
			distinct = append(distinct, scope)
		}
	}
	return distinct
}

func sameApprovalRuleScopes[T interface{ key() string }](first []T, second []T) bool {
	keys := func(scopes []T) []string {
		result := make([]string, 0, len(scopes))
		for _, scope := range distinctApprovalRuleScopes(scopes) {
			result = append(result, scope.key())
		}
		slices.Sort(result)
		return result
	}
	return slices.Equal(keys(first), keys(second))
}

// flattenApprovalRuleApprovers returns current when Octopus holds the same IDs,
// which keeps the case the configuration uses.
func flattenApprovalRuleApprovers(current types.Set, answered []string) types.Set {
	if !current.IsNull() && !current.IsUnknown() && approvalRuleIDKey(expandApprovalRuleStrings(current)) == approvalRuleIDKey(answered) {
		return current
	}
	return flattenApprovalRuleStrings(answered)
}

// flattenApprovalRuleStrings answers a set without repeated members. A
// collection Octopus answered empty stays an empty set instead of becoming null.
func flattenApprovalRuleStrings(values []string) types.Set {
	seen := make(map[string]bool, len(values))
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		if key := strings.ToLower(value); !seen[key] {
			seen[key] = true
			elements = append(elements, types.StringValue(value))
		}
	}

	return types.SetValueMust(types.StringType, elements)
}

func flattenApprovalRuleTagScopes(scopes []approvalRuleTagScope, diags *diag.Diagnostics) types.Set {
	elementType := types.ObjectType{AttrTypes: schemas.ApprovalRuleResourceTagScopeObjectType()}
	elements := make([]attr.Value, 0, len(scopes))

	for _, scope := range distinctApprovalRuleScopes(scopes) {
		element, elementDiags := types.ObjectValue(schemas.ApprovalRuleResourceTagScopeObjectType(), map[string]attr.Value{
			"project_tags":     flattenApprovalRuleStrings(scope.ProjectTags),
			"environment_tags": flattenApprovalRuleStrings(scope.EnvironmentTags),
		})
		diags.Append(elementDiags...)
		if elementDiags.HasError() {
			return types.SetNull(elementType)
		}

		elements = append(elements, element)
	}

	set, setDiags := types.SetValue(elementType, elements)
	diags.Append(setDiags...)

	return set
}

// flattenApprovalRuleIdScopes builds the id_scopes set of the resource.
func flattenApprovalRuleIdScopes(scopes []approvalRuleIdScope, diags *diag.Diagnostics) types.Set {
	elementType := types.ObjectType{AttrTypes: schemas.ApprovalRuleResourceIdScopeObjectType()}
	elements := make([]attr.Value, 0, len(scopes))

	for _, scope := range distinctApprovalRuleScopes(scopes) {
		element, elementDiags := types.ObjectValue(schemas.ApprovalRuleResourceIdScopeObjectType(), map[string]attr.Value{
			"project_id":      types.StringValue(scope.ProjectID),
			"environment_ids": flattenApprovalRuleStrings(scope.EnvironmentIDs),
		})
		diags.Append(elementDiags...)
		if elementDiags.HasError() {
			return types.SetNull(elementType)
		}

		elements = append(elements, element)
	}

	set, setDiags := types.SetValue(elementType, elements)
	diags.Append(setDiags...)

	return set
}

// flattenApprovalRuleTagScopesForDataSource builds the tag_scopes attribute of
// the data source. It stays a list: the data source has no configuration to
// disagree with and its output is read positionally, so the order Octopus
// answers has nothing to break.
func flattenApprovalRuleTagScopesForDataSource(scopes []approvalRuleTagScope, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: schemas.ApprovalRuleTagScopeObjectType()}
	elements := make([]attr.Value, 0, len(scopes))

	for _, scope := range scopes {
		element, elementDiags := types.ObjectValue(schemas.ApprovalRuleTagScopeObjectType(), map[string]attr.Value{
			"project_tags":     util.FlattenStringList(scope.ProjectTags),
			"environment_tags": util.FlattenStringList(scope.EnvironmentTags),
		})
		diags.Append(elementDiags...)
		if elementDiags.HasError() {
			return types.ListNull(elementType)
		}

		elements = append(elements, element)
	}

	list, listDiags := types.ListValue(elementType, elements)
	diags.Append(listDiags...)

	return list
}

// flattenApprovalRuleIdScopesForDataSource builds the id_scopes attribute of the
// data source, which stays a list for the same reason as the tag scopes.
func flattenApprovalRuleIdScopesForDataSource(scopes []approvalRuleIdScope, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: schemas.ApprovalRuleIdScopeObjectType()}
	elements := make([]attr.Value, 0, len(scopes))

	for _, scope := range scopes {
		element, elementDiags := types.ObjectValue(schemas.ApprovalRuleIdScopeObjectType(), map[string]attr.Value{
			"project_id":      types.StringValue(scope.ProjectID),
			"environment_ids": util.FlattenStringList(scope.EnvironmentIDs),
		})
		diags.Append(elementDiags...)
		if elementDiags.HasError() {
			return types.ListNull(elementType)
		}

		elements = append(elements, element)
	}

	list, listDiags := types.ListValue(elementType, elements)
	diags.Append(listDiags...)

	return list
}

// flattenApprovalRule copies a rule read from the API into a Terraform model,
// which holds the plan or the prior state. A value that Octopus stores in another
// spelling - trimmed, or an ID in another case - keeps the one in the model.
func flattenApprovalRule(rule *approvalRule, model *schemas.ApprovalRuleResourceModel, diags *diag.Diagnostics) {
	model.ID = types.StringValue(rule.ID)
	model.SpaceID = keepIDCase(model.SpaceID, rule.SpaceID)
	model.Name = keepUntrimmedValue(model.Name, rule.Name)
	model.Description = keepUntrimmedValue(model.Description, rule.Description)
	model.ScopingStrategy = types.StringValue(rule.ScopingStrategy)
	model.TenantApprovalStrategy = types.StringValue(rule.TenantApprovalStrategy)
	model.DeploymentApprovalStrategy = types.StringValue(rule.DeploymentApprovalStrategy)
	model.MinimumApproversRequired = types.Int64Value(rule.MinimumApproversRequired)
	model.AllowSelfApproval = types.BoolValue(rule.AllowSelfApproval)
	model.IsDisabled = types.BoolValue(rule.IsDisabled)

	model.ApprovingUserIDs = flattenApprovalRuleApprovers(model.ApprovingUserIDs, rule.ApprovingUserIDs)
	model.ApprovingTeamIDs = flattenApprovalRuleApprovers(model.ApprovingTeamIDs, rule.ApprovingTeamIDs)

	currentTagScopes := expandApprovalRuleTagScopes(context.Background(), model.TagScopes, diags)
	if model.TagScopes.IsNull() || model.TagScopes.IsUnknown() || !sameApprovalRuleScopes(currentTagScopes, rule.TagScopes) {
		model.TagScopes = flattenApprovalRuleTagScopes(rule.TagScopes, diags)
	}
	currentIdScopes := expandApprovalRuleIdScopes(context.Background(), model.IdScopes, diags)
	if model.IdScopes.IsNull() || model.IdScopes.IsUnknown() || !sameApprovalRuleScopes(currentIdScopes, rule.IdScopes) {
		model.IdScopes = flattenApprovalRuleIdScopes(rule.IdScopes, diags)
	}
}

func flattenApprovalRuleForDataSource(rule *approvalRule) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics

	tagScopes := flattenApprovalRuleTagScopesForDataSource(rule.TagScopes, &diags)
	if diags.HasError() {
		return nil, diags
	}

	idScopes := flattenApprovalRuleIdScopesForDataSource(rule.IdScopes, &diags)
	if diags.HasError() {
		return nil, diags
	}

	value, valueDiags := types.ObjectValue(schemas.ApprovalRuleObjectType(), map[string]attr.Value{
		"id":                           types.StringValue(rule.ID),
		"allow_self_approval":          types.BoolValue(rule.AllowSelfApproval),
		"approving_team_ids":           util.FlattenStringList(rule.ApprovingTeamIDs),
		"approving_user_ids":           util.FlattenStringList(rule.ApprovingUserIDs),
		"deployment_approval_strategy": types.StringValue(rule.DeploymentApprovalStrategy),
		"description":                  types.StringValue(rule.Description),
		"id_scopes":                    idScopes,
		"is_disabled":                  types.BoolValue(rule.IsDisabled),
		"minimum_approvers_required":   types.Int64Value(rule.MinimumApproversRequired),
		"name":                         types.StringValue(rule.Name),
		"scoping_strategy":             types.StringValue(rule.ScopingStrategy),
		"space_id":                     types.StringValue(rule.SpaceID),
		"tag_scopes":                   tagScopes,
		"tenant_approval_strategy":     types.StringValue(rule.TenantApprovalStrategy),
	})
	diags.Append(valueDiags...)

	return value, diags
}
