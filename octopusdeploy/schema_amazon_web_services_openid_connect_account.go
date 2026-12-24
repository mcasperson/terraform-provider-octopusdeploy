package octopusdeploy

import (
	"context"
	"fmt"
	"strconv"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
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
	return map[string]*schema.Schema{
		"description": {
			Description:      "A user-friendly description of this AWS OIDC account.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Optional:         true,
			Type:             schema.TypeString,
		},
		"environments": getEnvironmentsSchema(),
		"name": {
			Description:      "The name of this AWS OIDC account. Octopus requires it to be unique within the space, and refuses a second account of the same name with `This account name has already been used. Please choose a different name.` It can't be blank or `all`.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.All(
				validation.StringLenBetween(1, 200),
				validation.StringIsNotWhiteSpace,
				validation.StringNotInSlice([]string{"all"}, true),
			)),
		},
		"space_id": {
			Computed:         true,
			Description:      "The ID of the space that holds this account. Defaults to the space the provider is configured for. Changing it replaces the account.",
			DiffSuppressFunc: suppressCaseDifference,
			ForceNew:         true,
			Optional:         true,
			Type:             schema.TypeString,
		},
		"tenants":     getTenantsSchema(),
		"tenant_tags": getTenantTagsSchema(),
		"tenanted_deployment_participation": {
			Computed:    true,
			Description: "The tenanted deployment mode of the resource. Valid account types are `Untenanted`, `TenantedOrUntenanted`, or `Tenanted`. An account scoped to tenants or tenant tags cannot be `Untenanted`: Octopus rewrites the mode without reporting an error - to `Tenanted` when the account was `Untenanted`, otherwise to whatever mode it already had - so such a configuration never reaches an empty plan. `Tenanted` with neither tenants nor tenant tags is refused with `You must associate this item with tenants to use Tenanted deployment mode.`",
			Optional:    true,
			Type:        schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
				"Untenanted",
				"TenantedOrUntenanted",
				"Tenanted",
			}, false)),
		},
		"execution_subject_keys":    getSubjectKeysSchema("Keys to include in a deployment or runbook. Valid options are `space`, `environment`, `project`, `tenant`, `runbook`, `account`, `type`. Octopus does not check them, so a name outside that set is stored as written and only matters when the token is minted."),
		"health_subject_keys":       getSubjectKeysSchema("Keys to include in a health check. Valid options are `space`, `account`, `target`, `type`. Octopus does not check them, so a name outside that set is stored as written and only matters when the token is minted."),
		"account_test_subject_keys": getSubjectKeysSchema("Keys to include in an account test. Valid options are: `space`, `account`, `type`. Octopus does not check them, so a name outside that set is stored as written and only matters when the token is minted."),
		"region": {
			Description:      "The AWS region for this account. Octopus stores it without checking it against any list of regions (`not-a-region` is accepted), and trims surrounding whitespace.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Optional:         true,
			Type:             schema.TypeString,
		},
		"role_arn": {
			Description:      "The Amazon Resource Name (ARN) of the role that Octopus assumes with the OpenID Connect token it mints. Octopus requires a value, refusing an empty one with `Role ARN is required and must match the Role ARN format 'arn:aws:iam::{sourceAccountId}:role/{roleName}'.`, but it checks the text against no AWS ARN grammar, and trims surrounding whitespace.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
		"session_duration": {
			Description: "The duration, in seconds, of the role session. Octopus keeps this as text and applies its own default of 3600 when the account is created without one, which is also what writing `0` does. The value is never range-checked here - Octopus parses it only when it assumes the role - so a duration AWS rejects only fails during a deployment.",
			Required:    false,
			Optional:    true,
			Type:        schema.TypeInt,
		},
		"custom_claims": {
			Description: "Additional custom claims. Octopus accepts at most ten, refusing more with `Custom claims must be 10 or fewer.` A claim name may not be a JSON Web Token registered name - `iss`, `sub`, `aud`, `exp`, `nbf`, `iat` or `jti` - which it refuses with `Custom claims cannot use the reserved claim name sub`, and may not sit in the namespace it reserves for itself, refused with `Custom claims cannot contain the restricted namespace https://octopus.com`. A value is a string, so a nested object or a list is written as JSON text.",
			Optional:    true,
			Type:        schema.TypeMap,
			Elem:        &schema.Schema{Type: schema.TypeString},
		},
	}
}

func setAmazonWebServicesOpenIDConnectAccount(ctx context.Context, d *schema.ResourceData, account *accounts.AwsOIDCAccount) error {
	if err := setAttributes(d, map[string]interface{}{
		"description":                       account.GetDescription(),
		"name":                              account.GetName(),
		"region":                            account.Region,
		"space_id":                          account.GetSpaceID(),
		"tenanted_deployment_participation": account.GetTenantedDeploymentMode(),
		"role_arn":                          account.RoleArn,
	}); err != nil {
		return err
	}
	// Octopus answers the session duration as text while the attribute is a number,
	// so the string has to be converted before it is stored - handing it over as-is
	// makes the SDK panic. It is only written when the configuration names a
	// duration, because a configuration that omits one lets Octopus apply its own
	// default, which Terraform cannot then hold without planning it back.
	if _, ok := d.GetOk("session_duration"); ok {
		if duration, err := strconv.Atoi(account.SessionDuration); err == nil {
			if err := d.Set("session_duration", duration); err != nil {
				return err
			}
		}
	}

	// Octopus drops a repeated member and answers its own spelling of an ID
	if err := d.Set("environments", keepOrderOfEqualSet(d.Get("environments"), account.GetEnvironmentIDs())); err != nil {
		return fmt.Errorf("error setting environments: %s", err)
	}

	if err := d.Set("tenants", keepOrderOfEqualSet(d.Get("tenants"), account.GetTenantIDs())); err != nil {
		return fmt.Errorf("error setting tenants: %s", err)
	}

	if err := d.Set("tenant_tags", keepOrderOfEqualSet(d.Get("tenant_tags"), account.GetTenantTags())); err != nil {
		return fmt.Errorf("error setting tenant_tags: %s", err)
	}

	if err := d.Set("execution_subject_keys", account.DeploymentSubjectKeys); err != nil {
		return fmt.Errorf("error setting execution_subject_keys: %s", err)
	}

	if err := d.Set("health_subject_keys", account.HealthCheckSubjectKeys); err != nil {
		return fmt.Errorf("error setting health_subject_keys: %s", err)
	}

	if err := d.Set("account_test_subject_keys", account.AccountTestSubjectKeys); err != nil {
		return fmt.Errorf("error setting account_test_subject_keys: %s", err)
	}

	if err := d.Set("custom_claims", account.CustomClaims); err != nil {
		return fmt.Errorf("error setting custom_claims: %s", err)
	}

	return nil
}
