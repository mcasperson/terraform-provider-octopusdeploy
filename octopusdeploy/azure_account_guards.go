package octopusdeploy

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// getAzureSignInSchema returns what the accounts that sign in to Microsoft Entra ID have in
// common. The text says what Octopus sends to the authentication endpoint.
func getAzureSignInSchema(authentication string) map[string]*schema.Schema {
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

	return map[string]*schema.Schema{
		"application_id":          guid("The application (client) ID of the app registration that Octopus signs in as."),
		"authentication_endpoint": endpoint("The address of Microsoft Entra ID, such as `https://login.microsoftonline.us/`. " + authentication),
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
	}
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
func warnAboutOtherAzureCloud(cloud string, authenticationEndpoint string, resourceManagerEndpoint string) diag.Diagnostics {
	if cloud == "" {
		cloud = "AzureCloud"
	}
	var diags diag.Diagnostics
	for _, endpoint := range []struct{ attribute, address string }{
		{"authentication_endpoint", authenticationEndpoint},
		{"resource_manager_endpoint", resourceManagerEndpoint},
	} {
		host := azureHost(endpoint.address)
		if other, known := azureCloudOfHost[host]; known && other != cloud {
			diags = append(diags, diag.Diagnostic{
				Severity: diag.Warning,
				Summary:  fmt.Sprintf("%s belongs to another Azure cloud", endpoint.attribute),
				Detail:   fmt.Sprintf("The host %s belongs to %s, but steps use %s with this account. Set azure_environment and both endpoints to the same cloud.", host, other, cloud),
			})
		}
	}
	return diags
}

func azureHost(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}
