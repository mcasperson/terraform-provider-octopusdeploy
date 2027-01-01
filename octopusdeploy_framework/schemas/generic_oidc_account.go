package schemas

import (
	"fmt"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const GenericOidcAccountResourceDescription = "Generic OIDC account"

const (
	GenericOidcAccountResourceName = "generic_oidc_account"
	// GenericOidcAccountType is the AccountType the accounts endpoints expect when one of
	// these accounts is written and report when it is read. Every account type shares the
	// accounts collection, so this is what separates these accounts from the others.
	GenericOidcAccountType = "GenericOidcAccount"
)

// MaximumGenericOidcAccountCustomClaims is the number of custom claims the server accepts,
// which it reports as "Custom claims must be 10 or fewer."
const MaximumGenericOidcAccountCustomClaims = 10

// The name is limited by the length of the column it is stored in, and the description by
// Constants.DescriptionMaxLength. Octopus counts both in UTF-16 code units, the way .NET
// strings do, and answers a longer text with a 400.
const (
	MaximumGenericOidcAccountNameLength        = 200
	MaximumGenericOidcAccountDescriptionLength = 10240
)

// The subject keys Octopus uses in the token it mints are the same for every OIDC account
// type (OidcSubjectGenerator), so this account reuses the lists the GCP account schema
// declares. The comparison is case-sensitive, and a key Octopus does not use in a context
// is stored but left out of the subject of that token.
var (
	genericOidcExecutionSubjectKeys   = GcpOpenIDConnectExecutionSubjectKeys
	genericOidcHealthSubjectKeys      = GcpOpenIDConnectHealthSubjectKeys
	genericOidcAccountTestSubjectKeys = gcpOpenIDConnectAccountTestSubjectKeys
)

type GenericOidcAccountResourceModel struct {
	AccountTestSubjectKeys          types.List   `tfsdk:"account_test_subject_keys"`
	Audience                        types.String `tfsdk:"audience"`
	CustomClaims                    types.Map    `tfsdk:"custom_claims"`
	Description                     types.String `tfsdk:"description"`
	Environments                    types.List   `tfsdk:"environments"`
	ExecutionSubjectKeys            types.List   `tfsdk:"execution_subject_keys"`
	HealthSubjectKeys               types.List   `tfsdk:"health_subject_keys"`
	Name                            types.String `tfsdk:"name"`
	Slug                            types.String `tfsdk:"slug"`
	SpaceID                         types.String `tfsdk:"space_id"`
	TenantTags                      types.List   `tfsdk:"tenant_tags"`
	Tenants                         types.List   `tfsdk:"tenants"`
	TenantedDeploymentParticipation types.String `tfsdk:"tenanted_deployment_participation"`

	ResourceModel
}

type GenericOidcAccountSchema struct{}

var _ EntitySchema = GenericOidcAccountSchema{}

func (a GenericOidcAccountSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

func (a GenericOidcAccountSchema) GetResourceSchema() resourceSchema.Schema {
	members := []any{
		noNullListElementsValidator{},
		listvalidator.ValueStringsAre(stringvalidator.RegexMatches(gcpOpenIDConnectNotBlank, "must not be blank")),
	}

	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(GenericOidcAccountResourceDescription) + " `environments`, `tenants`, `tenant_tags` and `tenanted_deployment_participation` stay as they are in Octopus when the configuration leaves them out; leaving out `environments` opens the account to every environment of the space. Every other attribute that is left out is reset by the next update.",
		Attributes: map[string]resourceSchema.Attribute{
			"account_test_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Description("The claims Octopus puts in the token it mints when it tests this account. Valid keys are `space`, `account` and `type`. Octopus stores any other key and leaves it out of the token, so the plan warns about it. Without a valid key it uses `space` and `account`. Leaving this out resets the keys Octopus holds.").
				Validators(listvalidator.ValueStringsAre(ignoredSubjectKeyWarning{used: genericOidcAccountTestSubjectKeys, defaults: "`space` and `account`", when: "an account test"})).
				Build(),
			"audience": util.ResourceString().
				Optional().
				Description("The audience the token is minted for. Octopus removes surrounding white space from it, and reads a text that is a date and time in another form, so such a text is refused here. Leaving this out resets the audience Octopus holds.").
				Validators(octopusDateValidator{}).
				Build(),
			"custom_claims": util.ResourceMap(types.StringType).
				Optional().
				Description(fmt.Sprintf("Further claims to put in the token Octopus mints, of which at most %d may be given. A name cannot be blank, one of the registered names Octopus sets itself (`iss`, `sub`, `aud`, `exp`, `nbf`, `iat` and `jti`), contain %s, or be `$id`, `$ref`, `$type` or `$values`, which Octopus reads as a part of the JSON format of the account. A value that is a date and time, such as `2024-01-01T00:00:00Z`, is refused, because Octopus stores it in another form. Leaving this out resets the claims Octopus holds.", MaximumGenericOidcAccountCustomClaims, OpenIDConnectClaimNamespace)).
				Validators(mapvalidator.SizeAtMost(MaximumGenericOidcAccountCustomClaims), &openIDConnectCustomClaimValidator{}).
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The description of this "+GenericOidcAccountResourceDescription+". Octopus removes surrounding white space from it and refuses more than "+fmt.Sprint(MaximumGenericOidcAccountDescriptionLength)+" characters, and reads a text that is a date and time in another form, so such a text is refused here. Leaving it out resets the description Octopus holds.").
				Validators(octopusDateValidator{}, maxUTF16LengthValidator{maximum: MaximumGenericOidcAccountDescriptionLength, what: "description"}).
				Build(),
			"environments": util.ResourceList(types.StringType).
				Optional().
				Computed().
				Description("The IDs of the environments whose deployments can use this account. **An account without environments can be used in every environment of the space**, so leaving this out or setting it to `[]` opens the account instead of closing it, and the plan warns when an account loses its last environment. Every ID must name an environment in the account's space; Octopus does not resolve the case of an ID, and drops repeated IDs. The order is not significant.").
				Validators(members...).
				Build(),
			"execution_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Description("The claims Octopus puts in the token it mints for a deployment or a runbook run. Valid keys are `space`, `project`, `project-group`, `runbook`, `tenant`, `environment`, `account` and `type`. Octopus stores any other key and leaves it out of the token, so the plan warns about it; it leaves out `tenant` and `runbook` when the deployment has none. Without a valid key it uses `space`, `project`, `environment` and `tenant`. Leaving this out resets the keys Octopus holds.").
				Validators(listvalidator.ValueStringsAre(ignoredSubjectKeyWarning{used: genericOidcExecutionSubjectKeys, defaults: "`space`, `project`, `environment` and `tenant`", when: "a deployment or a runbook run"})).
				Build(),
			"health_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Description("The claims Octopus puts in the token it mints when it health checks a target that uses this account. Valid keys are `space`, `target`, `account` and `type`. Octopus stores any other key and leaves it out of the token, so the plan warns about it. Without a valid key it uses `space`, `account` and `target`. Leaving this out resets the keys Octopus holds.").
				Validators(listvalidator.ValueStringsAre(ignoredSubjectKeyWarning{used: genericOidcHealthSubjectKeys, defaults: "`space`, `account` and `target`", when: "a health check"})).
				Build(),
			"id": GetIdResourceSchema(),
			"name": util.ResourceString().
				Required().
				Description("The name of this "+GenericOidcAccountResourceDescription+". Octopus requires it to be unique within the space, and refuses a second account of the same name with `This account name has already been used. Please choose a different name.` It cannot be blank or `all` in any case, and is limited to "+fmt.Sprint(MaximumGenericOidcAccountNameLength)+" characters. Octopus removes surrounding white space from it, and reads a text that is a date and time in another form, so such a text is refused here.").
				Validators(
					stringvalidator.RegexMatches(gcpOpenIDConnectNotBlank, "must not be blank"),
					stringvalidator.NoneOfCaseInsensitive("all"),
					maxUTF16LengthValidator{maximum: MaximumGenericOidcAccountNameLength, what: "name"},
					octopusDateValidator{},
				).
				Build(),
			"slug": util.ResourceString().
				Computed().
				Description("The slug Octopus generates from the name when this " + GenericOidcAccountResourceDescription + " is created. Octopus leaves it untouched when the account is renamed, so it is read only.").
				Build(),
			"space_id": util.ResourceString().
				Optional().
				Computed().
				PlanModifiers(spaceIDPlanModifier{}).
				Validators(stringvalidator.RegexMatches(gcpOpenIDConnectNotBlank, "must not be blank")).
				Description("The space ID associated with this " + GenericOidcAccountResourceDescription + ". Defaults to the space the provider is configured for. Octopus has no endpoint to move an account between spaces, so changing this replaces the account. That is refused when Octopus holds `environments`, `tenants` or `tenant_tags` that the configuration does not name, because the new account would not have these limits.").
				Build(),
			"tenant_tags": util.ResourceList(types.StringType).
				Optional().
				Computed().
				PlanModifiers(listplanmodifier.UseNonNullStateForUnknown()).
				Description("The tenant tags of this " + GenericOidcAccountResourceDescription + ", in the form `TagSetName/TagName`. Deployments for a tenant with one of these tags can use the account. Each tag must exist in the account's space. Leaving this out keeps the tags Octopus holds; use `[]` to remove them. Octopus answers the spelling of its own tag sets, and drops repeated tags. The order is not significant.").
				Validators(members...).
				Build(),
			"tenants": util.ResourceList(types.StringType).
				Optional().
				Computed().
				PlanModifiers(listplanmodifier.UseNonNullStateForUnknown()).
				Description("The IDs of the tenants whose deployments can use this account. An account without tenants and tenant tags cannot be used for any tenant. Leaving this out keeps the tenants Octopus holds; use `[]` to remove them. Every ID must name a tenant in the account's space; Octopus does not resolve the case of an ID, and drops repeated IDs. The order is not significant.").
				Validators(members...).
				Build(),
			"tenanted_deployment_participation": util.ResourceString().
				Optional().
				Computed().
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
				Description("The kind of deployments that can use this account: with a tenant (`Tenanted`), without one (`Untenanted`) or both (`TenantedOrUntenanted`). When this is left out, `TenantedOrUntenanted` stays, and otherwise the mode is `Tenanted` with `tenants` or `tenant_tags` and `Untenanted` without, the way Octopus forces it. `Untenanted` removes the tenants and tags that the configuration does not name, and is refused together with ones that it names. `Tenanted` needs at least one of them.").
				Validators(stringvalidator.OneOf("Untenanted", "TenantedOrUntenanted", "Tenanted")).
				Build(),
		},
	}
}
