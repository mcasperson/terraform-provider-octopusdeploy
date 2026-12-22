package schemas

import (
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
			"only removes it from state - the last-applied settings stay in force. " +
			"The settings are instance-wide rather than per-space: every space shares the same three policies. " +
			"Requires Octopus Server 2026.3 or later, and the server's RateLimitingV2 feature, which is on by default on " +
			"a released server. " +
			"Applying this resource marks the policy as user-modified on the server, which stops Octopus from moving it to " +
			"new built-in defaults in a later upgrade - even when the configured values were already the current ones.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"slug": util.ResourceString().
				Description("The slug identifying the built-in policy to manage: `anon` (Octopus name `Unauthenticated requests`), " +
					"`user` (`Authenticated requests`) or `agent` (`AI Agent requests`). The slug is the resource's identity, " +
					"so changing it moves the resource onto the other policy, and the import ID is the slug rather than the " +
					"`id` in state. Each policy can be managed by at most one resource: two resources naming the same slug " +
					"race each other, and Octopus refuses the loser with `Modification failed for 'RateLimitingPolicy' " +
					"document with '…' Id because submitted data was out of date. Refresh the document and try again.`").
				Required().
				Validators(stringvalidator.OneOf("anon", "user", "agent")).
				PlanModifiers(stringplanmodifier.RequiresReplace()).
				Build(),
			"is_enabled": util.ResourceBool().
				Description("Whether rate limiting is enforced for this policy. Octopus ships the `agent` policy enabled on " +
					"every instance, and the other two enabled only on instances first installed at 2026.3 or later. Octopus " +
					"holds the policies in an in-memory cache refreshed off a change to any policy, so a change is not " +
					"necessarily visible to the request that follows the one which made it.").
				Required().
				Build(),
			"requests_per_minute": util.ResourceInt64().
				Description("The sustained request rate allowed, in requests per minute. Must be at least 1; Octopus refuses " +
					"anything lower with `Requests per minute cannot be less than 1.` The built-in defaults are 60 for " +
					"`anon`, 600 for `user` and 120 for `agent`. Turn `is_enabled` off rather than driving this to 0.").
				Required().
				Validators(int64validator.AtLeast(1)).
				Build(),
			"burst_limit": util.ResourceInt64().
				Description("The capacity of the token bucket, in requests: how many may be served back to back before the " +
					"sustained rate applies. Must be at least 1; Octopus refuses anything lower with " +
					"`Burst limit cannot be less than 1.` The built-in default is 200 for all three policies.").
				Required().
				Validators(int64validator.AtLeast(1)).
				Build(),
			"audit_mode": util.ResourceBool().
				Description("When enabled, requests that exceed the limit are logged but not rejected: Octopus evaluates the " +
					"policy and records what it would have limited without answering 429, to let a policy be observed " +
					"before it is enforced.").
				Required().
				Build(),

			// Computed properties
			"name": util.ResourceString().Description("The name Octopus gives the policy: `Unauthenticated requests`, " +
				"`Authenticated requests` or `AI Agent requests`. A built-in policy cannot be renamed; a write naming a " +
				"different one is refused with `The name of a built-in rate limiting policy cannot be changed.`").
				Computed().Build(),
			"scope_type": util.ResourceString().Description("The scope this policy applies to: `Unauthenticated`, " +
				"`AuthenticatedHuman` or `AuthenticatedAgent`. A built-in policy cannot be re-scoped; a write naming a " +
				"different one is refused with `The scope of a built-in rate limiting policy cannot be changed.`").
				Computed().Build(),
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
