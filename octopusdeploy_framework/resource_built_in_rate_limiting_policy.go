package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/ratelimitingpolicies"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type builtInRateLimitingPolicyResource struct {
	*Config
}

func NewBuiltInRateLimitingPolicyResource() resource.Resource {
	return &builtInRateLimitingPolicyResource{}
}

var _ resource.ResourceWithImportState = &builtInRateLimitingPolicyResource{}
var _ resource.ResourceWithModifyPlan = &builtInRateLimitingPolicyResource{}
var _ resource.ResourceWithValidateConfig = &builtInRateLimitingPolicyResource{}

// Octopus refuses the second of two overlapping writes to one policy, also when both hold the same settings.
var builtInRateLimitingPolicyLock sync.Mutex

// The three built-in policies have no persisted slugs yet, so we address them by these hardcoded pseudo-slugs. If/when
// real, persisted slugs are introduced this will no longer be necessary.
var builtInPolicySlugs = []string{"anon", "user", "agent"}

func scopeFromBuiltInSlug(slug string) (ratelimitingpolicies.RateLimitingPolicyScopeType, bool) {
	switch slug {
	case "anon":
		return ratelimitingpolicies.Unauthenticated, true
	case "user":
		return ratelimitingpolicies.AuthenticatedHuman, true
	case "agent":
		return ratelimitingpolicies.AuthenticatedAgent, true
	default:
		return 0, false
	}
}

func (r *builtInRateLimitingPolicyResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("built_in_rate_limiting_policy")
}

func (r *builtInRateLimitingPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.BuiltInRateLimitingPolicySchema{}.GetResourceSchema()
}

func (r *builtInRateLimitingPolicyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)

	if r.Config != nil {
		resp.Diagnostics.Append(r.Config.EnsureResourceCompatibilityByVersion("built_in_rate_limiting_policy", "2026.3")...)
	}
}

// rateLimitingPolicyDocument reads the scope as text. The client library refuses the whole list when it holds a policy with
// a scope that it does not know, and then every plan and destroy fails.
type rateLimitingPolicyDocument struct {
	ID                string `json:"Id"`
	IsBuiltIn         bool   `json:"IsBuiltIn"`
	Name              string `json:"Name"`
	IsEnabled         bool   `json:"IsEnabled"`
	ScopeType         string `json:"ScopeType"`
	RequestsPerMinute int64  `json:"RequestsPerMinute"`
	BurstLimit        int64  `json:"BurstLimit"`
	AuditMode         bool   `json:"AuditMode"`
}

// findPolicyBySlug resolves a pseudo-slug to its built-in policy by listing all policies and matching via the scope.
func (r *builtInRateLimitingPolicyResource) findPolicyBySlug(slug string) (*rateLimitingPolicyDocument, error) {
	scope, ok := scopeFromBuiltInSlug(slug)
	if !ok {
		return nil, fmt.Errorf("'%s' is not a known policy slug; valid values are: %v", slug, builtInPolicySlugs)
	}

	list, err := newclient.Get[resources.Resources[*rateLimitingPolicyDocument]](r.Client.HttpSession(), fmt.Sprintf("/api/ratelimitingpolicies?take=%d", math.MaxInt32))
	if err != nil {
		if errors.IsNotFound(err) {
			return nil, fmt.Errorf("%w\nOctopus answers this while its RateLimitingV2 feature is turned off. The policies still exist", err)
		}
		return nil, err
	}

	for _, policy := range list.Items {
		if policy != nil && policy.IsBuiltIn && strings.EqualFold(policy.ScopeType, scope.String()) {
			return policy, nil
		}
	}

	return nil, nil
}

// The client library keeps the time that a full burst takes to refill as a time.Duration. When that overflows, the
// library waits for centuries before its next request, so every later Terraform run and the Octopus CLI hang.
const maximumRefillMinutes = math.MaxInt64 / int64(time.Minute)

// A Terraform run for this resource alone sends about ten requests, and all of them count against the user policy.
const minimumUserRequestsPerMinute = 10

// rateLimitingPolicyProblem answers why the settings would lock out the callers of the policy, or "". Unknown values are
// checked again during the apply.
func rateLimitingPolicyProblem(data *schemas.BuiltInRateLimitingPolicyResourceModel) string {
	if data.IsEnabled.IsUnknown() || !data.IsEnabled.ValueBool() || data.RequestsPerMinute.IsUnknown() || data.RequestsPerMinute.IsNull() {
		return ""
	}
	rate := data.RequestsPerMinute.ValueInt64()
	// The limits are advertised in audit mode as well, and the client library follows them there too.
	if !data.BurstLimit.IsUnknown() && data.BurstLimit.ValueInt64()/maximumRefillMinutes >= rate {
		return fmt.Sprintf("A burst_limit of %d takes too long to refill at %d requests per minute. Terraform and the Octopus CLI cannot calculate with it and would hang on every later run. "+
			"Use a lower burst_limit, or set is_enabled to false to have no limit.", data.BurstLimit.ValueInt64(), rate)
	}
	if data.Slug.ValueString() == "user" && !data.AuditMode.IsUnknown() && !data.AuditMode.ValueBool() && rate < minimumUserRequestsPerMinute {
		return fmt.Sprintf("The user policy applies to the portal, to every API key and to Terraform itself. With %d requests per minute nobody can use Octopus, and Terraform can't undo the change in a reasonable time. "+
			"Use at least %d, or set audit_mode to true to only record the requests above the limit.", rate, minimumUserRequestsPerMinute)
	}
	return ""
}

// rateLimitingPolicyWarnings answers what is allowed, but probably not what the author expects.
func rateLimitingPolicyWarnings(data *schemas.BuiltInRateLimitingPolicyResourceModel) []string {
	warnings := []string{}
	if data.IsEnabled.IsUnknown() || data.AuditMode.IsUnknown() {
		return warnings
	}
	if !data.IsEnabled.ValueBool() {
		if data.AuditMode.ValueBool() {
			warnings = append(warnings, "audit_mode does nothing while is_enabled is false: Octopus does not evaluate a disabled policy, so it records nothing. Set is_enabled to true to observe the policy.")
		}
		return warnings
	}
	if data.AuditMode.ValueBool() || data.RequestsPerMinute.IsUnknown() || data.BurstLimit.IsUnknown() {
		return warnings
	}
	rate, burst := data.RequestsPerMinute.ValueInt64(), data.BurstLimit.ValueInt64()
	if rate < 60 || burst < 20 {
		switch data.Slug.ValueString() {
		case "anon":
			warnings = append(warnings, "The limits are low for the anon policy. Signing in counts against it, and all callers with the same address share one limit, "+
				"for example everybody behind a proxy that Octopus does not trust. Above the limit Octopus also refuses the correct password.")
		case "user":
			warnings = append(warnings, "The limits are low for the user policy. The portal, every API key and Terraform itself count against it, so they can become slow or fail.")
		}
	}
	// Octopus tells a refused client to wait until 10% of the burst is available. The client libraries give up above 30 seconds.
	if data.Slug.ValueString() != "anon" && burst > 5*rate {
		warnings = append(warnings, fmt.Sprintf("burst_limit is more than 5 times requests_per_minute. Octopus then tells a client above the limit to wait for about %d seconds. "+
			"Terraform and the Octopus clients wait for at most 30 seconds, so they fail with \"Rate limit exceeded\" instead of trying again.", burst*6/rate))
	}
	return warnings
}

// ValidateConfig also runs during the apply, so it checks values that were not known while planning.
func (r *builtInRateLimitingPolicyResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config schemas.BuiltInRateLimitingPolicyResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if problem := rateLimitingPolicyProblem(&config); problem != "" {
		resp.Diagnostics.AddError("Unusable Rate Limit", problem)
		return
	}
	for _, warning := range rateLimitingPolicyWarnings(&config) {
		resp.Diagnostics.AddWarning("Check The Rate Limiting Policy", warning)
	}
}

// ModifyPlan refuses two resources that give one policy different settings, and shows what an adoption replaces.
func (r *builtInRateLimitingPolicyResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.Config == nil || r.Client == nil || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state schemas.BuiltInRateLimitingPolicyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	adopts := req.State.Raw.IsNull()
	if !adopts {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		adopts = !plan.Slug.Equal(state.Slug)
	}
	if resp.Diagnostics.HasError() || plan.Slug.IsUnknown() {
		return
	}
	if err := r.claimPolicy(&plan); err != nil {
		resp.Diagnostics.AddError("Conflicting Rate Limiting Policy Settings", err.Error())
		return
	}
	if !adopts {
		return
	}
	// A failure here is reported by the write.
	current, err := r.findPolicyBySlug(plan.Slug.ValueString())
	if err != nil || current == nil {
		return
	}
	if replaced := replacedRateLimitingPolicySettings(current, &plan); len(replaced) > 0 {
		detail := fmt.Sprintf("The %s policy already has settings, and the apply replaces them: %s. A destroy does not bring them back.", plan.Slug.ValueString(), strings.Join(replaced, ", "))
		if current.IsEnabled && !current.AuditMode && (isKnownFalse(plan.IsEnabled) || plan.AuditMode.ValueBool()) {
			detail += " Octopus enforces this policy now, and will no longer refuse any request because of it."
		}
		resp.Diagnostics.AddWarning("Existing Rate Limiting Policy Settings Are Replaced", detail)
	}
}

func isKnownFalse(value types.Bool) bool {
	return !value.IsNull() && !value.IsUnknown() && !value.ValueBool()
}

// replacedRateLimitingPolicySettings describes the settings in Octopus that the plan changes.
func replacedRateLimitingPolicySettings(current *rateLimitingPolicyDocument, plan *schemas.BuiltInRateLimitingPolicyResourceModel) []string {
	replaced := []string{}
	if !plan.IsEnabled.IsUnknown() && plan.IsEnabled.ValueBool() != current.IsEnabled {
		replaced = append(replaced, fmt.Sprintf("is_enabled is %t", current.IsEnabled))
	}
	if !plan.RequestsPerMinute.IsUnknown() && plan.RequestsPerMinute.ValueInt64() != current.RequestsPerMinute {
		replaced = append(replaced, fmt.Sprintf("requests_per_minute is %d", current.RequestsPerMinute))
	}
	if !plan.BurstLimit.IsUnknown() && plan.BurstLimit.ValueInt64() != current.BurstLimit {
		replaced = append(replaced, fmt.Sprintf("burst_limit is %d", current.BurstLimit))
	}
	if !plan.AuditMode.IsUnknown() && plan.AuditMode.ValueBool() != current.AuditMode {
		replaced = append(replaced, fmt.Sprintf("audit_mode is %t", current.AuditMode))
	}
	return replaced
}

// rateLimitingPolicySettings are the settings that one resource gives a policy.
type rateLimitingPolicySettings struct {
	enabled, audit bool
	rate, burst    int64
}

// claimPolicy refuses two resources that give one policy different settings. They would otherwise undo each other in every
// apply. Settings that are not known yet are claimed when they are written.
func (r *builtInRateLimitingPolicyResource) claimPolicy(plan *schemas.BuiltInRateLimitingPolicyResourceModel) error {
	if plan.IsEnabled.IsUnknown() || plan.AuditMode.IsUnknown() || plan.RequestsPerMinute.IsUnknown() || plan.BurstLimit.IsUnknown() {
		return nil
	}
	settings := rateLimitingPolicySettings{plan.IsEnabled.ValueBool(), plan.AuditMode.ValueBool(), plan.RequestsPerMinute.ValueInt64(), plan.BurstLimit.ValueInt64()}
	if claimed, found := r.Config.rateLimitingPolicyClaims.LoadOrStore(plan.Slug.ValueString(), settings); found && claimed != settings {
		return fmt.Errorf("another resource gives the %s policy different settings. Octopus has one policy for each slug, so manage it with one resource", plan.Slug.ValueString())
	}
	return nil
}

// updateStateFromPolicy copies the server's view of a policy into the Terraform state model.
func updateStateFromPolicy(data *schemas.BuiltInRateLimitingPolicyResourceModel, policy *rateLimitingPolicyDocument) {
	data.ID = types.StringValue(policy.ID)
	data.Name = types.StringValue(policy.Name)
	data.ScopeType = types.StringValue(policy.ScopeType)
	data.IsEnabled = types.BoolValue(policy.IsEnabled)
	data.RequestsPerMinute = types.Int64Value(policy.RequestsPerMinute)
	data.BurstLimit = types.Int64Value(policy.BurstLimit)
	data.AuditMode = types.BoolValue(policy.AuditMode)
}

// Create resolves the pseudo-slug to a built-in policy and applies the desired settings via Modify, as creating new
// built-in rate limiting policies is not supported.
func (r *builtInRateLimitingPolicyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data schemas.BuiltInRateLimitingPolicyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.write(&data); err != nil {
		resp.Diagnostics.AddError("Failed to create rate limiting policy", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *builtInRateLimitingPolicyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data schemas.BuiltInRateLimitingPolicyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	policy, err := r.findPolicyBySlug(data.Slug.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read rate limiting policy", err.Error())
		return
	}
	if policy == nil {
		// If the policy no longer exists somehow, drop it from state
		resp.State.RemoveResource(ctx)
		return
	}

	updateStateFromPolicy(&data, policy)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *builtInRateLimitingPolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data schemas.BuiltInRateLimitingPolicyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.write(&data); err != nil {
		resp.Diagnostics.AddError("Failed to update rate limiting policy", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Delete cannot remove a built-in policy, so it only drops the resource from state and warns that the policy's
// last-applied settings remain on the server.
func (r *builtInRateLimitingPolicyResource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning(
		"Built-in rate limiting policy removed from state",
		"Built-in rate limiting policies cannot be deleted. The policy and its last-applied settings remain on the server.",
	)
}

// ImportState identifies a policy by slug (anon/user/agent).
func (r *builtInRateLimitingPolicyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if _, ok := scopeFromBuiltInSlug(req.ID); !ok {
		resp.Diagnostics.AddError("Incorrect Import Identifier", fmt.Sprintf("Expected the slug of the policy, which is anon, user or agent. Got: %q", req.ID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("slug"), req, resp)
}

// write gives the policy the planned settings, and puts what Octopus answers in data.
func (r *builtInRateLimitingPolicyResource) write(data *schemas.BuiltInRateLimitingPolicyResourceModel) error {
	if err := r.claimPolicy(data); err != nil {
		return err
	}
	builtInRateLimitingPolicyLock.Lock()
	defer builtInRateLimitingPolicyLock.Unlock()

	slug := data.Slug.ValueString()
	policy, err := r.findPolicyBySlug(slug)
	if err != nil {
		return err
	}
	if policy == nil {
		return fmt.Errorf("Octopus answered no built-in rate limiting policy for slug '%s'", slug)
	}

	scope, _ := scopeFromBuiltInSlug(slug)
	updated, err := ratelimitingpolicies.Modify(r.Client, ratelimitingpolicies.ModifyRateLimitingPolicyCommand{
		ID:                policy.ID,
		Name:              policy.Name,
		ScopeType:         scope,
		IsEnabled:         data.IsEnabled.ValueBool(),
		RequestsPerMinute: int(data.RequestsPerMinute.ValueInt64()),
		BurstLimit:        int(data.BurstLimit.ValueInt64()),
		AuditMode:         data.AuditMode.ValueBool(),
	})
	if err != nil {
		return err
	}

	// Terraform refuses a name that differs from the planned one, which an upgrade of Octopus after the plan could cause.
	plannedName := data.Name
	updateStateFromPolicy(data, &rateLimitingPolicyDocument{
		ID:                updated.ID,
		Name:              updated.Name,
		ScopeType:         updated.ScopeType.String(),
		IsEnabled:         updated.IsEnabled,
		RequestsPerMinute: int64(updated.RequestsPerMinute),
		BurstLimit:        int64(updated.BurstLimit),
		AuditMode:         updated.AuditMode,
	})
	if !plannedName.IsNull() && !plannedName.IsUnknown() {
		data.Name = plannedName
	}
	return nil
}
