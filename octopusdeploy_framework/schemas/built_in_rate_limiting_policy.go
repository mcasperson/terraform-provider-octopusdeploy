package schemas

import (
	"math"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type BuiltInRateLimitingPolicySchema struct{}

func (s BuiltInRateLimitingPolicySchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages the settings of one of the three rate limiting policies that Octopus Server builds in: " +
			"`anon` (unauthenticated), `user` (authenticated human) and `agent` (authenticated agent). " +
			"These policies exist on every instance and cannot be created or deleted, so applying this resource adopts " +
			"the policy named by `slug` and overwrites its settings with the ones configured here, while destroying it " +
			"only removes it from state - the last-applied settings stay in force. The plan warns about the settings that an adoption replaces. " +
			"The settings are instance-wide rather than per-space: every space shares the same three policies. " +
			"Requires Octopus Server 2026.3 or later, and the server's RateLimitingV2 feature, which is on by default on " +
			"a released server. " +
			"Applying this resource marks the policy as user-modified on the server, which stops Octopus from moving it to " +
			"new built-in defaults in a later upgrade - even when the configured values were already the current ones. " +
			"If a limit is too strict to sign in or to run Terraform, turn the policy off on the server with " +
			"`Octopus.Server rate-limiting-policy --policy=user --enabled=false`.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"slug": util.ResourceString().
				Description("The slug identifying the built-in policy to manage: `anon` (Octopus name `Unauthenticated requests`), " +
					"`user` (`Authenticated requests`) or `agent` (`AI Agent requests`). The slug is the resource's identity, " +
					"so changing it moves the resource onto the other policy, and the import ID is the slug rather than the " +
					"`id` in state. `user` is every signed-in caller that is not an agent: the portal, API keys, service accounts and Terraform " +
					"itself, with a limit for each user. `agent` is an agent service account, and an API key or token that was issued to an AI agent. `anon` is every other caller, with a limit " +
					"for each address, including people who sign in. It does not limit requests with a wrong API key or token, which Octopus refuses before it " +
					"looks at the limits. AI chat, webhook and a few portal endpoints do not use these policies. " +
					"Manage each policy with one resource: two that give it different settings are refused, unless they use different provider configurations.").
				Required().
				Validators(stringvalidator.OneOf("anon", "user", "agent")).
				PlanModifiers(stringplanmodifier.RequiresReplace()).
				Build(),
			"is_enabled": util.ResourceBool().
				Description("Whether rate limiting is enforced for this policy. Octopus ships the `agent` policy enabled on " +
					"every instance, and the other two enabled only on instances first installed at 2026.3 or later. Octopus " +
					"holds the policies in memory, and a request that finds them older than 5 seconds only starts a refresh, " +
					"so the first request after a change can still get the previous limits.").
				Required().
				Build(),
			"requests_per_minute": util.ResourceInt64().
				Description("The sustained request rate allowed, in requests per minute, from 1 to 2147483647. An enforced `user` policy " +
					"needs at least 10, because Terraform itself could not undo a lower limit in a reasonable time. The built-in defaults are 60 for " +
					"`anon`, 600 for `user` and 120 for `agent`. Turn `is_enabled` off rather than driving this to 0.").
				Required().
				Validators(int64validator.Between(1, math.MaxInt32)).
				Build(),
			"burst_limit": util.ResourceInt64().
				Description("The capacity of the token bucket, in requests: how many may be served back to back before the " +
					"sustained rate applies, from 1 to 2147483647. The built-in default is 200 for all three policies. " +
					"With more than 5 times `requests_per_minute`, Octopus tells a client above the limit to wait longer than the 30 seconds that " +
					"Terraform and the Octopus clients accept, so they fail instead of trying again. A burst of more than about 153 million times " +
					"`requests_per_minute` is refused, because it makes those clients hang.").
				Required().
				Validators(int64validator.Between(1, math.MaxInt32)).
				Build(),
			"audit_mode": util.ResourceBool().
				Description("When enabled, requests that exceed the limit are logged but not rejected: Octopus evaluates the " +
					"policy and records what it would have limited without answering 429, to let a policy be observed " +
					"before it is enforced. The policy then protects nothing, also when `is_enabled` is `true`. It does nothing while `is_enabled` is `false`.").
				Required().
				Build(),

			// Computed properties
			"name": util.ResourceString().Description("The name Octopus gives the policy: `Unauthenticated requests`, " +
				"`Authenticated requests` or `AI Agent requests`. A built-in policy cannot be renamed; a write naming a " +
				"different one is refused with `The name of a built-in rate limiting policy cannot be changed.`").
				Computed().PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).Build(),
			"scope_type": util.ResourceString().Description("The scope this policy applies to: `Unauthenticated`, " +
				"`AuthenticatedHuman` or `AuthenticatedAgent`. A built-in policy cannot be re-scoped; a write naming a " +
				"different one is refused with `The scope of a built-in rate limiting policy cannot be changed.`").
				Computed().PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).Build(),
		},
	}
}

type BuiltInRateLimitingPolicyResourceModel struct {
	ID                types.String `tfsdk:"id"`
	Slug              types.String `tfsdk:"slug"`
	IsEnabled         types.Bool   `tfsdk:"is_enabled"`
	RequestsPerMinute types.Int64  `tfsdk:"requests_per_minute"`
	BurstLimit        types.Int64  `tfsdk:"burst_limit"`
	AuditMode         types.Bool   `tfsdk:"audit_mode"`
	Name              types.String `tfsdk:"name"`
	ScopeType         types.String `tfsdk:"scope_type"`
}
