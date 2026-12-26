package octopusdeploy

import (
	"fmt"
	"maps"
	"net/url"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	uuid "github.com/google/uuid"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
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
	guid := func(description string) *schema.Schema {
		return &schema.Schema{
			Description:      description + " It must be a GUID with hyphens. Case is not significant. Octopus does not check that it exists.",
			DiffSuppressFunc: suppressCaseDifference,
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsUUID),
		}
	}
	endpoint := func(description string) *schema.Schema {
		return &schema.Schema{
			Description:      description + " Required together with `azure_environment`. It must be an HTTPS URL without a user name, password, query or fragment, because Octopus adds text to the end of it.",
			Optional:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validateAzureEndpoint,
		}
	}

	attributes := getOpenIDConnectAccountSchema("Azure OpenID Connect")
	maps.Copy(attributes, map[string]*schema.Schema{
		"application_id": guid("The application (client) ID of the app registration that Octopus signs in as."),
		"audience": {
			Default:          defaultAzureAudience,
			Description:      "The audience of the token, which must be equal to the audience of the federated credential in Azure. An empty value means the default. Microsoft uses `api://AzureADTokenExchangeUSGov` for Azure US Government and `api://AzureADTokenExchangeChina` for Azure China. Octopus variables such as `#{Audience}` are replaced during a deployment.",
			DiffSuppressFunc: suppressDefaultAzureAudience,
			Optional:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: refuseDateText,
		},
		"authentication_endpoint": endpoint("The address of Microsoft Entra ID, such as `https://login.microsoftonline.us/`. Octopus sends its token to this server, and uses `https://login.microsoftonline.com/` when this is left out."),
		"azure_environment": {
			Description:  "The Azure cloud of this account: `AzureCloud`, `AzureChinaCloud`, `AzureGermanCloud` or `AzureUSGovernment`. Needs `authentication_endpoint` and `resource_manager_endpoint`, which must belong to the same cloud. The apply warns about an endpoint of another cloud. When this is left out, the next apply removes the environment that Octopus holds, and steps use `AzureCloud`.",
			Optional:     true,
			RequiredWith: []string{"authentication_endpoint", "resource_manager_endpoint"},
			Type:         schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
				"AzureCloud",
				"AzureChinaCloud",
				"AzureGermanCloud",
				"AzureUSGovernment",
			}, false)),
		},
		"id":                        getIDSchema(),
		"resource_manager_endpoint": endpoint("The address of Azure Resource Manager, such as `https://management.usgovcloudapi.net/`. Octopus uses `https://management.azure.com/` when this is left out."),
		"subscription_id":           guid("The ID of the Azure subscription."),
		"tenant_id":                 guid("The ID of the Microsoft Entra tenant that holds the app registration. This is not a tenant in Octopus."),
	})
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

// validateAzureEndpoint refuses the URLs that Octopus stores and cannot use. It adds the
// tenant ID or a scope to the text, which then ends up in the query or the fragment.
func validateAzureEndpoint(value interface{}, path cty.Path) diag.Diagnostics {
	if text, ok := value.(string); ok && strings.ContainsAny(text, "@?#\\ \t\r\n") {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "An endpoint cannot be used",
			Detail:        "authentication_endpoint and resource_manager_endpoint must not have a user name, a password, a query, a fragment, a backslash or white space. Octopus adds the tenant ID or a scope to the end of the text.",
			AttributePath: path,
		}}
	}
	return validation.ToDiagFunc(validation.IsURLWithHTTPS)(value, path)
}

// The clouds of the hosts that Octopus and Microsoft document. AzureCloud is what steps
// use when an account names no environment.
var azureCloudOfHost = map[string]string{
	"login.microsoftonline.com":        "AzureCloud",
	"login.windows.net":                "AzureCloud",
	"management.azure.com":             "AzureCloud",
	"login.chinacloudapi.cn":           "AzureChinaCloud",
	"login.partner.microsoftonline.cn": "AzureChinaCloud",
	"management.chinacloudapi.cn":      "AzureChinaCloud",
	"login.microsoftonline.de":         "AzureGermanCloud",
	"management.microsoftazure.de":     "AzureGermanCloud",
	"login.microsoftonline.us":         "AzureUSGovernment",
	"management.usgovcloudapi.net":     "AzureUSGovernment",
}

// warnAboutOtherAzureCloud reports an endpoint that belongs to another cloud than the
// account. Octopus stores any combination, and only the sign-in fails.
func warnAboutOtherAzureCloud(account *accounts.AzureOIDCAccount) diag.Diagnostics {
	cloud := account.AzureEnvironment
	if cloud == "" {
		cloud = "AzureCloud"
	}
	var diags diag.Diagnostics
	for _, endpoint := range []struct{ attribute, address string }{
		{"authentication_endpoint", account.AuthenticationEndpoint},
		{"resource_manager_endpoint", account.ResourceManagerEndpoint},
	} {
		address, err := url.Parse(endpoint.address)
		if err != nil {
			continue
		}
		if other, known := azureCloudOfHost[strings.ToLower(address.Hostname())]; known && other != cloud {
			diags = append(diags, diag.Diagnostic{
				Severity: diag.Warning,
				Summary:  fmt.Sprintf("%s belongs to another Azure cloud", endpoint.attribute),
				Detail:   fmt.Sprintf("The host %s belongs to %s, but steps use %s with this account. Set azure_environment and both endpoints to the same cloud.", address.Hostname(), other, cloud),
			})
		}
	}
	return diags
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
