package octopusdeploy

import (
	"fmt"
	"maps"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	uuid "github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandAzureOpenIDConnectAccount(d *schema.ResourceData) (*accounts.AzureOIDCAccount, error) {
	name := d.Get("name").(string)

	applicationID, err := uuid.Parse(d.Get("application_id").(string))
	if err != nil {
		return nil, fmt.Errorf("application_id: %w", err)
	}
	tenantID, err := uuid.Parse(d.Get("tenant_id").(string))
	if err != nil {
		return nil, fmt.Errorf("tenant_id: %w", err)
	}
	subscriptionID, err := uuid.Parse(d.Get("subscription_id").(string))
	if err != nil {
		return nil, fmt.Errorf("subscription_id: %w", err)
	}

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

	if v, ok := d.GetOk("custom_claims"); ok {
		account.CustomClaims = make(map[string]string)
		for key, value := range v.(map[string]interface{}) {
			account.CustomClaims[key] = value.(string)
		}
	}

	return account, nil
}

// Octopus uses this audience when an account names none.
const defaultAzureAudience = "api://AzureADTokenExchange"

func getAzureOpenIdConnectAccountSchema() map[string]*schema.Schema {
	attributes := getOpenIDConnectAccountSchema("Azure OpenID Connect")
	maps.Copy(attributes, getAzureSignInSchema("Octopus sends its token to this server, and uses `https://login.microsoftonline.com/` when this is left out."))
	attributes["audience"] = &schema.Schema{
		Default:          defaultAzureAudience,
		Description:      "The audience of the token, which must be equal to the audience of the federated credential in Azure. An empty value means the default. Microsoft uses `api://AzureADTokenExchangeUSGov` for Azure US Government and `api://AzureADTokenExchangeChina` for Azure China. Octopus variables such as `#{Audience}` are replaced during a deployment.",
		DiffSuppressFunc: suppressDefaultAzureAudience,
		Optional:         true,
		Type:             schema.TypeString,
		ValidateDiagFunc: refuseDateText,
	}
	return attributes
}

// suppressDefaultAzureAudience ignores the white space that Octopus removes, and treats
// an empty audience as the default, because Octopus does.
func suppressDefaultAzureAudience(_, oldValue, newValue string, _ *schema.ResourceData) bool {
	newValue = strings.TrimSpace(newValue)
	if newValue == "" {
		newValue = defaultAzureAudience
	}
	return oldValue == newValue
}

func setAzureOpenIDConnectAccount(d *schema.ResourceData, account *accounts.AzureOIDCAccount) error {
	return setAttributes(d, map[string]interface{}{
		"account_test_subject_keys": account.AccountTestSubjectKeys,
		"application_id":            account.ApplicationID.String(),
		"audience":                  account.Audience,
		"authentication_endpoint":   account.AuthenticationEndpoint,
		"azure_environment":         account.AzureEnvironment,
		"custom_claims":             account.CustomClaims,
		"description":               account.GetDescription(),
		// Octopus drops a repeated member and answers its own spelling of an ID
		"environments":                      keepOrderOfEqualSet(d.Get("environments"), account.GetEnvironmentIDs()),
		"execution_subject_keys":            account.DeploymentSubjectKeys,
		"health_subject_keys":               account.HealthCheckSubjectKeys,
		"id":                                account.GetID(),
		"name":                              account.GetName(),
		"resource_manager_endpoint":         account.ResourceManagerEndpoint,
		"space_id":                          account.GetSpaceID(),
		"subscription_id":                   account.SubscriptionID.String(),
		"tenant_id":                         account.TenantID.String(),
		"tenant_tags":                       keepOrderOfEqualSet(d.Get("tenant_tags"), account.GetTenantTags()),
		"tenanted_deployment_participation": account.GetTenantedDeploymentMode(),
		"tenants":                           keepOrderOfEqualSet(d.Get("tenants"), account.GetTenantIDs()),
	})
}
