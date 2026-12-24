package octopusdeploy

import (
	"context"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	uuid "github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func expandAzureOpenIDConnectAccount(d *schema.ResourceData) (*accounts.AzureOIDCAccount, error) {
	name := d.Get("name").(string)

	applicationID, _ := uuid.Parse(d.Get("application_id").(string))
	tenantID, _ := uuid.Parse(d.Get("tenant_id").(string))
	subscriptionID, _ := uuid.Parse(d.Get("subscription_id").(string))

	account, err := accounts.NewAzureOIDCAccount(name, subscriptionID, tenantID, applicationID)
	if err != nil {
		// the client answers a nil account for values it refuses
		return nil, err
	}
	account.ID = d.Id()

	if v, ok := d.GetOk("audience"); ok {
		account.Audience = v.(string)
	}

	if v, ok := d.GetOk("authentication_endpoint"); ok {
		account.AuthenticationEndpoint = v.(string)
	}

	// Octopus reads the isolated cloud from this field alone - it contributes
	// Octopus.Action.Azure.Environment only when the account names one - so a
	// configured value that never travels leaves every plan asking for it.
	if v, ok := d.GetOk("azure_environment"); ok {
		account.AzureEnvironment = v.(string)
	}

	if v, ok := d.GetOk("description"); ok {
		account.SetDescription(v.(string))
	}

	if v, ok := d.GetOk("environments"); ok {
		account.EnvironmentIDs = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("name"); ok {
		account.SetName(v.(string))
	}

	if v, ok := d.GetOk("resource_manager_endpoint"); ok {
		account.ResourceManagerEndpoint = v.(string)
	}

	if v, ok := d.GetOk("space_id"); ok {
		account.SetSpaceID(v.(string))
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

	return account, nil
}

func getAzureOpenIdConnectAccountSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"account_test_subject_keys": getSubjectKeysSchema("Keys to include in an account test. Valid options are: `space`, `account`, `type`. Octopus does not check them, so a name outside that set is stored as written and only matters when the token is minted."),
		"application_id": {
			Description:      "The application (client) ID of the app registration that Octopus federates with. Octopus requires a GUID and refuses anything else with `Application ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'.`, and trims the value as it maps the request.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsUUID),
		},
		"audience": {
			Computed:    true,
			Description: "Federated credentials audience, this value is used to establish a connection between external workload identities and Microsoft Entra ID. Octopus defaults it to `api://AzureADTokenExchange` when the account names none and always reports a value, so writing an empty string does not clear it - the default comes back.",
			Optional:    true,
			Type:        schema.TypeString,
		},
		"authentication_endpoint": {
			Description:      "The authentication endpoint URI for this resource. Octopus requires it whenever an Azure environment is named, refusing its absence with `Active Directory Endpoint Base Uri can't be empty if an isolated Azure Environment was selected`. It trims the value and accepts any URI, while this provider insists on HTTPS. While the account holds an Azure environment, Octopus also refuses a write that leaves either endpoint out, so both have to stay in the configuration.",
			Optional:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsURLWithHTTPS),
		},
		"azure_environment": {
			Computed:    true,
			Description: "The Azure environment associated with this resource. Valid Azure environments are `AzureCloud`, `AzureChinaCloud`, `AzureGermanCloud`, or `AzureUSGovernment`. Naming one makes Octopus require both `authentication_endpoint` and `resource_manager_endpoint`, and contributes `Octopus.Action.Azure.Environment` to deployments; Octopus checks the name against no list of its own, so only this provider rejects a misspelling. Removing it from the configuration changes nothing - Octopus keeps the stored name, which this resource cannot clear - and while it holds one, Octopus refuses a write that names either endpoint as empty.",
			Optional:    true,
			Type:        schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
				"AzureCloud",
				"AzureChinaCloud",
				"AzureGermanCloud",
				"AzureUSGovernment",
			}, false)),
		},
		"description":  getDescriptionSchema("Azure OpenID Connect account"),
		"environments": getEnvironmentsSchema(),
		"id":           getIDSchema(),
		"name": {
			Description:      "The name of this Azure OpenID Connect account. Octopus requires it to be unique within the space, refusing a duplicate with `This account name has already been used. Please choose a different name.`, and no longer than 200 characters, refusing a longer one with `Name is too long. Maximum length is 200 characters.` It trims surrounding whitespace, so a padded name is stored trimmed and the configuration never plans empty.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringLenBetween(1, 200)),
		},
		"resource_manager_endpoint": {
			Description:      "The resource manager endpoint URI for this resource. Octopus requires it whenever an Azure environment is named, refusing its absence with `Resource Management Endpoint Base Uri can't be empty if an isolated Azure Environment was selected`. It trims the value and accepts any URI, while this provider insists on HTTPS. While the account holds an Azure environment, Octopus also refuses a write that leaves either endpoint out, so both have to stay in the configuration.",
			Optional:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsURLWithHTTPS),
		},
		"space_id": getSpaceIDSchema(),
		"subscription_id": {
			Description:      "The subscription ID of this resource. Octopus requires a GUID and refuses anything else with `Subscription ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'.`, and trims the value as it maps the request.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsUUID),
		},
		"tenanted_deployment_participation": {
			Computed:    true,
			Description: "The tenanted deployment mode of the resource. Valid account types are `Untenanted`, `TenantedOrUntenanted`, or `Tenanted`. An account scoped to tenants or tenant tags cannot be `Untenanted`: Octopus rewrites the mode to `Tenanted` without reporting an error, so such a configuration never reaches an empty plan. `Tenanted` with neither tenants nor tenant tags is refused with `You must associate this item with tenants to use Tenanted deployment mode.`",
			Optional:    true,
			Type:        schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
				"Untenanted",
				"TenantedOrUntenanted",
				"Tenanted",
			}, false)),
		},
		"tenants": getTenantsSchema(),
		"tenant_id": {
			Description:      "The tenant ID of this resource. Octopus requires a GUID and refuses anything else with `Tenant ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'.`, and trims the value as it maps the request.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsUUID),
		},
		"tenant_tags":            getTenantTagsSchema(),
		"execution_subject_keys": getSubjectKeysSchema("Keys to include in a deployment or runbook. Valid options are `space`, `environment`, `project`, `tenant`, `runbook`, `account`, `type`. Octopus does not check them, so a name outside that set is stored as written and only matters when the token is minted."),
		"health_subject_keys":    getSubjectKeysSchema("Keys to include in a health check. Valid options are `space`, `account`, `target`, `type`. Octopus does not check them, so a name outside that set is stored as written and only matters when the token is minted."),
	}
}

func setAzureOpenIDConnectAccount(ctx context.Context, d *schema.ResourceData, account *accounts.AzureOIDCAccount) error {
	if err := setAttributes(d, map[string]interface{}{
		"application_id":                    account.ApplicationID.String(),
		"authentication_endpoint":           account.AuthenticationEndpoint,
		"azure_environment":                 account.AzureEnvironment,
		"description":                       account.GetDescription(),
		"id":                                account.GetID(),
		"name":                              account.GetName(),
		"resource_manager_endpoint":         account.ResourceManagerEndpoint,
		"space_id":                          account.GetSpaceID(),
		"subscription_id":                   account.SubscriptionID.String(),
		"tenanted_deployment_participation": account.GetTenantedDeploymentMode(),
		"tenant_id":                         account.TenantID.String(),
		"audience":                          account.Audience,
	}); err != nil {
		return err
	}

	if err := d.Set("environments", account.GetEnvironmentIDs()); err != nil {
		return fmt.Errorf("error setting environments: %s", err)
	}

	if err := d.Set("tenants", account.GetTenantIDs()); err != nil {
		return fmt.Errorf("error setting tenants: %s", err)
	}

	if err := d.Set("tenant_tags", account.TenantTags); err != nil {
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

	return nil
}
