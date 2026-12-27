package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type featureFlagResource struct {
	*Config
}

var _ resource.Resource = &featureFlagResource{}
var _ resource.ResourceWithImportState = &featureFlagResource{}

func NewFeatureFlagResource() resource.Resource {
	return &featureFlagResource{}
}

func (r *featureFlagResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.FeatureFlagResourceName)
}

func (r *featureFlagResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.FeatureFlagSchema{}.GetResourceSchema()
}

func (r *featureFlagResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// featureFlagImportProjectID and featureFlagImportFlagID are the shapes an
// import identifier's two parts must hold. An import ID is used to build a
// request path, so a part carrying a separator or a dot segment is refused
// rather than turned into an address the caller did not name.
var (
	featureFlagImportProjectID = regexp.MustCompile(`^(?i:projects)-\d+$`)
	featureFlagImportFlagID    = regexp.MustCompile(`^(?i:featuretoggles)-\d+$`)
)

// ImportState takes the project and the flag, separated by a colon, because
// every feature flag endpoint is scoped to a project; the flag ID alone cannot
// be resolved.
func (r *featureFlagResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	projectID, flagID, found := strings.Cut(req.ID, ":")
	if !found || !featureFlagImportProjectID.MatchString(projectID) || !featureFlagImportFlagID.MatchString(flagID) {
		resp.Diagnostics.AddError(
			"Incorrect Import Identifier",
			fmt.Sprintf("Expected import identifier with format: ProjectId:FeatureFlagId (e.g. Projects-123:FeatureToggles-1). Got: %q", req.ID),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), projectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), flagID)...)
}

func (r *featureFlagResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.FeatureFlagResourceDescription)

	var plan schemas.FeatureFlagResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request, diags := expandFeatureFlagForCreate(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateFeatureFlagEnvironments(request.Environments); err != nil {
		resp.Diagnostics.AddError("invalid feature flag", err.Error())
		return
	}

	spaceID := resolveFeatureFlagSpaceID(r.Client, plan.SpaceID)
	projectID := plan.ProjectID.ValueString()

	flag, err := createFeatureFlag(r.Client, spaceID, projectID, request)
	if err != nil {
		resp.Diagnostics.AddError("unable to create feature flag", err.Error())
		return
	}

	recordCreatedEntity(ctx, resp, flag.ID, spaceID)
	// Octopus only finds a flag through its project
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), projectID)...)

	// The create endpoint has no DefaultIsEnabled property, so a flag that
	// enables it is updated once Octopus has assigned the identifiers the
	// update needs. Without this the flag would come back disabled and the next
	// plan would propose a change the author never asked for.
	if plan.DefaultIsEnabled.ValueBool() {
		updated, err := modifyFeatureFlag(r.Client, spaceID, projectID, flag.ID, convertFeatureFlagToModifyRequest(flag, plan.DefaultIsEnabled.ValueBool()))
		if err != nil {
			resp.Diagnostics.AddError("unable to create feature flag", fmt.Sprintf("the flag was created but Octopus could not enable it by default: %s", err.Error()))
			return
		}

		flag = updated
	}

	orderFlagEnvironments(ctx, flag, plan.Environments, &resp.Diagnostics)
	retainConfiguredTriggerValues(ctx, flag, plan.Environments, &resp.Diagnostics)
	keepConfiguredIDCasing(ctx, flag, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	var state schemas.FeatureFlagResourceModel
	flattenFeatureFlag(flag, &state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *featureFlagResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.FeatureFlagResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	flag, err := getFeatureFlag(r.Client, resolveFeatureFlagSpaceID(r.Client, state.SpaceID), state.ProjectID.ValueString(), state.GetID())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.FeatureFlagResourceDescription); err != nil {
			resp.Diagnostics.AddError("unable to load feature flag", err.Error())
		}
		return
	}

	orderFlagEnvironments(ctx, flag, state.Environments, &resp.Diagnostics)
	retainConfiguredTriggerValues(ctx, flag, state.Environments, &resp.Diagnostics)
	// The state holds the spelling the configuration last wrote, which is kept
	// where Octopus answers its own capitalisation of the same identifier.
	keepConfiguredIDCasing(ctx, flag, &state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	var refreshed schemas.FeatureFlagResourceModel
	flattenFeatureFlag(flag, &refreshed, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *featureFlagResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.FeatureFlagResourceDescription)

	var plan schemas.FeatureFlagResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state schemas.FeatureFlagResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// An update replaces the whole flag and Octopus refuses one without a slug, so send back what the configuration leaves
	// out. The rollout group is not one of these: leaving it out is how a flag is taken out of its group.
	if plan.Slug.IsUnknown() {
		plan.Slug = state.Slug
	}
	if plan.Tags.IsUnknown() {
		plan.Tags = state.Tags
	}

	request, diags := expandFeatureFlagForModify(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := validateFeatureFlagEnvironments(request.Environments); err != nil {
		resp.Diagnostics.AddError("invalid feature flag", err.Error())
		return
	}

	// A phase that is configured without an ID is recreated by Octopus, which
	// restarts its schedule, so the identifiers held in state are carried over
	// to the phases the update re-states.
	assignFeatureFlagPhaseIDs(ctx, request.Environments, state.Environments, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	flag, err := modifyFeatureFlag(r.Client, resolveFeatureFlagSpaceID(r.Client, plan.SpaceID), plan.ProjectID.ValueString(), plan.GetID(), request)
	if err != nil {
		resp.Diagnostics.AddError("unable to update feature flag", err.Error())
		return
	}

	orderFlagEnvironments(ctx, flag, plan.Environments, &resp.Diagnostics)
	retainConfiguredTriggerValues(ctx, flag, plan.Environments, &resp.Diagnostics)
	keepConfiguredIDCasing(ctx, flag, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	var updated schemas.FeatureFlagResourceModel
	flattenFeatureFlag(flag, &updated, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &updated)...)
}

func (r *featureFlagResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.FeatureFlagResourceDescription)

	var state schemas.FeatureFlagResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Flags of one project are deleted in parallel and can deadlock each other
	// in Octopus's relational feature flag tables.
	spaceID := resolveFeatureFlagSpaceID(r.Client, state.SpaceID)
	err := errors.RetryOnTransientFailure(ctx, "deleting feature flag "+state.GetID(), func() error {
		return deleteFeatureFlag(r.Client, spaceID, state.ProjectID.ValueString(), state.GetID())
	})
	if err != nil {
		resp.Diagnostics.AddError("unable to delete feature flag", err.Error())
	}
}

// featureFlagCondition is one condition of a rule, as Octopus returns it. The
// properties a condition does not use are absent from its JSON.
type featureFlagCondition struct {
	Type       string   `json:"Type"`
	TenantIDs  []string `json:"TenantIds"`
	Tags       []string `json:"Tags"`
	Key        string   `json:"Key"`
	Values     []string `json:"Values"`
	Version    string   `json:"Version"`
	Percentage *int64   `json:"Percentage"`
}

// featureFlagRule is one rule of a phase, as Octopus returns it.
type featureFlagRule struct {
	Name       string                 `json:"Name"`
	Conditions []featureFlagCondition `json:"Conditions"`
}

// featureFlagTrigger is one phase trigger, as Octopus returns it. EnableAt is a
// wall-clock date and time without an offset; Timezone is one of Octopus's own
// identifiers, which is not always the name that was submitted.
type featureFlagTrigger struct {
	Type     string `json:"Type"`
	EnableAt string `json:"EnableAt"`
	Timezone string `json:"Timezone"`
	Unit     string `json:"Unit"`
	Value    *int64 `json:"Value"`
}

// featureFlagPhase is one rollout phase of an environment, as Octopus returns
// it. EnabledAt and DueAt are derived by Octopus from the phase's triggers.
type featureFlagPhase struct {
	ID        string               `json:"Id"`
	Name      string               `json:"Name"`
	IsEnabled bool                 `json:"IsEnabled"`
	EnabledAt string               `json:"EnabledAt"`
	DueAt     string               `json:"DueAt"`
	Rules     []featureFlagRule    `json:"Rules"`
	Triggers  []featureFlagTrigger `json:"Triggers"`
}

// featureFlagEnvironment is one environment of a feature flag, as Octopus
// returns it.
type featureFlagEnvironment struct {
	DeploymentEnvironmentID string             `json:"DeploymentEnvironmentId"`
	IsEnabled               bool               `json:"IsEnabled"`
	Phases                  []featureFlagPhase `json:"Phases"`
}

// featureFlag is the FeatureFlagResource returned by the feature flag
// endpoints.
type featureFlag struct {
	ID               string                   `json:"Id"`
	SpaceID          string                   `json:"SpaceId"`
	ProjectID        string                   `json:"ProjectId"`
	Name             string                   `json:"Name"`
	Slug             string                   `json:"Slug"`
	DefaultIsEnabled bool                     `json:"DefaultIsEnabled"`
	Description      string                   `json:"Description"`
	Environments     []featureFlagEnvironment `json:"Environments"`
	Tags             []string                 `json:"Tags"`
	RolloutGroupID   *string                  `json:"RolloutGroupId"`
	Created          string                   `json:"Created"`
}

// featureFlagSummary is the FeatureFlagSummaryResource returned by the
// collection endpoint. A summary carries the phases of a flag without their
// rules, so callers that need the full flag read it by ID.
type featureFlagSummary struct {
	ID               string                   `json:"Id"`
	SpaceID          string                   `json:"SpaceId"`
	ProjectID        string                   `json:"ProjectId"`
	Name             string                   `json:"Name"`
	Slug             string                   `json:"Slug"`
	DefaultIsEnabled bool                     `json:"DefaultIsEnabled"`
	Description      string                   `json:"Description"`
	Environments     []featureFlagEnvironment `json:"Environments"`
	Tags             []string                 `json:"Tags"`
	RolloutGroupID   *string                  `json:"RolloutGroupId"`
	Created          string                   `json:"Created"`
}

// featureFlagConditionRequest is one condition of the body accepted by the
// create and modify endpoints. A condition sends only the properties its type
// reads; the server ignores the others, which would leave state and
// configuration disagreeing.
type featureFlagConditionRequest struct {
	Type       string   `json:"Type"`
	TenantIDs  []string `json:"TenantIds,omitempty"`
	Tags       []string `json:"Tags,omitempty"`
	Key        string   `json:"Key,omitempty"`
	Values     []string `json:"Values,omitempty"`
	Version    string   `json:"Version,omitempty"`
	Percentage *int64   `json:"Percentage,omitempty"`
}

type featureFlagRuleRequest struct {
	Name       string                        `json:"Name"`
	Conditions []featureFlagConditionRequest `json:"Conditions"`
}

type featureFlagTriggerRequest struct {
	Type     string `json:"Type"`
	EnableAt string `json:"EnableAt,omitempty"`
	Timezone string `json:"Timezone,omitempty"`
	Unit     string `json:"Unit,omitempty"`
	Value    *int64 `json:"Value,omitempty"`
}

// featureFlagPhaseRequest is one phase of the request body. Id is sent on
// modify only: an existing phase re-submitted with its ID keeps its schedule,
// while one submitted without it is recreated.
type featureFlagPhaseRequest struct {
	ID        string                      `json:"Id,omitempty"`
	Name      string                      `json:"Name"`
	IsEnabled bool                        `json:"IsEnabled"`
	Rules     []featureFlagRuleRequest    `json:"Rules"`
	Triggers  []featureFlagTriggerRequest `json:"Triggers"`
}

type featureFlagEnvironmentRequest struct {
	DeploymentEnvironmentID string                    `json:"DeploymentEnvironmentId"`
	IsEnabled               bool                      `json:"IsEnabled"`
	Phases                  []featureFlagPhaseRequest `json:"Phases"`
}

// createFeatureFlagRequest is the body accepted by the create endpoint. That
// endpoint has no DefaultIsEnabled property, so the property is absent here.
type createFeatureFlagRequest struct {
	Name           string                          `json:"Name"`
	Slug           string                          `json:"Slug,omitempty"`
	Description    string                          `json:"Description,omitempty"`
	Environments   []featureFlagEnvironmentRequest `json:"Environments"`
	Tags           []string                        `json:"Tags,omitempty"`
	RolloutGroupID string                          `json:"RolloutGroupId,omitempty"`
}

// modifyFeatureFlagRequest is the body accepted by the modify endpoint, which
// replaces the flag: an omitted description, tag list or rollout group is
// cleared, and an environment that is not sent is removed.
type modifyFeatureFlagRequest struct {
	Name             string                          `json:"Name"`
	Slug             string                          `json:"Slug"`
	Description      string                          `json:"Description,omitempty"`
	DefaultIsEnabled bool                            `json:"DefaultIsEnabled"`
	Environments     []featureFlagEnvironmentRequest `json:"Environments"`
	Tags             []string                        `json:"Tags,omitempty"`
	RolloutGroupID   string                          `json:"RolloutGroupId,omitempty"`
}

// resolveFeatureFlagSpaceID falls back to the space the provider client is
// bound to, which Octopus resolves to the default space when the provider has
// no space configured.
func resolveFeatureFlagSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

// featureFlagsPath addresses the feature flags of a project. The version
// suffix belongs to each route rather than to the group: the collection is
// feature-flags/v2 while a single flag is feature-flags/{id}/v2.
func featureFlagsPath(spaceID string, projectID string) string {
	return fmt.Sprintf("/api/%s/projects/%s/feature-flags", spaceID, projectID)
}

func listFeatureFlagsPath(spaceID string, projectID string) string {
	return fmt.Sprintf("%s/v2", featureFlagsPath(spaceID, projectID))
}

func featureFlagPath(spaceID string, projectID string, id string) string {
	return fmt.Sprintf("%s/%s/v2", featureFlagsPath(spaceID, projectID), id)
}

func createFeatureFlag(client newclient.Client, spaceID string, projectID string, request *createFeatureFlagRequest) (*featureFlag, error) {
	return newclient.Post[featureFlag](client.HttpSession(), listFeatureFlagsPath(spaceID, projectID), request)
}

func getFeatureFlag(client newclient.Client, spaceID string, projectID string, id string) (*featureFlag, error) {
	return newclient.Get[featureFlag](client.HttpSession(), featureFlagPath(spaceID, projectID, id))
}

func modifyFeatureFlag(client newclient.Client, spaceID string, projectID string, id string, request *modifyFeatureFlagRequest) (*featureFlag, error) {
	return newclient.Put[featureFlag](client.HttpSession(), featureFlagPath(spaceID, projectID, id), request)
}

func deleteFeatureFlag(client newclient.Client, spaceID string, projectID string, id string) error {
	return newclient.Delete(client.HttpSession(), featureFlagPath(spaceID, projectID, id))
}

// listFeatureFlagSummaries reads the flags of a project. The collection
// endpoint accepts skip, take, partialName, tags, environments and
// rolloutGroups only - it has no ids filter and no exact name filter - so
// callers that filter by anything else read every flag and narrow the result
// themselves.
func listFeatureFlagSummaries(client newclient.Client, spaceID string, projectID string, partialName string) ([]*featureFlagSummary, error) {
	path := fmt.Sprintf("%s?skip=0&take=%d", listFeatureFlagsPath(spaceID, projectID), math.MaxInt32)
	if strings.TrimSpace(partialName) != "" {
		path = fmt.Sprintf("%s&partialName=%s", path, url.QueryEscape(strings.TrimSpace(partialName)))
	}

	response, err := newclient.Get[resources.Resources[*featureFlagSummary]](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	return response.Items, nil
}

// featureFlagConditionAttributes returns the condition attributes its type
// reads, so a condition that populates anything else can be rejected before it
// is sent.
func featureFlagConditionAttributes(conditionType string) map[string]bool {
	switch conditionType {
	case schemas.FeatureFlagConditionTenantIsOneOf, schemas.FeatureFlagConditionTenantIsNotOneOf:
		return map[string]bool{"tenant_ids": true}
	case schemas.FeatureFlagConditionTenantHasTag, schemas.FeatureFlagConditionTenantDoesNotHaveTag:
		return map[string]bool{"tags": true}
	case schemas.FeatureFlagConditionContextAttributeIsOneOf, schemas.FeatureFlagConditionContextAttributeIsNotOneOf:
		return map[string]bool{"key": true, "values": true}
	case schemas.FeatureFlagConditionVersionIsAtLeast:
		return map[string]bool{"version": true}
	case schemas.FeatureFlagConditionPercentageByTenant, schemas.FeatureFlagConditionPercentageByContext:
		return map[string]bool{"percentage": true}
	default:
		return map[string]bool{}
	}
}

// validateFeatureFlagEnvironments rejects the payloads Octopus either refuses
// or answers by discarding part of the request. Reporting them as attribute
// errors gives the author the phase and rule at fault rather than a server
// failure partway through apply.
func validateFeatureFlagEnvironments(environments []featureFlagEnvironmentRequest) error {
	seenEnvironments := map[string]bool{}

	for _, environment := range environments {
		if seenEnvironments[environment.DeploymentEnvironmentID] {
			return fmt.Errorf("the environment %s is configured more than once; a feature flag configures each environment once", environment.DeploymentEnvironmentID)
		}
		seenEnvironments[environment.DeploymentEnvironmentID] = true

		firstDisabledPhase := ""
		for phaseIndex, phase := range environment.Phases {
			if len(phase.Rules) == 0 {
				return fmt.Errorf("the phase '%s' needs at least one rule; a phase without rules never matches and Octopus rejects it", phase.Name)
			}

			// Octopus requires the enabled phases of an environment to come
			// before its disabled ones, and refuses the configuration that
			// interleaves them.
			if !phase.IsEnabled {
				if firstDisabledPhase == "" {
					firstDisabledPhase = phase.Name
				}
			} else if firstDisabledPhase != "" {
				return fmt.Errorf("the phase '%s' cannot be enabled while the earlier phase '%s' is disabled; Octopus requires the enabled phases of an environment to come first", phase.Name, firstDisabledPhase)
			}

			if len(phase.Triggers) > 1 {
				return fmt.Errorf("the phase '%s' of %s has %d triggers; a phase can have at most one", phase.Name, environment.DeploymentEnvironmentID, len(phase.Triggers))
			}

			if phaseIndex == 0 {
				for _, trigger := range phase.Triggers {
					if trigger.Type == schemas.FeatureFlagTriggerRelativeToPreviousPhase {
						return fmt.Errorf("the phase '%s' cannot have a relative trigger because it is the first phase of %s", phase.Name, environment.DeploymentEnvironmentID)
					}
				}
			}

			for _, trigger := range phase.Triggers {
				if err := validateFeatureFlagTrigger(trigger, phase.IsEnabled); err != nil {
					return fmt.Errorf("the trigger of the phase '%s' of %s %s", phase.Name, environment.DeploymentEnvironmentID, err.Error())
				}
			}

			for _, rule := range phase.Rules {
				if len(rule.Conditions) == 0 {
					return fmt.Errorf("the rule '%s' of the phase '%s' needs at least one condition", rule.Name, phase.Name)
				}

				for _, condition := range rule.Conditions {
					if err := validateFeatureFlagCondition(condition); err != nil {
						return fmt.Errorf("the rule '%s' of the phase '%s' %s", rule.Name, phase.Name, err.Error())
					}
				}
			}
		}
	}

	return nil
}

// validateFeatureFlagTrigger rejects a trigger Octopus either refuses or
// answers by dropping part of it. The two trigger types read disjoint sets of
// attributes, and a phase Octopus finds due when it saves the flag comes back
// enabled whatever the configuration asked for, so a trigger it can already
// fire is refused before it is written.
func validateFeatureFlagTrigger(trigger featureFlagTriggerRequest, phaseIsEnabled bool) error {
	switch trigger.Type {
	case schemas.FeatureFlagTriggerRelativeToPreviousPhase:
		if trigger.EnableAt != "" {
			return fmt.Errorf("a relative-to-previous-phase trigger must not populate enable_at; Octopus ignores it and answers none, which the plan would hold as a change")
		}
		if trigger.Timezone != "" {
			return fmt.Errorf("a relative-to-previous-phase trigger must not populate timezone; Octopus ignores it and answers none, which the plan would hold as a change")
		}
		if trigger.Unit == "" {
			return fmt.Errorf("a relative-to-previous-phase trigger must set unit to Hours or Days; Octopus answers one that omits it with Hours, which the plan would hold as a change")
		}
		if trigger.Value == nil {
			return fmt.Errorf("a relative-to-previous-phase trigger must set value; Octopus refuses a trigger without a delay")
		}
		if *trigger.Value <= 0 {
			return fmt.Errorf("a relative-to-previous-phase trigger must have a delay greater than zero")
		}
		if limit, ok := maxTriggerDelay(trigger.Unit); ok && *trigger.Value > limit {
			return fmt.Errorf("a relative-to-previous-phase trigger of %d %s reaches past the year 9999, which is the last year a .NET date holds; Octopus refuses the delay", *trigger.Value, trigger.Unit)
		}

	case schemas.FeatureFlagTriggerAbsoluteDate:
		if trigger.Unit != "" {
			return fmt.Errorf("an absolute-date trigger must not populate unit; Octopus ignores it and answers none, which the plan would hold as a change")
		}
		if trigger.Value != nil {
			return fmt.Errorf("an absolute-date trigger must not populate value; Octopus ignores it and answers none, which the plan would hold as a change")
		}
		if trigger.EnableAt == "" {
			return fmt.Errorf("an absolute-date trigger must set enable_at; Octopus reads a missing date as the year 1, which activates the phase at once")
		}
		if trigger.Timezone == "" {
			return fmt.Errorf("an absolute-date trigger requires a timezone")
		}
		if !phaseIsEnabled {
			if instant, ok := wallClockInstant(trigger.EnableAt, trigger.Timezone); ok && instant.Before(time.Now()) {
				return fmt.Errorf("the absolute-date trigger activated at %s %s, which has passed; Octopus enables a phase whose trigger has passed when it saves the flag, and the phase would come back enabled while the plan holds it disabled - set the phase's is_enabled to true, or move the date", trigger.EnableAt, trigger.Timezone)
			}
		}

	default:
		return fmt.Errorf("%q is not a supported trigger type", trigger.Type)
	}

	return nil
}

// maxTriggerDelay bounds a relative trigger's delay to the span that still
// fits in a .NET DateTimeOffset: Octopus adds the delay to the previous
// phase's activation time and refuses one that overflows the year 9999. The
// bound is measured from now, so a delay near it is refused even where the
// previous phase activated earlier and Octopus would have accepted it.
//
// The span is counted in whole years rather than measured as a duration: the
// span to the year 9999 is far more than an int64 nanosecond count can hold,
// and a duration that long is silently clamped. Counting 365 days to a year
// keeps the bound an underestimate a delay can still pass.
func maxTriggerDelay(unit string) (int64, bool) {
	years := int64(9999 - time.Now().Year())

	switch unit {
	case "Days":
		return years * 365, true
	case "Hours":
		return years * 365 * 24, true
	}

	return 0, false
}

// wallClockInstant reads an unzoned date and time in the zone it is written
// in. It reports false for a zone Go cannot resolve - Octopus knows Windows
// zone identifiers that the Go time package does not - in which case no claim
// is made about the date having passed.
func wallClockInstant(wallClock string, timezone string) (time.Time, bool) {
	parsed, err := time.Parse(wallClockLayout, wallClock)
	if err != nil {
		return time.Time{}, false
	}

	location, err := time.LoadLocation(timezone)
	if err != nil {
		return time.Time{}, false
	}

	return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), parsed.Hour(), parsed.Minute(), parsed.Second(), parsed.Nanosecond(), location), true
}

// validateFeatureFlagCondition checks that a condition populates exactly the
// attributes its type reads.
func validateFeatureFlagCondition(condition featureFlagConditionRequest) error {
	required := featureFlagConditionAttributes(condition.Type)

	if _, ok := required["tenant_ids"]; ok && len(condition.TenantIDs) == 0 {
		return fmt.Errorf("with type %q must list at least one tenant in tenant_ids", condition.Type)
	}
	if _, ok := required["tags"]; ok && len(condition.Tags) == 0 {
		return fmt.Errorf("with type %q must list at least one tag in tags", condition.Type)
	}
	if _, ok := required["values"]; ok && len(condition.Values) == 0 {
		return fmt.Errorf("with type %q must list at least one value in values", condition.Type)
	}
	if _, ok := required["key"]; ok && condition.Key == "" {
		return fmt.Errorf("with type %q must name the evaluation-context attribute in key", condition.Type)
	}
	if _, ok := required["version"]; ok && condition.Version == "" {
		return fmt.Errorf("with type %q must supply a version", condition.Type)
	}
	if _, ok := required["percentage"]; ok && condition.Percentage == nil {
		return fmt.Errorf("with type %q must supply a percentage", condition.Type)
	}

	if len(condition.TenantIDs) > 0 && !required["tenant_ids"] {
		return fmt.Errorf("with type %q must not populate tenant_ids", condition.Type)
	}
	if len(condition.Tags) > 0 && !required["tags"] {
		return fmt.Errorf("with type %q must not populate tags", condition.Type)
	}
	if len(condition.Values) > 0 && !required["values"] {
		return fmt.Errorf("with type %q must not populate values", condition.Type)
	}
	if condition.Key != "" && !required["key"] {
		return fmt.Errorf("with type %q must not populate key", condition.Type)
	}
	if condition.Version != "" && !required["version"] {
		return fmt.Errorf("with type %q must not populate version", condition.Type)
	}
	if condition.Percentage != nil && !required["percentage"] {
		return fmt.Errorf("with type %q must not populate percentage", condition.Type)
	}

	return nil
}

// assignFeatureFlagPhaseIDs copies the phase identifiers held in state onto the
// phases of an update. Terraform cannot carry a computed identifier through a
// configured list, so a phase whose ID is unknown is matched to the state phase
// of the same name in the same environment; one that matches nothing is new and
// is created by Octopus.
func assignFeatureFlagPhaseIDs(ctx context.Context, environments []featureFlagEnvironmentRequest, stateEnvironments types.List, diags *diag.Diagnostics) {
	if stateEnvironments.IsNull() || stateEnvironments.IsUnknown() {
		return
	}

	var prior []schemas.FeatureFlagEnvironmentModel
	diags.Append(stateEnvironments.ElementsAs(ctx, &prior, false)...)
	if diags.HasError() {
		return
	}

	// Environment identifiers are keyed ignoring case: the state holds the
	// spelling the configuration last wrote and the update carries the one the
	// configuration writes now, which Octopus reads as the same environment.
	priorPhases := map[string][]schemas.FeatureFlagPhaseModel{}
	for _, environment := range prior {
		if environment.Phases.IsNull() || environment.Phases.IsUnknown() {
			continue
		}

		var phases []schemas.FeatureFlagPhaseModel
		diags.Append(environment.Phases.ElementsAs(ctx, &phases, false)...)
		if diags.HasError() {
			return
		}

		priorPhases[strings.ToLower(environment.EnvironmentID.ValueString())] = phases
	}

	for _, environment := range environments {
		available, ok := priorPhases[strings.ToLower(environment.DeploymentEnvironmentID)]
		if !ok {
			continue
		}

		claimed := make([]bool, len(available))

		for phaseIndex := range environment.Phases {
			phase := &environment.Phases[phaseIndex]
			if phase.ID != "" {
				continue
			}

			for priorIndex, priorPhase := range available {
				if claimed[priorIndex] ||
					priorPhase.Name.ValueString() != phase.Name ||
					priorPhase.ID.IsNull() ||
					priorPhase.ID.IsUnknown() {
					continue
				}

				phase.ID = priorPhase.ID.ValueString()
				claimed[priorIndex] = true
				break
			}
		}
	}
}

// convertFeatureFlagToModifyRequest restates a flag that Octopus just created
// as an update request. The create endpoint has no DefaultIsEnabled property,
// so the flag answers with it disabled and the caller supplies the value the
// configuration asked for.
func convertFeatureFlagToModifyRequest(flag *featureFlag, defaultIsEnabled bool) *modifyFeatureFlagRequest {
	environments := make([]featureFlagEnvironmentRequest, 0, len(flag.Environments))

	for _, environment := range flag.Environments {
		phases := make([]featureFlagPhaseRequest, 0, len(environment.Phases))

		for _, phase := range environment.Phases {
			phases = append(phases, featureFlagPhaseRequest{
				ID:        phase.ID,
				Name:      phase.Name,
				IsEnabled: phase.IsEnabled,
				Rules:     convertFeatureFlagRules(phase.Rules),
				Triggers:  convertFeatureFlagTriggers(phase.Triggers),
			})
		}

		environments = append(environments, featureFlagEnvironmentRequest{
			DeploymentEnvironmentID: environment.DeploymentEnvironmentID,
			IsEnabled:               environment.IsEnabled,
			Phases:                  phases,
		})
	}

	request := &modifyFeatureFlagRequest{
		Name:             flag.Name,
		Slug:             flag.Slug,
		Description:      flag.Description,
		DefaultIsEnabled: defaultIsEnabled,
		Environments:     environments,
		Tags:             flag.Tags,
	}

	if flag.RolloutGroupID != nil {
		request.RolloutGroupID = *flag.RolloutGroupID
	}

	return request
}

func convertFeatureFlagRules(rules []featureFlagRule) []featureFlagRuleRequest {
	converted := make([]featureFlagRuleRequest, 0, len(rules))

	for _, rule := range rules {
		conditions := make([]featureFlagConditionRequest, 0, len(rule.Conditions))

		for _, condition := range rule.Conditions {
			conditions = append(conditions, featureFlagConditionRequest{
				Type:       condition.Type,
				TenantIDs:  condition.TenantIDs,
				Tags:       condition.Tags,
				Key:        condition.Key,
				Values:     condition.Values,
				Version:    condition.Version,
				Percentage: condition.Percentage,
			})
		}

		converted = append(converted, featureFlagRuleRequest{Name: rule.Name, Conditions: conditions})
	}

	return converted
}

func convertFeatureFlagTriggers(triggers []featureFlagTrigger) []featureFlagTriggerRequest {
	converted := make([]featureFlagTriggerRequest, 0, len(triggers))

	for _, trigger := range triggers {
		converted = append(converted, featureFlagTriggerRequest{
			Type:     trigger.Type,
			EnableAt: trigger.EnableAt,
			Timezone: trigger.Timezone,
			Unit:     trigger.Unit,
			Value:    trigger.Value,
		})
	}

	return converted
}

// expandFeatureFlagStrings unwraps one of the collections Octopus keeps in a
// table of its own. An attribute the configuration left out expands to nil so
// the request leaves the property out, which is how a condition spells the
// attributes its type does not read.
func expandFeatureFlagStrings(values types.Set) []string {
	if values.IsNull() || values.IsUnknown() {
		return nil
	}

	expanded := make([]string, 0, len(values.Elements()))
	for _, value := range values.Elements() {
		if str, ok := value.(types.String); ok {
			expanded = append(expanded, str.ValueString())
		}
	}

	return expanded
}

func expandFeatureFlagConditions(ctx context.Context, conditions types.List, diags *diag.Diagnostics) []featureFlagConditionRequest {
	if conditions.IsNull() || conditions.IsUnknown() {
		return []featureFlagConditionRequest{}
	}

	var elements []schemas.FeatureFlagConditionModel
	diags.Append(conditions.ElementsAs(ctx, &elements, false)...)
	if diags.HasError() {
		return nil
	}

	expanded := make([]featureFlagConditionRequest, 0, len(elements))
	for _, element := range elements {
		request := featureFlagConditionRequest{
			Type:      element.Type.ValueString(),
			TenantIDs: expandFeatureFlagStrings(element.TenantIDs),
			Tags:      expandFeatureFlagStrings(element.Tags),
			Values:    expandFeatureFlagStrings(element.Values),
		}

		if !element.Key.IsNull() && !element.Key.IsUnknown() {
			request.Key = element.Key.ValueString()
		}
		if !element.Version.IsNull() && !element.Version.IsUnknown() {
			request.Version = element.Version.ValueString()
		}
		if !element.Percentage.IsNull() && !element.Percentage.IsUnknown() {
			percentage := element.Percentage.ValueInt64()
			request.Percentage = &percentage
		}

		expanded = append(expanded, request)
	}

	return expanded
}

func expandFeatureFlagRules(ctx context.Context, rules types.List, diags *diag.Diagnostics) []featureFlagRuleRequest {
	if rules.IsNull() || rules.IsUnknown() {
		return []featureFlagRuleRequest{}
	}

	var elements []schemas.FeatureFlagRuleModel
	diags.Append(rules.ElementsAs(ctx, &elements, false)...)
	if diags.HasError() {
		return nil
	}

	expanded := make([]featureFlagRuleRequest, 0, len(elements))
	for _, element := range elements {
		conditions := expandFeatureFlagConditions(ctx, element.Conditions, diags)
		if diags.HasError() {
			return nil
		}

		expanded = append(expanded, featureFlagRuleRequest{Name: element.Name.ValueString(), Conditions: conditions})
	}

	return expanded
}

func expandFeatureFlagTriggers(ctx context.Context, triggers types.List, diags *diag.Diagnostics) []featureFlagTriggerRequest {
	if triggers.IsNull() || triggers.IsUnknown() {
		return []featureFlagTriggerRequest{}
	}

	var elements []schemas.FeatureFlagTriggerModel
	diags.Append(triggers.ElementsAs(ctx, &elements, false)...)
	if diags.HasError() {
		return nil
	}

	expanded := make([]featureFlagTriggerRequest, 0, len(elements))
	for _, element := range elements {
		request := featureFlagTriggerRequest{Type: element.Type.ValueString()}

		if !element.EnableAt.IsNull() && !element.EnableAt.IsUnknown() {
			request.EnableAt = element.EnableAt.ValueString()
		}
		if !element.Timezone.IsNull() && !element.Timezone.IsUnknown() {
			request.Timezone = element.Timezone.ValueString()
		}
		if !element.Unit.IsNull() && !element.Unit.IsUnknown() {
			request.Unit = element.Unit.ValueString()
		}
		if !element.Value.IsNull() && !element.Value.IsUnknown() {
			value := element.Value.ValueInt64()
			request.Value = &value
		}

		expanded = append(expanded, request)
	}

	return expanded
}

// expandFeatureFlagPhases builds the phases of a request. sendPhaseIDs is false
// for a create, where Octopus has not assigned identifiers yet.
func expandFeatureFlagPhases(ctx context.Context, phases types.List, sendPhaseIDs bool, diags *diag.Diagnostics) []featureFlagPhaseRequest {
	if phases.IsNull() || phases.IsUnknown() {
		return []featureFlagPhaseRequest{}
	}

	var elements []schemas.FeatureFlagPhaseModel
	diags.Append(phases.ElementsAs(ctx, &elements, false)...)
	if diags.HasError() {
		return nil
	}

	expanded := make([]featureFlagPhaseRequest, 0, len(elements))
	for _, element := range elements {
		rules := expandFeatureFlagRules(ctx, element.Rules, diags)
		if diags.HasError() {
			return nil
		}

		triggers := expandFeatureFlagTriggers(ctx, element.Triggers, diags)
		if diags.HasError() {
			return nil
		}

		request := featureFlagPhaseRequest{
			Name:      element.Name.ValueString(),
			IsEnabled: element.IsEnabled.ValueBool(),
			Rules:     rules,
			Triggers:  triggers,
		}

		if sendPhaseIDs && !element.ID.IsNull() && !element.ID.IsUnknown() {
			request.ID = element.ID.ValueString()
		}

		expanded = append(expanded, request)
	}

	return expanded
}

func expandFeatureFlagEnvironments(ctx context.Context, environments types.List, sendPhaseIDs bool, diags *diag.Diagnostics) []featureFlagEnvironmentRequest {
	if environments.IsNull() || environments.IsUnknown() {
		return []featureFlagEnvironmentRequest{}
	}

	var elements []schemas.FeatureFlagEnvironmentModel
	diags.Append(environments.ElementsAs(ctx, &elements, false)...)
	if diags.HasError() {
		return nil
	}

	expanded := make([]featureFlagEnvironmentRequest, 0, len(elements))
	for _, element := range elements {
		phases := expandFeatureFlagPhases(ctx, element.Phases, sendPhaseIDs, diags)
		if diags.HasError() {
			return nil
		}

		expanded = append(expanded, featureFlagEnvironmentRequest{
			DeploymentEnvironmentID: element.EnvironmentID.ValueString(),
			IsEnabled:               element.IsEnabled.ValueBool(),
			Phases:                  phases,
		})
	}

	return expanded
}

func expandFeatureFlagForCreate(ctx context.Context, model *schemas.FeatureFlagResourceModel) (*createFeatureFlagRequest, diag.Diagnostics) {
	var diags diag.Diagnostics

	environments := expandFeatureFlagEnvironments(ctx, model.Environments, false, &diags)
	if diags.HasError() {
		return nil, diags
	}

	request := &createFeatureFlagRequest{
		Name:         model.Name.ValueString(),
		Description:  model.Description.ValueString(),
		Environments: environments,
		Tags:         expandFeatureFlagStrings(model.Tags),
	}

	if !model.Slug.IsNull() && !model.Slug.IsUnknown() {
		request.Slug = model.Slug.ValueString()
	}
	if !model.RolloutGroupID.IsNull() && !model.RolloutGroupID.IsUnknown() {
		request.RolloutGroupID = model.RolloutGroupID.ValueString()
	}

	return request, diags
}

func expandFeatureFlagForModify(ctx context.Context, model *schemas.FeatureFlagResourceModel) (*modifyFeatureFlagRequest, diag.Diagnostics) {
	var diags diag.Diagnostics

	environments := expandFeatureFlagEnvironments(ctx, model.Environments, true, &diags)
	if diags.HasError() {
		return nil, diags
	}

	request := &modifyFeatureFlagRequest{
		Name:             model.Name.ValueString(),
		Description:      model.Description.ValueString(),
		DefaultIsEnabled: model.DefaultIsEnabled.ValueBool(),
		Environments:     environments,
		Tags:             expandFeatureFlagStrings(model.Tags),
		Slug:             model.Slug.ValueString(),
	}

	if !model.RolloutGroupID.IsNull() && !model.RolloutGroupID.IsUnknown() {
		request.RolloutGroupID = model.RolloutGroupID.ValueString()
	}

	return request, diags
}

// orderFlagEnvironments puts the environments of a flag read from the API into
// the order the configuration lists them. Octopus answers the environments of a
// flag sorted by deployment environment identifier regardless of the order they
// were sent in, which would move elements of an ordered list between the plan
// and the applied state, and would line each environment up with the wrong
// configured environment when triggers are restated.
func orderFlagEnvironments(ctx context.Context, flag *featureFlag, environments types.List, diags *diag.Diagnostics) {
	if environments.IsNull() || environments.IsUnknown() {
		return
	}

	var configured []schemas.FeatureFlagEnvironmentModel
	diags.Append(environments.ElementsAs(ctx, &configured, false)...)
	if diags.HasError() {
		return
	}

	environmentIDs := make([]string, 0, len(configured))
	for _, environment := range configured {
		environmentIDs = append(environmentIDs, environment.EnvironmentID.ValueString())
	}

	flag.Environments = orderFeatureFlagEnvironments(flag.Environments, environmentIDs)
}

// orderFeatureFlagEnvironments returns the environments in the order their
// identifiers appear in environmentIDs, keeping any environment Octopus
// returned that was not configured after those that were. The comparison
// ignores case: Octopus answers its own capitalisation of an environment
// identifier, and a configured identifier written in another case still names
// the same environment.
func orderFeatureFlagEnvironments(environments []featureFlagEnvironment, environmentIDs []string) []featureFlagEnvironment {
	unplaced := make([]featureFlagEnvironment, len(environments))
	copy(unplaced, environments)

	if len(environmentIDs) == 0 {
		return environments
	}

	ordered := make([]featureFlagEnvironment, 0, len(environments))
	for _, environmentID := range environmentIDs {
		for index, environment := range unplaced {
			if strings.EqualFold(environment.DeploymentEnvironmentID, environmentID) {
				ordered = append(ordered, environment)
				unplaced = append(unplaced[:index], unplaced[index+1:]...)
				break
			}
		}
	}

	return append(ordered, unplaced...)
}

// retainConfiguredTriggerValues restates the wall-clock time and time zone that
// the configuration used. Octopus answers an absolute-date trigger padded to
// milliseconds - "2027-06-01T09:30:00" comes back as
// "2027-06-01T09:30:00.000" - and rewrites a time zone name to one of its own
// identifiers, for example Australia/Sydney to AUS Eastern Standard Time.
// Storing either response would leave every plan holding a change, so the
// values the author wrote are kept instead; Octopus and Terraform read them as
// the same instant.
//
// The flag is ordered to match the configuration first, so configuration and
// response lists line up positionally.
func retainConfiguredTriggerValues(ctx context.Context, flag *featureFlag, environments types.List, diags *diag.Diagnostics) {
	if environments.IsNull() || environments.IsUnknown() {
		return
	}

	var configuredEnvironments []schemas.FeatureFlagEnvironmentModel
	diags.Append(environments.ElementsAs(ctx, &configuredEnvironments, false)...)
	if diags.HasError() {
		return
	}

	for environmentIndex := range flag.Environments {
		if environmentIndex >= len(configuredEnvironments) {
			return
		}

		configuredPhases := configuredEnvironments[environmentIndex].Phases
		if configuredPhases.IsNull() || configuredPhases.IsUnknown() {
			continue
		}

		var phases []schemas.FeatureFlagPhaseModel
		diags.Append(configuredPhases.ElementsAs(ctx, &phases, false)...)
		if diags.HasError() {
			return
		}

		for phaseIndex := range flag.Environments[environmentIndex].Phases {
			if phaseIndex >= len(phases) {
				continue
			}

			configuredTriggers := phases[phaseIndex].Triggers
			if configuredTriggers.IsNull() || configuredTriggers.IsUnknown() {
				continue
			}

			var triggers []schemas.FeatureFlagTriggerModel
			diags.Append(configuredTriggers.ElementsAs(ctx, &triggers, false)...)
			if diags.HasError() {
				return
			}

			for triggerIndex := range flag.Environments[environmentIndex].Phases[phaseIndex].Triggers {
				trigger := &flag.Environments[environmentIndex].Phases[phaseIndex].Triggers[triggerIndex]
				if triggerIndex >= len(triggers) {
					continue
				}

				if !triggers[triggerIndex].EnableAt.IsNull() && !triggers[triggerIndex].EnableAt.IsUnknown() &&
					sameWallClockTime(triggers[triggerIndex].EnableAt.ValueString(), trigger.EnableAt) {
					trigger.EnableAt = triggers[triggerIndex].EnableAt.ValueString()
				}
				if !triggers[triggerIndex].Timezone.IsNull() && !triggers[triggerIndex].Timezone.IsUnknown() {
					trigger.Timezone = triggers[triggerIndex].Timezone.ValueString()
				}
			}
		}
	}
}

// wallClockLayout parses an unzoned date and time with or without fractional
// seconds.
const wallClockLayout = "2006-01-02T15:04:05.999"

// sameWallClockTime reports whether two spellings of a wall-clock date and time
// denote the same instant.
func sameWallClockTime(configured string, stored string) bool {
	left, err := time.Parse(wallClockLayout, configured)
	if err != nil {
		return false
	}

	right, err := time.Parse(wallClockLayout, stored)
	if err != nil {
		return false
	}

	return left.Equal(right)
}

// keepConfiguredIDCasing restates the spelling the configuration used for the
// identifiers Octopus resolves case-insensitively: a project addressed as
// "projects-5196" is answered as "Projects-5196", and an environment, tenant or
// tag written in another case comes back in Octopus's own. The plan holds what
// the author wrote, so storing the answer would end every apply with an
// inconsistent result and leave the next plan holding a change that cannot be
// made. A value that differs beyond its case is left alone, because the
// configuration and the server then disagree about which entity is meant.
//
// The flag is ordered to match the configuration first, and phases, rules and
// conditions come back in the order they were written, so configuration and
// response line up positionally. Every set is only restated when it holds the
// same values as the configuration ignoring case, which also keeps a
// misaligned position from being read as a case difference.
func keepConfiguredIDCasing(ctx context.Context, flag *featureFlag, configured *schemas.FeatureFlagResourceModel, diags *diag.Diagnostics) {
	if !configured.ProjectID.IsNull() && !configured.ProjectID.IsUnknown() && strings.EqualFold(flag.ProjectID, configured.ProjectID.ValueString()) {
		flag.ProjectID = configured.ProjectID.ValueString()
	}

	if !configured.SpaceID.IsNull() && !configured.SpaceID.IsUnknown() && strings.EqualFold(flag.SpaceID, configured.SpaceID.ValueString()) {
		flag.SpaceID = configured.SpaceID.ValueString()
	}

	if configured.Environments.IsNull() || configured.Environments.IsUnknown() {
		return
	}

	var configuredEnvironments []schemas.FeatureFlagEnvironmentModel
	diags.Append(configured.Environments.ElementsAs(ctx, &configuredEnvironments, false)...)
	if diags.HasError() {
		return
	}

	for environmentIndex := range flag.Environments {
		if environmentIndex >= len(configuredEnvironments) {
			return
		}

		environment := &flag.Environments[environmentIndex]
		configuredEnvironment := configuredEnvironments[environmentIndex]

		if !configuredEnvironment.EnvironmentID.IsNull() && !configuredEnvironment.EnvironmentID.IsUnknown() &&
			strings.EqualFold(environment.DeploymentEnvironmentID, configuredEnvironment.EnvironmentID.ValueString()) {
			environment.DeploymentEnvironmentID = configuredEnvironment.EnvironmentID.ValueString()
		}

		if configuredEnvironment.Phases.IsNull() || configuredEnvironment.Phases.IsUnknown() {
			continue
		}

		var configuredPhases []schemas.FeatureFlagPhaseModel
		diags.Append(configuredEnvironment.Phases.ElementsAs(ctx, &configuredPhases, false)...)
		if diags.HasError() {
			return
		}

		for phaseIndex := range environment.Phases {
			if phaseIndex >= len(configuredPhases) {
				break
			}

			phase := &environment.Phases[phaseIndex]
			configuredPhase := configuredPhases[phaseIndex]

			if configuredPhase.Rules.IsNull() || configuredPhase.Rules.IsUnknown() {
				continue
			}

			var configuredRules []schemas.FeatureFlagRuleModel
			diags.Append(configuredPhase.Rules.ElementsAs(ctx, &configuredRules, false)...)
			if diags.HasError() {
				return
			}

			for ruleIndex := range phase.Rules {
				if ruleIndex >= len(configuredRules) {
					break
				}

				rule := &phase.Rules[ruleIndex]
				configuredRule := configuredRules[ruleIndex]

				if configuredRule.Conditions.IsNull() || configuredRule.Conditions.IsUnknown() {
					continue
				}

				var configuredConditions []schemas.FeatureFlagConditionModel
				diags.Append(configuredRule.Conditions.ElementsAs(ctx, &configuredConditions, false)...)
				if diags.HasError() {
					return
				}

				for conditionIndex := range rule.Conditions {
					if conditionIndex >= len(configuredConditions) {
						break
					}

					condition := &rule.Conditions[conditionIndex]
					configuredCondition := configuredConditions[conditionIndex]
					keepSetCasing(&condition.TenantIDs, configuredCondition.TenantIDs)
					keepSetCasing(&condition.Tags, configuredCondition.Tags)
				}
			}
		}
	}

	keepSetCasing(&flag.Tags, configured.Tags)
}

// keepSetCasing restates the values of target with the spellings the
// configuration used, where the configuration holds the same values ignoring
// case. Anything else - a different membership, a repeated value that differs
// only in case, a set the configuration left out - leaves the server's answer
// alone.
func keepSetCasing(target *[]string, configured types.Set) {
	configuredValues := util.ExpandStringSet(configured)
	if len(configuredValues) != len(*target) {
		return
	}

	byLower := make(map[string]string, len(configuredValues))
	for _, value := range configuredValues {
		lower := strings.ToLower(value)
		if _, repeated := byLower[lower]; repeated {
			return
		}
		byLower[lower] = value
	}

	kept := make([]string, 0, len(*target))
	for _, value := range *target {
		replacement, ok := byLower[strings.ToLower(value)]
		if !ok {
			return
		}
		kept = append(kept, replacement)
	}

	*target = kept
}

// featureFlagObjectTypes names the object type of each nested collection of a
// flag. The resource and the data source differ only in the collections Octopus
// keeps in tables of its own: the resource models them as sets because Octopus
// answers them in an order of its own, while the data source has no
// configuration to disagree with and keeps them as lists.
type featureFlagObjectTypes struct {
	condition   map[string]attr.Type
	rule        map[string]attr.Type
	phase       map[string]attr.Type
	environment map[string]attr.Type

	// setMembers marks the shape in which the collections inside a condition are
	// sets, which is how their values have to be built.
	setMembers bool
}

func resourceFeatureFlagObjectTypes() featureFlagObjectTypes {
	return featureFlagObjectTypes{
		condition:   schemas.FeatureFlagResourceConditionObjectType(),
		rule:        schemas.FeatureFlagResourceRuleObjectType(),
		phase:       schemas.FeatureFlagResourcePhaseObjectType(),
		environment: schemas.FeatureFlagResourceEnvironmentObjectType(),
		setMembers:  true,
	}
}

func dataSourceFeatureFlagObjectTypes() featureFlagObjectTypes {
	return featureFlagObjectTypes{
		condition:   schemas.FeatureFlagConditionObjectType(),
		rule:        schemas.FeatureFlagRuleObjectType(),
		phase:       schemas.FeatureFlagPhaseObjectType(),
		environment: schemas.FeatureFlagEnvironmentObjectType(),
	}
}

// optionalStrings answers one of the collections Octopus may leave out. It stays
// null when the server omitted it, which is what the configuration of an
// optional attribute holds when it does not set one, and takes the shape - list
// or set - of the schema being filled.
func (o featureFlagObjectTypes) optionalStrings(values []string) attr.Value {
	if len(values) == 0 {
		if o.setMembers {
			return types.SetNull(types.StringType)
		}

		return types.ListNull(types.StringType)
	}

	if o.setMembers {
		return util.BuildStringSetOrEmpty(values)
	}

	return util.FlattenStringList(values)
}

func flattenFeatureFlagConditions(conditions []featureFlagCondition, objects featureFlagObjectTypes, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: objects.condition}
	elements := make([]attr.Value, 0, len(conditions))

	for _, condition := range conditions {
		value, valueDiags := types.ObjectValue(objects.condition, map[string]attr.Value{
			"type":       types.StringValue(condition.Type),
			"tenant_ids": objects.optionalStrings(condition.TenantIDs),
			"tags":       objects.optionalStrings(condition.Tags),
			"key":        flattenOptionalString(condition.Key),
			"values":     objects.optionalStrings(condition.Values),
			"version":    flattenOptionalString(condition.Version),
			"percentage": flattenOptionalInt64(condition.Percentage),
		})
		diags.Append(valueDiags...)
		if diags.HasError() {
			return types.ListNull(elementType)
		}

		elements = append(elements, value)
	}

	list, listDiags := types.ListValue(elementType, elements)
	diags.Append(listDiags...)

	return list
}

func flattenFeatureFlagRules(rules []featureFlagRule, objects featureFlagObjectTypes, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: objects.rule}
	elements := make([]attr.Value, 0, len(rules))

	for _, rule := range rules {
		conditions := flattenFeatureFlagConditions(rule.Conditions, objects, diags)
		if diags.HasError() {
			return types.ListNull(elementType)
		}

		value, valueDiags := types.ObjectValue(objects.rule, map[string]attr.Value{
			"name":       types.StringValue(rule.Name),
			"conditions": conditions,
		})
		diags.Append(valueDiags...)
		if valueDiags.HasError() {
			return types.ListNull(elementType)
		}

		elements = append(elements, value)
	}

	list, listDiags := types.ListValue(elementType, elements)
	diags.Append(listDiags...)

	return list
}

func flattenFeatureFlagTriggers(triggers []featureFlagTrigger, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: schemas.FeatureFlagTriggerObjectType()}
	elements := make([]attr.Value, 0, len(triggers))

	for _, trigger := range triggers {
		value, valueDiags := types.ObjectValue(schemas.FeatureFlagTriggerObjectType(), map[string]attr.Value{
			"type":      types.StringValue(trigger.Type),
			"enable_at": flattenOptionalString(trigger.EnableAt),
			"timezone":  flattenOptionalString(trigger.Timezone),
			"unit":      flattenOptionalString(trigger.Unit),
			"value":     flattenOptionalInt64(trigger.Value),
		})
		diags.Append(valueDiags...)
		if valueDiags.HasError() {
			return types.ListNull(elementType)
		}

		elements = append(elements, value)
	}

	list, listDiags := types.ListValue(elementType, elements)
	diags.Append(listDiags...)

	return list
}

func flattenFeatureFlagPhases(phases []featureFlagPhase, objects featureFlagObjectTypes, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: objects.phase}
	elements := make([]attr.Value, 0, len(phases))

	for _, phase := range phases {
		rules := flattenFeatureFlagRules(phase.Rules, objects, diags)
		if diags.HasError() {
			return types.ListNull(elementType)
		}

		triggers := flattenFeatureFlagTriggers(phase.Triggers, diags)
		if diags.HasError() {
			return types.ListNull(elementType)
		}

		value, valueDiags := types.ObjectValue(objects.phase, map[string]attr.Value{
			"id":         types.StringValue(phase.ID),
			"name":       types.StringValue(phase.Name),
			"is_enabled": types.BoolValue(phase.IsEnabled),
			"enabled_at": flattenOptionalString(phase.EnabledAt),
			"due_at":     flattenOptionalString(phase.DueAt),
			"rules":      rules,
			"triggers":   triggers,
		})
		diags.Append(valueDiags...)
		if valueDiags.HasError() {
			return types.ListNull(elementType)
		}

		elements = append(elements, value)
	}

	list, listDiags := types.ListValue(elementType, elements)
	diags.Append(listDiags...)

	return list
}

func flattenFeatureFlagEnvironments(environments []featureFlagEnvironment, objects featureFlagObjectTypes, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: objects.environment}
	elements := make([]attr.Value, 0, len(environments))

	for _, environment := range environments {
		phases := flattenFeatureFlagPhases(environment.Phases, objects, diags)
		if diags.HasError() {
			return types.ListNull(elementType)
		}

		value, valueDiags := types.ObjectValue(objects.environment, map[string]attr.Value{
			"environment_id": types.StringValue(environment.DeploymentEnvironmentID),
			"is_enabled":     types.BoolValue(environment.IsEnabled),
			"phases":         phases,
		})
		diags.Append(valueDiags...)
		if valueDiags.HasError() {
			return types.ListNull(elementType)
		}

		elements = append(elements, value)
	}

	list, listDiags := types.ListValue(elementType, elements)
	diags.Append(listDiags...)

	return list
}

// flattenOptionalString and flattenOptionalStringList keep an attribute that
// Octopus omits null in state, which is what the configuration of an optional
// attribute holds when it does not set one.
func flattenOptionalString(value string) types.String {
	if value == "" {
		return types.StringNull()
	}

	return types.StringValue(value)
}

func flattenOptionalStringList(values []string) types.List {
	if len(values) == 0 {
		return types.ListNull(types.StringType)
	}

	return util.FlattenStringList(values)
}

// flattenOptionalStringSet is the set shaped counterpart of
// flattenOptionalStringList, used by the resource's own tags.
func flattenOptionalStringSet(values []string) types.Set {
	if len(values) == 0 {
		return types.SetNull(types.StringType)
	}

	return util.BuildStringSetOrEmpty(values)
}

func flattenOptionalInt64(value *int64) types.Int64 {
	if value == nil {
		return types.Int64Null()
	}

	return types.Int64Value(*value)
}

// flattenFeatureFlag copies a flag read from the API into a Terraform model.
// Every attribute is written from the response so that the values Octopus
// derives - the slug, the phase identifiers and the phase schedule - are the
// ones stored in state.
func flattenFeatureFlag(flag *featureFlag, model *schemas.FeatureFlagResourceModel, diags *diag.Diagnostics) {
	model.ID = types.StringValue(flag.ID)
	model.SpaceID = types.StringValue(flag.SpaceID)
	model.ProjectID = types.StringValue(flag.ProjectID)
	model.Name = types.StringValue(flag.Name)
	model.Slug = types.StringValue(flag.Slug)
	model.Description = types.StringValue(flag.Description)
	model.DefaultIsEnabled = types.BoolValue(flag.DefaultIsEnabled)
	model.Created = types.StringValue(flag.Created)
	// A flag with no tags answers with an empty list, which has to be stored as
	// null when the configuration does not set any, otherwise the applied state
	// would not match the planned null.
	// Not null for a flag without tags, because the configuration can name an empty set
	model.Tags = util.FlattenStringSet(append([]string{}, flag.Tags...), types.SetValueMust(types.StringType, nil))

	if flag.RolloutGroupID == nil {
		model.RolloutGroupID = types.StringNull()
	} else {
		model.RolloutGroupID = types.StringValue(*flag.RolloutGroupID)
	}

	model.Environments = flattenFeatureFlagEnvironments(flag.Environments, resourceFeatureFlagObjectTypes(), diags)
}

func flattenFeatureFlagForDataSource(flag *featureFlag) (attr.Value, diag.Diagnostics) {
	var diags diag.Diagnostics

	environments := flattenFeatureFlagEnvironments(flag.Environments, dataSourceFeatureFlagObjectTypes(), &diags)
	if diags.HasError() {
		return nil, diags
	}

	rolloutGroupID := types.StringNull()
	if flag.RolloutGroupID != nil {
		rolloutGroupID = types.StringValue(*flag.RolloutGroupID)
	}

	value, valueDiags := types.ObjectValue(schemas.FeatureFlagObjectType(), map[string]attr.Value{
		"id":                 types.StringValue(flag.ID),
		"created":            types.StringValue(flag.Created),
		"default_is_enabled": types.BoolValue(flag.DefaultIsEnabled),
		"description":        types.StringValue(flag.Description),
		"environments":       environments,
		"name":               types.StringValue(flag.Name),
		"project_id":         types.StringValue(flag.ProjectID),
		"rollout_group_id":   rolloutGroupID,
		"slug":               types.StringValue(flag.Slug),
		"space_id":           types.StringValue(flag.SpaceID),
		"tags":               flattenOptionalStringList(flag.Tags),
	})
	diags.Append(valueDiags...)

	return value, diags
}
