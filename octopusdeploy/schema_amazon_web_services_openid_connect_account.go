package octopusdeploy

import (
	"strconv"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func expandAmazonWebServicesOpenIDConnectAccount(d *schema.ResourceData) (*accounts.AwsOIDCAccount, error) {
	name := d.Get("name").(string)
	roleArn := d.Get("role_arn").(string)

	account, err := accounts.NewAwsOIDCAccount(name, roleArn)
	if err != nil {
		// the client constructor answers a nil account for a name or role ARN it
		// refuses, so the error must be returned before the account is touched
		return nil, err
	}
	account.ID = d.Id()

	if v, ok := d.GetOk("description"); ok {
		account.Description = v.(string)
	}

	if v, ok := d.GetOk("environments"); ok {
		account.EnvironmentIDs = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("space_id"); ok {
		account.SpaceID = v.(string)
	}

	if v, ok := d.GetOk("tenanted_deployment_participation"); ok {
		account.TenantedDeploymentMode = core.TenantedDeploymentMode(v.(string))
	}

	if v, ok := d.GetOk("tenant_tags"); ok {
		account.TenantTags = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("tenants"); ok {
		account.TenantIDs = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("execution_subject_keys"); ok {
		account.DeploymentSubjectKeys = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("health_subject_keys"); ok {
		account.HealthCheckSubjectKeys = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("account_test_subject_keys"); ok {
		account.AccountTestSubjectKeys = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("region"); ok {
		account.Region = v.(string)
	}

	if v, ok := d.GetOk("session_duration"); ok {
		account.SessionDuration = strconv.Itoa(v.(int))
	}

	if v, ok := d.GetOk("custom_claims"); ok {
		account.CustomClaims = make(map[string]string)
		for key, value := range v.(map[string]interface{}) {
			account.CustomClaims[key] = value.(string)
		}
	}

	return account, nil
}

func getAmazonWebServicesOpenIDConnectAccountSchema() map[string]*schema.Schema {
	members := func(description string) *schema.Schema {
		return &schema.Schema{
			Computed:    true,
			Description: description,
			Elem:        &schema.Schema{Type: schema.TypeString, ValidateDiagFunc: refuseBlankText},
			Optional:    true,
			Type:        schema.TypeList,
		}
	}
	subjectKeys := func(used []string, defaults string, description string) *schema.Schema {
		attribute := getSubjectKeysSchema(description + " Valid keys are `" + strings.Join(used, "`, `") + "`. Octopus stores any other key, also one in upper case, and leaves it out of the subject, so the plan warns about it. Without a valid key it uses " + defaults + ".")
		attribute.Elem.(*schema.Schema).ValidateDiagFunc = warnAboutIgnoredSubjectKey(used, defaults)
		return attribute
	}

	return map[string]*schema.Schema{
		"description": {
			Description:      "A user-friendly description of this AWS OIDC account.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Optional:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: refuseDateText,
		},
		"environments": members("The IDs of the environments whose deployments can use this account. **An account without environments can be used in every environment of the space**, so `[]` opens the account instead of closing it, and the apply warns when that happens. When this is left out, the environments that Octopus holds stay. The order is not significant."),
		"name": {
			Description:      "The name of this AWS OIDC account. Octopus requires it to be unique within the space, and refuses a second account of the same name with `This account name has already been used. Please choose a different name.` It can't be blank or `all`.",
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
		"execution_subject_keys":    subjectKeys(executionSubjectKeys, "`space`, `project`, `environment` and `tenant`", "Keys to include in the subject of the token for a deployment or runbook run. Octopus leaves out `tenant` without a tenant and `runbook` for a deployment."),
		"health_subject_keys":       subjectKeys(healthSubjectKeys, "`space`, `account` and `target`", "Keys to include in the subject of the token for a health check."),
		"account_test_subject_keys": subjectKeys(accountTestSubjectKeys, "`space` and `account`", "Keys to include in the subject of the token for an account test."),
		"region": {
			Description:      "The AWS region that Octopus uses to test this account, which is `us-east-1` when this is left out. Octopus stores it without checking it, and trims surrounding whitespace. The plan warns about a value that cannot be a region.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Optional:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validateAll(refuseDateText, warnAboutAwsRegion),
		},
		"role_arn": {
			Description:      "The Amazon Resource Name (ARN) of the role that Octopus assumes with the OpenID Connect token it mints, such as `arn:aws:iam::123456789012:role/octopus`. It must not be blank. Octopus does not check the form, so the plan warns about a value that is not the ARN of a role. Octopus trims surrounding whitespace.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validateAll(refuseDateText, warnAboutRoleArn, validation.ToDiagFunc(validation.StringIsNotWhiteSpace)),
		},
		"session_duration": {
			Default:          defaultAwsSessionDuration,
			Description:      "The duration, in seconds, of the role session. `0` means the default. Octopus stores any value and only uses it when it assumes the role. AWS accepts 900 to 43200 seconds, up to the maximum of the role, so the plan warns about other values.",
			DiffSuppressFunc: suppressDefaultSessionDuration,
			Optional:         true,
			Type:             schema.TypeInt,
			ValidateDiagFunc: validateAwsSessionDuration,
		},
		"custom_claims": {
			Description:      "Additional claims of the token, at most ten. A name can't be blank, one of the registered names that Octopus sets itself (`iss`, `sub`, `aud`, `exp`, `nbf`, `iat` and `jti`), contain `https://octopus.com`, or be `$id`, `$ref`, `$type`, `$values`, `%` or `#`. A value is a string, so a nested object or a list is written as JSON text. A value that is a date and time, such as `2024-01-01T00:00:00Z`, is refused because Octopus stores it in another form.",
			Optional:         true,
			Type:             schema.TypeMap,
			Elem:             &schema.Schema{Type: schema.TypeString},
			ValidateDiagFunc: validateCustomClaims,
		},
	}
}

func setAmazonWebServicesOpenIDConnectAccount(d *schema.ResourceData, account *accounts.AwsOIDCAccount) diag.Diagnostics {
	sessionDuration, diags := readSessionDuration(account.SessionDuration)
	if err := setAttributes(d, map[string]interface{}{
		"account_test_subject_keys": account.AccountTestSubjectKeys,
		"custom_claims":             account.CustomClaims,
		"description":               account.GetDescription(),
		// Octopus drops a repeated member and answers its own spelling of an ID
		"environments":                      keepOrderOfEqualSet(d.Get("environments"), account.GetEnvironmentIDs()),
		"execution_subject_keys":            account.DeploymentSubjectKeys,
		"health_subject_keys":               account.HealthCheckSubjectKeys,
		"name":                              account.GetName(),
		"region":                            account.Region,
		"role_arn":                          account.RoleArn,
		"session_duration":                  sessionDuration,
		"space_id":                          account.GetSpaceID(),
		"tenant_tags":                       keepOrderOfEqualSet(d.Get("tenant_tags"), account.GetTenantTags()),
		"tenanted_deployment_participation": account.GetTenantedDeploymentMode(),
		"tenants":                           keepOrderOfEqualSet(d.Get("tenants"), account.GetTenantIDs()),
	}); err != nil {
		return append(diags, diag.FromErr(err)...)
	}
	return diags
}
