package octopusdeploy_framework

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/ratelimitingpolicies"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

const rateLimitingPolicyAddress = "octopusdeploy_built_in_rate_limiting_policy.test"

// changeRateLimitingPolicy does what somebody does with the API.
func changeRateLimitingPolicy(scope ratelimitingpolicies.RateLimitingPolicyScopeType, change func(*ratelimitingpolicies.RateLimitingPolicy)) error {
	list, err := ratelimitingpolicies.List(octoClient, ratelimitingpolicies.ListRateLimitingPoliciesRequest{Take: 100})
	if err != nil {
		return err
	}
	for _, policy := range list.Items {
		if policy.ScopeType == scope {
			change(&policy)
			_, err = ratelimitingpolicies.Modify(octoClient, ratelimitingpolicies.ModifyRateLimitingPolicyCommand{
				ID: policy.ID, Name: policy.Name, ScopeType: policy.ScopeType, IsEnabled: policy.IsEnabled,
				RequestsPerMinute: policy.RequestsPerMinute, BurstLimit: policy.BurstLimit, AuditMode: policy.AuditMode,
			})
		}
	}
	return err
}

// restoreRateLimitingPolicies puts the policies back after the test. They belong to the whole server, and a destroy
// leaves them as they are.
func restoreRateLimitingPolicies(t *testing.T) {
	t.Helper()
	if octoClient == nil {
		return
	}
	before, err := ratelimitingpolicies.List(octoClient, ratelimitingpolicies.ListRateLimitingPoliciesRequest{Take: 100})
	require.NoError(t, err)
	t.Cleanup(func() {
		for _, policy := range before.Items {
			if err := changeRateLimitingPolicy(policy.ScopeType, func(current *ratelimitingpolicies.RateLimitingPolicy) { *current = policy }); err != nil {
				t.Errorf("could not restore %s: %v", policy.Name, err)
			}
		}
	})
}

func rateLimitingPolicyTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	restoreRateLimitingPolicies(t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func TestAccBuiltInRateLimitingPolicyRefusesLimitsThatLockOutTheClient(t *testing.T) {
	steps := []resource.TestStep{}
	for _, test := range []struct {
		slug        string
		rate, burst int
		want        string
	}{
		{"agent", math.MaxInt32 + 1, 200, `between\s+1\s+and\s+2147483647`},
		{"agent", 100, math.MaxInt32 + 1, `between\s+1\s+and\s+2147483647`},
		{"agent", 13, math.MaxInt32, `too\s+long\s+to\s+refill`},
		{"user", 1, 1, `applies\s+to\s+the\s+portal`},
		{"user", 9, 200, `applies\s+to\s+the\s+portal`},
	} {
		steps = append(steps, resource.TestStep{Config: builtInRateLimitingPolicyConfig("test", test.slug, true, test.rate, test.burst, false), PlanOnly: true, ExpectError: regexp.MustCompile(test.want)})
	}
	// The last configuration is used to destroy.
	rateLimitingPolicyTest(t, append(steps, resource.TestStep{Config: builtInRateLimitingPolicyConfig("test", "agent", true, 14, math.MaxInt32, false)})...)
}

// A limit that is only known during the apply must not reach Octopus either.
func TestAccBuiltInRateLimitingPolicyRefusesAnUnknownLimitDuringTheApply(t *testing.T) {
	config := func(rate string) string {
		return `resource "terraform_data" "rate" { input = ` + rate + ` }
` + strings.Replace(builtInRateLimitingPolicyConfig("test", "agent", true, 7777, math.MaxInt32, false), "7777", "terraform_data.rate.output", 1)
	}
	rateLimitingPolicyTest(t,
		resource.TestStep{Config: config("2"), ExpectError: regexp.MustCompile(`too\s+long\s+to\s+refill`)},
		resource.TestStep{Config: config("5000"), Check: resource.TestCheckResourceAttr(rateLimitingPolicyAddress, "requests_per_minute", "5000")},
	)
}

// Each apply undid the last one, or one of the two writes was refused.
func TestAccBuiltInRateLimitingPolicyRefusesTwoResourcesWithDifferentSettings(t *testing.T) {
	first := builtInRateLimitingPolicyConfig("test", "agent", true, 5000, 100, false)
	rateLimitingPolicyTest(t,
		resource.TestStep{Config: first + "\n" + builtInRateLimitingPolicyConfig("other", "agent", true, 6000, 100, false), ExpectError: regexp.MustCompile(`different\s+settings`)},
		resource.TestStep{Config: first},
		// The policy moves to another resource, which is not a conflict.
		resource.TestStep{Config: builtInRateLimitingPolicyConfig("other", "agent", true, 6000, 100, false)},
	)
}

// Octopus refuses the second of two writes that overlap.
func TestAccBuiltInRateLimitingPolicyInManyResourcesWithTheSameSettings(t *testing.T) {
	config := ""
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		config += builtInRateLimitingPolicyConfig(name, "agent", true, 5000, 100, false) + "\n"
	}
	rateLimitingPolicyTest(t, resource.TestStep{Config: config})
}

func TestAccBuiltInRateLimitingPolicySwapsSlugsAndShowsDrift(t *testing.T) {
	pair := func(first, second string) string {
		return builtInRateLimitingPolicyConfig("test", first, true, 5000, 100, true) + "\n" + builtInRateLimitingPolicyConfig("other", second, true, 6000, 100, true)
	}
	action := func(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(rateLimitingPolicyAddress, action)}, checks...)}
	}
	rateLimitingPolicyTest(t,
		resource.TestStep{Config: pair("anon", "agent")},
		resource.TestStep{Config: pair("agent", "anon"), ConfigPlanChecks: action(plancheck.ResourceActionReplace), Check: resource.TestCheckResourceAttr(rateLimitingPolicyAddress, "name", "AI Agent requests")},
		resource.TestStep{
			PreConfig: func() {
				require.NoError(t, changeRateLimitingPolicy(ratelimitingpolicies.AuthenticatedAgent, func(policy *ratelimitingpolicies.RateLimitingPolicy) { policy.IsEnabled = false }))
			},
			Config: pair("agent", "anon"),
			ConfigPlanChecks: action(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				return changeRateLimitingPolicy(ratelimitingpolicies.AuthenticatedAgent, func(policy *ratelimitingpolicies.RateLimitingPolicy) { policy.BurstLimit = 1 })
			})),
			Check: resource.TestCheckResourceAttr(rateLimitingPolicyAddress, "burst_limit", "100"),
		},
		resource.TestStep{Config: pair("agent", "anon"), ConfigPlanChecks: action(plancheck.ResourceActionNoop)},
	)
}

func TestAccBuiltInRateLimitingPolicyImportNamesTheSlugs(t *testing.T) {
	config := builtInRateLimitingPolicyConfig("test", "agent", true, 5000, 100, false)
	steps := []resource.TestStep{{Config: config}}
	for _, id := range []string{"RateLimitingPolicies-3", "AGENT", "../users"} {
		steps = append(steps, resource.TestStep{Config: config, ResourceName: rateLimitingPolicyAddress, ImportState: true, ImportStateId: id, ExpectError: regexp.MustCompile(`Incorrect Import Identifier`)})
	}
	rateLimitingPolicyTest(t, steps...)
}

func rateLimitingPolicyModel(slug string, enabled bool, rate, burst int64, audit bool) *schemas.BuiltInRateLimitingPolicyResourceModel {
	return &schemas.BuiltInRateLimitingPolicyResourceModel{Slug: types.StringValue(slug), IsEnabled: types.BoolValue(enabled), RequestsPerMinute: types.Int64Value(rate), BurstLimit: types.Int64Value(burst), AuditMode: types.BoolValue(audit)}
}

func TestRateLimitingPolicyProblem(t *testing.T) {
	for _, bad := range []*schemas.BuiltInRateLimitingPolicyResourceModel{
		rateLimitingPolicyModel("anon", true, 1, math.MaxInt32, false),
		// The limits are advertised in audit mode too.
		rateLimitingPolicyModel("user", true, 13, math.MaxInt32, true),
		rateLimitingPolicyModel("user", true, 9, 9, false),
	} {
		require.NotEmpty(t, rateLimitingPolicyProblem(bad))
	}
	for _, good := range []*schemas.BuiltInRateLimitingPolicyResourceModel{
		rateLimitingPolicyModel("user", false, 1, math.MaxInt32, false),
		rateLimitingPolicyModel("user", true, 1, 1, true),
		rateLimitingPolicyModel("user", true, 10, 1, false),
		rateLimitingPolicyModel("anon", true, 1, 1, false),
		rateLimitingPolicyModel("agent", true, 14, math.MaxInt32, false),
		{Slug: types.StringValue("user"), IsEnabled: types.BoolValue(true), RequestsPerMinute: types.Int64Unknown(), BurstLimit: types.Int64Unknown(), AuditMode: types.BoolUnknown()},
	} {
		require.Empty(t, rateLimitingPolicyProblem(good))
	}
}

func TestRateLimitingPolicyWarnings(t *testing.T) {
	for _, test := range []struct {
		data *schemas.BuiltInRateLimitingPolicyResourceModel
		want string
	}{
		{rateLimitingPolicyModel("anon", false, 60, 200, true), "does nothing"},
		{rateLimitingPolicyModel("anon", true, 1, 1, false), "correct password"},
		{rateLimitingPolicyModel("user", true, 30, 100, false), "Terraform itself"},
		{rateLimitingPolicyModel("agent", true, 60, 301, false), "30 seconds"},
	} {
		warnings := rateLimitingPolicyWarnings(test.data)
		require.Len(t, warnings, 1)
		require.Contains(t, warnings[0], test.want)
	}
	// The defaults of Octopus, and the values of the example.
	for slug, rate := range map[string]int64{"anon": 60, "user": 600, "agent": 120} {
		require.Empty(t, rateLimitingPolicyWarnings(rateLimitingPolicyModel(slug, true, rate, 200, false)))
	}
}

func TestReplacedRateLimitingPolicySettings(t *testing.T) {
	current := &rateLimitingPolicyDocument{IsEnabled: true, RequestsPerMinute: 60, BurstLimit: 200}
	require.Empty(t, replacedRateLimitingPolicySettings(current, rateLimitingPolicyModel("anon", true, 60, 200, false)))
	require.Equal(t, []string{"is_enabled is true", "requests_per_minute is 60", "burst_limit is 200", "audit_mode is false"},
		replacedRateLimitingPolicySettings(current, rateLimitingPolicyModel("anon", false, 1, 2, true)))
}

// A policy with a scope that the client library does not know made every plan and destroy fail. While the feature is
// turned off, Octopus answers 404, which does not mean that the policy is gone.
func TestFindRateLimitingPolicyWithUnexpectedAnswers(t *testing.T) {
	disabled := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !strings.HasSuffix(r.URL.Path, "/ratelimitingpolicies") {
			_, _ = w.Write([]byte(`{"Version":"2099.1.1","Links":{"Self":"/api","Spaces":"/api/spaces{/id}"},"Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}]}`))
			return
		}
		if disabled {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"Items":[null,
			{"Id":"RateLimitingPolicies-4","ScopeType":"Tenant","IsBuiltIn":true},
			{"Id":"RateLimitingPolicies-5","ScopeType":"AuthenticatedAgent","IsBuiltIn":false},
			{"Id":"RateLimitingPolicies-3","ScopeType":"AuthenticatedAgent","IsBuiltIn":true}]}`))
	}))
	defer server.Close()
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.NoError(t, config.GetClient(context.Background()))
	r := &builtInRateLimitingPolicyResource{Config: config}

	policy, err := r.findPolicyBySlug("agent")
	require.NoError(t, err)
	require.Equal(t, "RateLimitingPolicies-3", policy.ID)

	disabled = true
	_, err = r.findPolicyBySlug("agent")
	require.ErrorContains(t, err, "RateLimitingV2")
}
