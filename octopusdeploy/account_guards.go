package octopusdeploy

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// The guards in this file fit every SDK account that is limited to environments and
// tenants. So far the OpenID Connect accounts for AWS and Azure and the Azure service
// principal use them.

// getScopedAccountSchema returns the name, the description, the space and the limits of an
// account.
func getScopedAccountSchema(kind string) map[string]*schema.Schema {
	members := func(description string) *schema.Schema {
		return &schema.Schema{
			Computed:    true,
			Description: description,
			Elem:        &schema.Schema{Type: schema.TypeString, ValidateDiagFunc: refuseBlankText},
			Optional:    true,
			Type:        schema.TypeList,
		}
	}

	return map[string]*schema.Schema{
		"description": {
			Description:      "A user-friendly description of this " + kind + " account.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Optional:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: refuseDateText,
		},
		"environments": members("The IDs of the environments whose deployments can use this account. **An account without environments can be used in every environment of the space**, so `[]` opens the account instead of closing it, and the apply warns when that happens. When this is left out, the environments that Octopus holds stay. The order is not significant."),
		"name": {
			Description:      "The name of this " + kind + " account. Octopus requires it to be unique within the space, and refuses a second account of the same name with `This account name has already been used. Please choose a different name.` It can't be blank or `all`.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validateAll(refuseDateText, validation.ToDiagFunc(validation.All(
				validation.StringLenBetween(1, 200),
				validation.StringIsNotWhiteSpace,
				validation.StringNotInSlice([]string{"all"}, true),
			))),
		},
		"space_id": {
			Computed:         true,
			Description:      "The ID of the space that holds this account. Defaults to the space the provider is configured for. Changing it replaces the account. This is refused when Octopus holds `environments`, `tenants` or `tenant_tags` that the configuration does not name, because the new account would not have these limits.",
			DiffSuppressFunc: suppressCaseDifference,
			ForceNew:         true,
			Optional:         true,
			Type:             schema.TypeString,
		},
		"tenants":     members("The IDs of the tenants whose deployments can use this account. When this is left out, the tenants that Octopus holds stay. Use `[]` to remove them. An account without tenants and `tenant_tags` cannot be used for any tenant. The order is not significant."),
		"tenant_tags": members("The canonical names of tenant tags, such as `Region/APAC`. Deployments for a tenant with one of these tags can use this account. When this is left out, the tags that Octopus holds stay. Use `[]` to remove them."),
		"tenanted_deployment_participation": {
			Computed:    true,
			Description: "The kind of deployments that can use this account: with a tenant (`Tenanted`), without one (`Untenanted`) or both (`TenantedOrUntenanted`). When this is left out, `TenantedOrUntenanted` stays, and otherwise the mode is `Tenanted` with `tenants` or `tenant_tags` and `Untenanted` without. `Untenanted` removes tenants and tags that the configuration does not name, and is refused together with ones that it names. `Tenanted` needs at least one of them.",
			Optional:    true,
			Type:        schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
				"Untenanted",
				"TenantedOrUntenanted",
				"Tenanted",
			}, false)),
		},
	}
}

// getOpenIDConnectAccountSchema returns what the OpenID Connect accounts have in common.
func getOpenIDConnectAccountSchema(kind string) map[string]*schema.Schema {
	subjectKeys := func(used []string, defaults string, description string) *schema.Schema {
		attribute := getSubjectKeysSchema(description + " Valid keys are `" + strings.Join(used, "`, `") + "`. Octopus stores any other key, also one in upper case, and leaves it out of the subject, so the plan warns about it. Without a valid key it uses " + defaults + ".")
		attribute.Elem.(*schema.Schema).ValidateDiagFunc = warnAboutIgnoredSubjectKey(used, defaults)
		return attribute
	}

	attributes := getScopedAccountSchema(kind)
	maps.Copy(attributes, map[string]*schema.Schema{
		"execution_subject_keys":    subjectKeys(executionSubjectKeys, "`space`, `project`, `environment` and `tenant`", "Keys to include in the subject of the token for a deployment or runbook run. Octopus leaves out `tenant` without a tenant and `runbook` for a deployment."),
		"health_subject_keys":       subjectKeys(healthSubjectKeys, "`space`, `account` and `target`", "Keys to include in the subject of the token for a health check."),
		"account_test_subject_keys": subjectKeys(accountTestSubjectKeys, "`space` and `account`", "Keys to include in the subject of the token for an account test."),
		"custom_claims": {
			Description:      "Additional claims of the token, at most ten. A name can't be blank, one of the registered names that Octopus sets itself (`iss`, `sub`, `aud`, `exp`, `nbf`, `iat` and `jti`), contain `https://octopus.com`, or be `$id`, `$ref`, `$type`, `$values`, `%` or `#`. A value is a string, so a nested object or a list is written as JSON text. A value that is a date and time, such as `2024-01-01T00:00:00Z`, is refused because Octopus stores it in another form.",
			Optional:         true,
			Type:             schema.TypeMap,
			Elem:             &schema.Schema{Type: schema.TypeString},
			ValidateDiagFunc: validateCustomClaims,
		},
	})
	return attributes
}

// planAccountScope plans the tenants and the mode that Octopus is going to hold, and
// refuses a new space for an account that has limits the configuration does not name.
func planAccountScope(d *schema.ResourceDiff) error {
	if err := refuseLosingLimits(d, "account", "environments", "tenants", "tenant_tags"); err != nil {
		return err
	}
	return planTenantedMode(d)
}

// keepUnnamedAccountScope replaces the limits that the configuration does not name with
// what Octopus holds now. A write replaces the whole account, and the state is as old as
// the plan: an account that was limited since would be opened again.
func keepUnnamedAccountScope(config cty.Value, account accounts.IAccount, current accounts.IAccount) {
	unnamed := func(name string) bool { return configuredValue(config, name).IsNull() }
	mode := configuredValue(config, "tenanted_deployment_participation")
	untenanted := !mode.IsNull() && mode.AsString() == string(core.TenantedDeploymentModeUntenanted)

	if unnamed("environments") {
		account.SetEnvironmentIDs(current.GetEnvironmentIDs())
	}
	if unnamed("tenants") {
		account.SetTenantIDs(nil)
		if !untenanted {
			account.SetTenantIDs(current.GetTenantIDs())
		}
	}
	if unnamed("tenant_tags") {
		account.SetTenantTags(nil)
		if !untenanted {
			account.SetTenantTags(current.GetTenantTags())
		}
	}
	if mode.IsNull() {
		account.SetTenantedDeploymentMode(targetTenantedMode(current.GetTenantedDeploymentMode(), len(account.GetTenantIDs())+len(account.GetTenantTags()) > 0))
	}
}

// checkAccountTenantedMode repeats the check of the plan with the tenants that are only
// known during the apply.
func checkAccountTenantedMode(config cty.Value, account accounts.IAccount) error {
	if configuredValue(config, "tenanted_deployment_participation").IsNull() {
		return nil
	}
	return checkTenantedMode(string(account.GetTenantedDeploymentMode()), len(account.GetTenantIDs())+len(account.GetTenantTags()) > 0, true)
}

// warnAboutOpenedAccount reports an account that loses its last environment. Octopus reads
// an empty list as "every environment".
func warnAboutOpenedAccount(account accounts.IAccount, current accounts.IAccount) diag.Diagnostics {
	if len(account.GetEnvironmentIDs()) > 0 || len(current.GetEnvironmentIDs()) == 0 {
		return nil
	}
	return diag.Diagnostics{{
		Severity: diag.Warning,
		Summary:  "The account can now be used in every environment",
		Detail:   fmt.Sprintf("The account %s was limited to %s. An account without environments is not disabled: deployments to every environment of the space can use it.", current.GetID(), strings.Join(current.GetEnvironmentIDs(), ", ")),
	}}
}

// octopusDate matches the texts that Octopus reads as a date while it reads the JSON of an
// account. It stores 2024-01-01T00:00:00Z as 01/01/2024 00:00:00, in any text of the account.
var octopusDate = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?([Zz]|[+-]\d{2}(:?\d{2})?)?|/Date\([+-]?\d+([+-]\d+)?\)/)$`)

func refuseDateText(value interface{}, path cty.Path) diag.Diagnostics {
	if text, ok := value.(string); ok && octopusDate.MatchString(text) {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "The value looks like a date",
			Detail:        fmt.Sprintf("Octopus stores a text such as %q in another form, for example 01/01/2024 00:00:00. Write the date in another way.", text),
			AttributePath: path,
		}}
	}
	return nil
}

func validateAll(checks ...schema.SchemaValidateDiagFunc) schema.SchemaValidateDiagFunc {
	return func(value interface{}, path cty.Path) diag.Diagnostics {
		var diags diag.Diagnostics
		for _, check := range checks {
			diags = append(diags, check(value, path)...)
		}
		return diags
	}
}

const maximumCustomClaims = 10

var (
	reservedClaims       = []string{"iss", "sub", "aud", "exp", "nbf", "iat", "jti"}
	jsonMetadataNames    = []string{"$id", "$ref", "$type", "$values"}
	octopusClaimsAddress = regexp.MustCompile(`(?i)https?://octopus\.com`)
)

// validateCustomClaims refuses the claims that Octopus refuses, and those that it drops or
// changes without an error, so that the token does not have the claims of the configuration.
func validateCustomClaims(value interface{}, path cty.Path) diag.Diagnostics {
	claims, ok := value.(map[string]interface{})
	if !ok {
		return nil
	}

	var diags diag.Diagnostics
	refuse := func(name string, reason string) {
		diags = append(diags, diag.Diagnostic{
			Severity:      diag.Error,
			Summary:       fmt.Sprintf("The custom claim %q cannot be used", name),
			Detail:        reason,
			AttributePath: path,
		})
	}

	if len(claims) > maximumCustomClaims {
		diags = append(diags, diag.Diagnostic{
			Severity:      diag.Error,
			Summary:       fmt.Sprintf("Octopus accepts at most %d custom claims, got %d", maximumCustomClaims, len(claims)),
			AttributePath: path,
		})
	}
	for name, claim := range claims {
		switch {
		case strings.TrimSpace(name) == "":
			refuse(name, "The name must not be blank.")
		case slices.Contains(reservedClaims, name):
			refuse(name, "Octopus sets this claim itself.")
		case octopusClaimsAddress.MatchString(name):
			refuse(name, "Octopus reserves https://octopus.com for its own claims.")
		case slices.Contains(jsonMetadataNames, name):
			refuse(name, "Octopus reads this name as a part of the JSON format, and does not store the claim.")
		case name == "%" || name == "#":
			refuse(name, "Terraform providers of this kind cannot store a map with this name.")
		}
		if text, ok := claim.(string); ok && octopusDate.MatchString(text) {
			refuse(name, fmt.Sprintf("Octopus stores a date such as %q in another form, for example 01/01/2024 00:00:00. A date inside a list or an object, such as jsonencode([%q]), stays as it is.", text, text))
		}
	}
	return diags
}

// The keys that Octopus uses in the subject of a token (OidcSubjectGenerator). The
// comparison is case-sensitive.
var (
	executionSubjectKeys   = []string{"space", "project", "project-group", "runbook", "tenant", "environment", "account", "type"}
	healthSubjectKeys      = []string{"space", "target", "account", "type"}
	accountTestSubjectKeys = []string{"space", "account", "type"}
)

// warnAboutIgnoredSubjectKey is for each element of a list of subject keys.
func warnAboutIgnoredSubjectKey(used []string, defaults string) schema.SchemaValidateDiagFunc {
	return func(value interface{}, path cty.Path) diag.Diagnostics {
		if diags := refuseBlankText(value, path); diags.HasError() {
			return diags
		}
		key, ok := value.(string)
		if !ok || slices.Contains(used, key) {
			return nil
		}
		return diag.Diagnostics{{
			Severity: diag.Warning,
			Summary:  fmt.Sprintf("Octopus ignores the subject key %q", key),
			Detail: fmt.Sprintf("Octopus stores it, but leaves it out of the subject of the token, which then allows more than the configuration suggests. It only uses %s, in lower case. When no key of the list is valid, it uses %s.",
				strings.Join(used, ", "), defaults),
			AttributePath: path,
		}}
	}
}

// warnAboutEmptySubject reports lists whose keys can all be missing. The subject of the
// token is then an empty text.
func warnAboutEmptySubject(executionKeys []string, healthKeys []string) diag.Diagnostics {
	var diags diag.Diagnostics
	warn := func(attribute string, configured []string, used []string, optional []string, when string) {
		keys := slices.DeleteFunc(slices.Clone(configured), func(key string) bool { return !slices.Contains(used, key) })
		if len(keys) == 0 || slices.ContainsFunc(keys, func(key string) bool { return !slices.Contains(optional, key) }) {
			return
		}
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "The subject of the token can be empty",
			Detail:   fmt.Sprintf("%s only names %s, which Octopus leaves out %s. The token then has an empty subject. Add another key, such as space.", attribute, strings.Join(keys, " and "), when),
		})
	}
	warn("execution_subject_keys", executionKeys, executionSubjectKeys, []string{"tenant", "runbook"}, "for a deployment without a tenant")
	warn("health_subject_keys", healthKeys, healthSubjectKeys, []string{"target"}, "while it discovers targets in the cloud")
	return diags
}

// The same pattern as for the registry in octopusdeploy_framework. A value with an Octopus
// expression is only known when a step runs.
var awsRoleArn = regexp.MustCompile(`^arn:[a-z-]+:iam::\d{12}:role/\S+$`)

func warnAboutRoleArn(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	text = strings.TrimSpace(text)
	if !ok || text == "" || strings.Contains(text, "#{") || awsRoleArn.MatchString(text) {
		return nil
	}
	return diag.Diagnostics{{
		Severity:      diag.Warning,
		Summary:       "The role is not an ARN of an IAM role",
		Detail:        fmt.Sprintf("Octopus stores %q without checking it, and AWS refuses it when the account is used. The form is arn:aws:iam::<account>:role/<name>.", text),
		AttributePath: path,
	}}
}

// The AWS client in Octopus refuses a region that cannot be a part of a host name.
var awsRegion = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

func warnAboutAwsRegion(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	text = strings.TrimSpace(text)
	if !ok || text == "" || awsRegion.MatchString(text) {
		return nil
	}
	return diag.Diagnostics{{
		Severity:      diag.Warning,
		Summary:       "The region is not valid",
		Detail:        fmt.Sprintf("Octopus stores %q without checking it, and then cannot test the account. Use the name of a region, such as us-east-1.", text),
		AttributePath: path,
	}}
}

// Octopus uses this session duration when an account names none.
const defaultAwsSessionDuration = 3600

// suppressDefaultSessionDuration treats 0 as the default, because Octopus does.
func suppressDefaultSessionDuration(_, oldValue, newValue string, _ *schema.ResourceData) bool {
	return newValue == "0" && oldValue == strconv.Itoa(defaultAwsSessionDuration)
}

// readSessionDuration returns the session duration as a number. Octopus stores any text, and
// only fails when it uses it, so another text is read as 0 and reported.
func readSessionDuration(stored string) (int, diag.Diagnostics) {
	duration, err := strconv.Atoi(strings.TrimSpace(stored))
	if err != nil {
		return 0, diag.Diagnostics{{
			Severity: diag.Warning,
			Summary:  "The session duration in Octopus is not a number",
			Detail:   fmt.Sprintf("Octopus holds %q, which it cannot use. The provider reads it as 0. An apply that changes the account replaces it with the session_duration of the configuration.", stored),
		}}
	}
	return duration, nil
}
