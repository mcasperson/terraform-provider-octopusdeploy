package octopusdeploy

import (
	"maps"
	"strconv"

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
	attributes := getOpenIDConnectAccountSchema("AWS OIDC")
	maps.Copy(attributes, map[string]*schema.Schema{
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
	})
	return attributes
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
