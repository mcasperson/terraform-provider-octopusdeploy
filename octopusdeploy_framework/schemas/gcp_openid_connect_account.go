package schemas

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const GcpOpenIDConnectAccountResourceDescription = "GCP OpenID Connect account"

const (
	GcpOpenIDConnectAccountResourceName   = "gcp_openid_connect_account"
	GcpOpenIDConnectAccountDataSourceName = "gcp_openid_connect_accounts"
)

// GcpOpenIDConnectAccountType is the AccountType the accounts endpoints expect
// when one of these accounts is written and report when it is read. Every
// account type shares the accounts collection, so this is what separates these
// accounts from the others the collection returns.
const GcpOpenIDConnectAccountType = "GoogleCloudOidcAccount"

// The token lifetime Octopus applies when none is sent, and the bounds it
// accepts, which it reports as "Token lifetime must be a number between 600 and
// 43200 seconds."
const (
	DefaultGcpOpenIDConnectAccountTokenLifetimeSeconds = int64(3600)
	MinimumGcpOpenIDConnectAccountTokenLifetimeSeconds = int64(600)
	MaximumGcpOpenIDConnectAccountTokenLifetimeSeconds = int64(43200)
)

// MaximumGcpOpenIDConnectAccountCustomClaims is the number of custom claims the
// server accepts, which it reports as "Custom claims must be 10 or fewer."
const MaximumGcpOpenIDConnectAccountCustomClaims = 10

// The name is limited by the length of the column it is stored in, and the
// description by Constants.DescriptionMaxLength. Octopus counts both in UTF-16
// code units, the way .NET strings do, and answers a longer text with a 400.
const (
	MaximumGcpOpenIDConnectAccountNameLength        = 200
	MaximumGcpOpenIDConnectAccountDescriptionLength = 10240
)

// OpenIDConnectClaimNamespace is the claim namespace Octopus owns. The server
// refuses a custom claim whose name contains it, and into the reserved names
// below, with a server error rather than a validation message, so both are
// refused here.
const OpenIDConnectClaimNamespace = "https://octopus.com"

// reservedOpenIDConnectClaimNames are the claims the token Octopus mints carries
// itself, which a custom claim may not overwrite. The server compares them
// exactly, and so does this.
var reservedOpenIDConnectClaimNames = []string{"iss", "sub", "aud", "exp", "nbf", "iat", "jti"}

// octopusClaimsAddress matches the claim names Octopus reserves, the way the
// server's validator does: either scheme, in any case, and anywhere in the name.
// The earlier prefix check let "http://octopus.com/..." and
// "xhttps://octopus.com/..." through, which the server answers with a 500.
var octopusClaimsAddress = regexp.MustCompile(`(?i)https?://octopus\.com`)

// jsonMetadataClaimNames are the names Newtonsoft.Json reads as metadata while it
// reads the account document. The server stores the claims written under $id,
// $ref and $type as something else or refuses the whole write, and drops $values,
// so a configuration naming one could never hold the claims it writes.
var jsonMetadataClaimNames = []string{"$id", "$ref", "$type", "$values"}

// ValidateOpenIDConnectCustomClaimName gives the reason a custom claim name
// cannot be sent to Octopus, or an empty string when it can.
func ValidateOpenIDConnectCustomClaimName(name string) string {
	if strings.TrimSpace(name) == "" {
		return "the name of a custom claim must not be blank"
	}

	if slices.Contains(jsonMetadataClaimNames, name) {
		return "Octopus reads this name as a part of the JSON format of the account, and does not store the claim under it"
	}

	if octopusClaimsAddress.MatchString(name) {
		return fmt.Sprintf("custom claims cannot be written into the %s namespace that Octopus reserves for its own claims", OpenIDConnectClaimNamespace)
	}

	for _, reserved := range reservedOpenIDConnectClaimNames {
		if name == reserved {
			return fmt.Sprintf("custom claims cannot use the reserved claim name %s", reserved)
		}
	}

	return ""
}

type openIDConnectCustomClaimValidator struct{}

func (v openIDConnectCustomClaimValidator) Description(_ context.Context) string {
	return "custom claim names must avoid the claim names and the namespace Octopus reserves for itself, and values must not be dates"
}

func (v openIDConnectCustomClaimValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v openIDConnectCustomClaimValidator) ValidateMap(_ context.Context, req validator.MapRequest, resp *validator.MapResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	for name, element := range req.ConfigValue.Elements() {
		if reason := ValidateOpenIDConnectCustomClaimName(name); reason != "" {
			resp.Diagnostics.AddAttributeError(req.Path.AtMapKey(name), "invalid custom claim", reason)
		}

		value, ok := element.(types.String)
		if ok && !value.IsNull() && !value.IsUnknown() && internal.OctopusDate.MatchString(value.ValueString()) {
			resp.Diagnostics.AddAttributeError(req.Path.AtMapKey(name), "invalid custom claim",
				fmt.Sprintf("Octopus stores a date such as %q in another form, for example 01/01/2024 00:00:00. A date inside a list or an object, such as jsonencode([%q]), stays as it is.", value.ValueString(), value.ValueString()))
		}
	}
}

// gcpOpenIDConnectNotBlank matches a text with at least one non-whitespace
// character. Octopus refuses a blank name and a blank audience with a 400.
var gcpOpenIDConnectNotBlank = regexp.MustCompile(`\S`)

// maxUTF16LengthValidator refuses a text that is longer than the number of
// characters Octopus counts. Octopus counts characters in UTF-16 code units and
// answers a longer text with a 400, so the plan refuses it first.
type maxUTF16LengthValidator struct {
	maximum int
	what    string
}

func (v maxUTF16LengthValidator) Description(context.Context) string {
	return fmt.Sprintf("must be at most %d characters long", v.maximum)
}

func (v maxUTF16LengthValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v maxUTF16LengthValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	if length := len(utf16.Encode([]rune(req.ConfigValue.ValueString()))); length > v.maximum {
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Invalid %s", v.what),
			fmt.Sprintf("Attribute %s is %d characters long; Octopus counts characters in UTF-16 code units and refuses more than %d.", req.Path, length, v.maximum))
	}
}

// The subject keys Octopus uses in the token it mints, per context
// (OidcSubjectGenerator). The comparison is case-sensitive, and a key Octopus
// does not use in a context is stored but left out of the subject of that token.
var (
	// GcpOpenIDConnectExecutionSubjectKeys are the keys of a deployment or a run
	// book run token, which falls back to space, project, environment and tenant.
	GcpOpenIDConnectExecutionSubjectKeys = []string{"space", "project", "project-group", "runbook", "tenant", "environment", "account", "type"}
	// GcpOpenIDConnectHealthSubjectKeys are the keys of a health check token,
	// which falls back to space, account and target.
	GcpOpenIDConnectHealthSubjectKeys = []string{"space", "target", "account", "type"}

	gcpOpenIDConnectAccountTestSubjectKeys = []string{"space", "account", "type"}
)

// ignoredSubjectKeyWarning warns about a subject key Octopus stores but leaves
// out of the subject of the token, which then allows more than the configuration
// suggests.
type ignoredSubjectKeyWarning struct {
	used     []string
	defaults string
	when     string
}

func (v ignoredSubjectKeyWarning) Description(context.Context) string {
	return "should be a subject key Octopus uses in the token"
}

func (v ignoredSubjectKeyWarning) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v ignoredSubjectKeyWarning) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	key := req.ConfigValue.ValueString()
	if slices.Contains(v.used, key) {
		return
	}

	resp.Diagnostics.AddAttributeWarning(req.Path, fmt.Sprintf("Octopus ignores the subject key %q", key),
		fmt.Sprintf("Octopus stores it, but leaves it out of the subject of the token, which then allows more than the configuration suggests. It only uses %s for %s, in lower case. When no key of the list is valid, it uses %s.",
			strings.Join(v.used, ", "), v.when, v.defaults))
}

type GcpOpenIDConnectAccountResourceModel struct {
	AccountTestSubjectKeys          types.List   `tfsdk:"account_test_subject_keys"`
	Audience                        types.String `tfsdk:"audience"`
	CustomClaims                    types.Map    `tfsdk:"custom_claims"`
	ExecutionSubjectKeys            types.List   `tfsdk:"execution_subject_keys"`
	Description                     types.String `tfsdk:"description"`
	Environments                    types.List   `tfsdk:"environments"`
	HealthSubjectKeys               types.List   `tfsdk:"health_subject_keys"`
	Name                            types.String `tfsdk:"name"`
	Slug                            types.String `tfsdk:"slug"`
	SpaceID                         types.String `tfsdk:"space_id"`
	TenantTags                      types.List   `tfsdk:"tenant_tags"`
	Tenants                         types.List   `tfsdk:"tenants"`
	TenantedDeploymentParticipation types.String `tfsdk:"tenanted_deployment_participation"`
	TokenLifetimeSeconds            types.Int64  `tfsdk:"token_lifetime_seconds"`

	ResourceModel
}

type GcpOpenIDConnectAccountsDataSourceModel struct {
	ID                       types.String `tfsdk:"id"`
	IDs                      types.List   `tfsdk:"ids"`
	GcpOpenIDConnectAccounts types.List   `tfsdk:"gcp_openid_connect_accounts"`
	Name                     types.String `tfsdk:"name"`
	PartialName              types.String `tfsdk:"partial_name"`
	Skip                     types.Int64  `tfsdk:"skip"`
	SpaceID                  types.String `tfsdk:"space_id"`
	Take                     types.Int64  `tfsdk:"take"`
}

type GcpOpenIDConnectAccountSchema struct{}

var _ EntitySchema = GcpOpenIDConnectAccountSchema{}

func (s GcpOpenIDConnectAccountSchema) GetResourceSchema() resourceSchema.Schema {
	members := []any{
		noNullListElementsValidator{},
		listvalidator.ValueStringsAre(stringvalidator.RegexMatches(gcpOpenIDConnectNotBlank, "must not be blank")),
	}

	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(GcpOpenIDConnectAccountResourceDescription) + " The account lets Octopus reach Google Cloud without storing a Google Cloud key: Octopus mints an OpenID Connect token, which Google Cloud exchanges for an access token on the federated workload's behalf. `tenants`, `tenant_tags` and `tenanted_deployment_participation` stay as they are in Octopus when the configuration leaves them out; leaving out `environments` opens the account to every environment of the space. Every other attribute that is left out is reset by the next update.",
		Attributes: map[string]resourceSchema.Attribute{
			"account_test_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("The claims Octopus puts in the token it mints when it tests this account. Valid keys are `space`, `account` and `type`. Octopus stores any other key and leaves it out of the token, so the plan warns about it. Without a valid key it uses `space` and `account`.").
				Validators(listvalidator.ValueStringsAre(ignoredSubjectKeyWarning{used: gcpOpenIDConnectAccountTestSubjectKeys, defaults: "`space` and `account`", when: "an account test"})).
				Build(),
			"audience": util.ResourceString().
				Required().
				Description("The audience the token is minted for, which has to be the audience the Google Cloud workload identity pool accepts from this Octopus instance. Octopus refuses an account without one, removes surrounding white space from it, and reads a text that is a date and time in another form, so such a text is refused here.").
				Validators(stringvalidator.RegexMatches(gcpOpenIDConnectNotBlank, "must not be blank"), octopusDateValidator{}).
				Build(),
			"custom_claims": util.ResourceMap(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description(fmt.Sprintf("Further claims to put in the token Octopus mints, of which at most %d may be given. A name cannot be blank, one of the registered names Octopus sets itself (`iss`, `sub`, `aud`, `exp`, `nbf`, `iat` and `jti`), contain %s, or be `$id`, `$ref`, `$type` or `$values`, which Octopus reads as a part of the JSON format of the account. A value that is a date and time, such as `2024-01-01T00:00:00Z`, is refused, because Octopus stores it in another form.", MaximumGcpOpenIDConnectAccountCustomClaims, OpenIDConnectClaimNamespace)).
				Validators(mapvalidator.SizeAtMost(MaximumGcpOpenIDConnectAccountCustomClaims), &openIDConnectCustomClaimValidator{}).
				Build(),
			"execution_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("The claims Octopus puts in the token it mints for a deployment or a runbook run, which Google Cloud maps onto the workload it authorises. Valid keys are `space`, `project`, `project-group`, `runbook`, `tenant`, `environment`, `account` and `type`. Octopus stores any other key and leaves it out of the token, so the plan warns about it; it leaves out `tenant` and `runbook` when the deployment has none. Without a valid key it uses `space`, `project`, `environment` and `tenant`.").
				Validators(listvalidator.ValueStringsAre(ignoredSubjectKeyWarning{used: GcpOpenIDConnectExecutionSubjectKeys, defaults: "`space`, `project`, `environment` and `tenant`", when: "a deployment or a runbook run"})).
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The description of this " + GcpOpenIDConnectAccountResourceDescription + ". Octopus removes surrounding white space from it and refuses more than " + fmt.Sprint(MaximumGcpOpenIDConnectAccountDescriptionLength) + " characters, and reads a text that is a date and time in another form, so such a text is refused here. Leaving it out resets the description Octopus holds.").
				Validators(octopusDateValidator{}, maxUTF16LengthValidator{maximum: MaximumGcpOpenIDConnectAccountDescriptionLength, what: "description"}).
				Build(),
			"environments": util.ResourceList(types.StringType).
				Optional().
				Description("The IDs of the environments whose deployments can use this account. **An account without environments can be used in every environment of the space**, so leaving this out or setting it to `[]` opens the account instead of closing it, and the plan warns when an account loses its last environment. Every ID must name an environment in the account's space; Octopus does not resolve the case of an ID, and drops repeated IDs. The order is not significant.").
				Validators(members...).
				Build(),
			"health_subject_keys": util.ResourceList(types.StringType).
				Optional().
				Computed().
				DefaultEmpty().
				Description("The claims Octopus puts in the token it mints when it health checks a target that uses this account. Valid keys are `space`, `target`, `account` and `type`. Octopus stores any other key and leaves it out of the token, so the plan warns about it. Without a valid key it uses `space`, `account` and `target`.").
				Validators(listvalidator.ValueStringsAre(ignoredSubjectKeyWarning{used: GcpOpenIDConnectHealthSubjectKeys, defaults: "`space`, `account` and `target`", when: "a health check"})).
				Build(),
			"id": GetIdResourceSchema(),
			"name": util.ResourceString().
				Required().
				Description("The name of this " + GcpOpenIDConnectAccountResourceDescription + ". Octopus requires it to be unique within the space, and refuses a second account of the same name with `This account name has already been used. Please choose a different name.` It cannot be blank or `all` in any case, and is limited to " + fmt.Sprint(MaximumGcpOpenIDConnectAccountNameLength) + " characters. Octopus removes surrounding white space from it, and reads a text that is a date and time in another form, so such a text is refused here.").
				Validators(
					stringvalidator.RegexMatches(gcpOpenIDConnectNotBlank, "must not be blank"),
					stringvalidator.NoneOfCaseInsensitive("all"),
					maxUTF16LengthValidator{maximum: MaximumGcpOpenIDConnectAccountNameLength, what: "name"},
					octopusDateValidator{},
				).
				Build(),
			"slug": util.ResourceString().
				Computed().
				Description("The slug Octopus generates from the name when this " + GcpOpenIDConnectAccountResourceDescription + " is created. Octopus leaves it untouched when the account is renamed, so it is read only.").
				Build(),
			"space_id": util.ResourceString().
				Optional().
				Computed().
				PlanModifiers(spaceIDPlanModifier{}).
				Validators(stringvalidator.RegexMatches(gcpOpenIDConnectNotBlank, "must not be blank")).
				Description("The space ID associated with this " + GcpOpenIDConnectAccountResourceDescription + ". Defaults to the space the provider is configured for. Octopus has no endpoint to move an account between spaces, so changing this replaces the account. That is refused when Octopus holds `tenants` or `tenant_tags` that the configuration does not name, because the new account would not have these limits.").
				Build(),
			"tenant_tags": util.ResourceList(types.StringType).
				Optional().
				Computed().
				PlanModifiers(listplanmodifier.UseNonNullStateForUnknown()).
				Description("The tenant tags of this " + GcpOpenIDConnectAccountResourceDescription + ", in the form `TagSetName/TagName`. Deployments for a tenant with one of these tags can use the account. Each tag must exist in the account's space. Leaving this out keeps the tags Octopus holds; use `[]` to remove them. Octopus answers the spelling of its own tag sets, and drops repeated tags. The order is not significant.").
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
			"token_lifetime_seconds": util.ResourceInt64().
				Optional().
				Computed().
				Default(DefaultGcpOpenIDConnectAccountTokenLifetimeSeconds).
				Description(fmt.Sprintf("How long the token Octopus mints stays valid, in seconds, which Octopus accepts between %d and %d and defaults to %d. Octopus stores and reports it as a string but accepts and returns it here as a number.", MinimumGcpOpenIDConnectAccountTokenLifetimeSeconds, MaximumGcpOpenIDConnectAccountTokenLifetimeSeconds, DefaultGcpOpenIDConnectAccountTokenLifetimeSeconds)).
				Validators(int64validator.Between(MinimumGcpOpenIDConnectAccountTokenLifetimeSeconds, MaximumGcpOpenIDConnectAccountTokenLifetimeSeconds)).
				Build(),
		},
	}
}

func (s GcpOpenIDConnectAccountSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(GcpOpenIDConnectAccountResourceDescription + "s"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id":  GetIdDatasourceSchema(true),
			"ids": GetQueryIDsDatasourceSchema(),
			"name": datasourceSchema.StringAttribute{
				Description: "A filter to search by the whole name of an account. The provider applies this itself, matching the name exactly as Octopus stores it, because the endpoint answers with the accounts whose name matches without regard to case.",
				Optional:    true,
			},
			"partial_name": datasourceSchema.StringAttribute{
				Description: "A filter to search by part of the name of an account, which the provider matches without regard to case.",
				Optional:    true,
			},
			"skip":     GetQuerySkipDatasourceSchema(),
			"space_id": GetSpaceIdDatasourceSchema(GcpOpenIDConnectAccountResourceDescription, false),
			"take":     GetQueryTakeDatasourceSchema(),
			"gcp_openid_connect_accounts": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about existing GCP OpenID Connect accounts.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"account_test_subject_keys": datasourceSchema.ListAttribute{
							Description: "The claims Octopus puts in the token it mints when it tests the account.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"audience": datasourceSchema.StringAttribute{
							Description: "The audience the token is minted for.",
							Computed:    true,
						},
						"custom_claims": datasourceSchema.MapAttribute{
							Description: "The further claims Octopus puts in the token it mints.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"execution_subject_keys": datasourceSchema.ListAttribute{
							Description: "The claims Octopus puts in the token it mints for a deployment or a runbook run.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"description": datasourceSchema.StringAttribute{
							Description: "The description of this " + GcpOpenIDConnectAccountResourceDescription + ".",
							Computed:    true,
						},
						"environments": datasourceSchema.ListAttribute{
							Description: "A list of environment IDs that this " + GcpOpenIDConnectAccountResourceDescription + " may be used by.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"health_subject_keys": datasourceSchema.ListAttribute{
							Description: "The claims Octopus puts in the token it mints when it health checks a target that uses the account.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"id": datasourceSchema.StringAttribute{
							Description: "The unique ID for this resource.",
							Computed:    true,
						},
						"name": datasourceSchema.StringAttribute{
							Description: "The name of this " + GcpOpenIDConnectAccountResourceDescription + ".",
							Computed:    true,
						},
						"slug": datasourceSchema.StringAttribute{
							Description: "The slug Octopus generated from the name when this " + GcpOpenIDConnectAccountResourceDescription + " was created.",
							Computed:    true,
						},
						"space_id": datasourceSchema.StringAttribute{
							Description: "The space ID associated with this " + GcpOpenIDConnectAccountResourceDescription + ".",
							Computed:    true,
						},
						"tenant_tags": datasourceSchema.ListAttribute{
							Description: "A list of tenant tags associated with this " + GcpOpenIDConnectAccountResourceDescription + ".",
							ElementType: types.StringType,
							Computed:    true,
						},
						"tenants": datasourceSchema.ListAttribute{
							Description: "A list of tenant IDs associated with this " + GcpOpenIDConnectAccountResourceDescription + ".",
							ElementType: types.StringType,
							Computed:    true,
						},
						"tenanted_deployment_participation": datasourceSchema.StringAttribute{
							Description: "The tenanted deployment mode of the resource. Valid account types are `Untenanted`, `TenantedOrUntenanted`, or `Tenanted`.",
							Computed:    true,
						},
						"token_lifetime_seconds": datasourceSchema.Int64Attribute{
							Description: "How long the token Octopus mints stays valid, in seconds.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

// GcpOpenIDConnectAccountObjectType is the attribute type of a single element of
// the gcp_openid_connect_accounts list exposed by the data source.
func GcpOpenIDConnectAccountObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"account_test_subject_keys":         types.ListType{ElemType: types.StringType},
		"audience":                          types.StringType,
		"custom_claims":                     types.MapType{ElemType: types.StringType},
		"execution_subject_keys":            types.ListType{ElemType: types.StringType},
		"description":                       types.StringType,
		"environments":                      types.ListType{ElemType: types.StringType},
		"health_subject_keys":               types.ListType{ElemType: types.StringType},
		"id":                                types.StringType,
		"name":                              types.StringType,
		"slug":                              types.StringType,
		"space_id":                          types.StringType,
		"tenant_tags":                       types.ListType{ElemType: types.StringType},
		"tenants":                           types.ListType{ElemType: types.StringType},
		"tenanted_deployment_participation": types.StringType,
		"token_lifetime_seconds":            types.Int64Type,
	}
}
