package octopusdeploy

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	uuid "github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
)

func TestExpandAzureServicePrincipalAccountCarriesAzureEnvironment(t *testing.T) {
	data := schema.TestResourceDataRaw(t, getAzureServicePrincipalAccountSchema(), map[string]interface{}{
		"name":                      "an Azure service principal account",
		"application_id":            "11111111-1111-1111-1111-111111111111",
		"tenant_id":                 "22222222-2222-2222-2222-222222222222",
		"subscription_id":           "33333333-3333-3333-3333-333333333333",
		"password":                  "Password01!",
		"azure_environment":         "AzureUSGovernment",
		"authentication_endpoint":   "https://login.microsoftonline.us/",
		"resource_manager_endpoint": "https://management.usgovcloudapi.net/",
	})

	account, err := expandAzureServicePrincipalAccount(data)
	require.NoError(t, err)
	require.Equal(t, "AzureUSGovernment", account.AzureEnvironment)
	require.Equal(t, "https://login.microsoftonline.us/", account.AuthenticationEndpoint)
	require.Equal(t, "https://management.usgovcloudapi.net/", account.ResourceManagerEndpoint)
}

func TestExpandAzureServicePrincipalAccountReturnsConstructorError(t *testing.T) {
	data := schema.TestResourceDataRaw(t, getAzureServicePrincipalAccountSchema(), map[string]interface{}{
		"name":            "",
		"application_id":  uuid.New().String(),
		"tenant_id":       uuid.New().String(),
		"subscription_id": uuid.New().String(),
		"password":        "Password01!",
	})

	account, err := expandAzureServicePrincipalAccount(data)
	require.Error(t, err)
	require.Nil(t, account)
}

func TestAsAzureServicePrincipalAccountRejectsAnotherAccountType(t *testing.T) {
	account, err := accounts.NewUsernamePasswordAccount("a username and password account")
	require.NoError(t, err)
	account.SetID("Accounts-1")

	typed, err := internal.AsAccount[*accounts.AzureServicePrincipalAccount](account)
	require.Error(t, err)
	require.Nil(t, typed)
	require.Contains(t, err.Error(), "Accounts-1 is a UsernamePassword account, which this resource cannot manage")
}
