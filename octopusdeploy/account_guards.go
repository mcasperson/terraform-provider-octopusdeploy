package octopusdeploy

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// The guards in this file fit every SDK account that is limited to environments and
// tenants. So far only the AWS OpenID Connect account uses them.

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
