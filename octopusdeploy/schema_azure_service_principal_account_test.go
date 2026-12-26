package octopusdeploy

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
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

func TestValidateSignInEndpoint(t *testing.T) {
	for value, expected := range map[string]string{
		"https://login.microsoftonline.com/": "",
		"https://adfs.example.com/adfs/":     "",
		"https://login.microsoftonline.com":  "warning",
		"https://adfs.example.com/adfs":      "warning",
		"https://login.example.com/?a=1":     "error",
		"http://login.microsoftonline.com/":  "error",
	} {
		requireSeverity(t, expected, validateSignInEndpoint(value, nil), value)
	}
}

func TestCheckAzureServicePrincipalPasswordDoesNotShowIt(t *testing.T) {
	require.NoError(t, checkAzureServicePrincipalPassword("2024-01-01"))
	err := checkAzureServicePrincipalPassword("2024-01-01T00:00:00Z")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "2024")
}

func TestKeepUnknownAzurePassword(t *testing.T) {
	for _, test := range []struct {
		current, planned string
		refused          bool
	}{
		{"", "", false},
		{"https://idp.example", "https://IDP.example/", false},
		{"https://idp.example/", "", false},
		{"", "https://login.microsoftonline.us/", false},
		{"", "https://idp.example/", true},
		{"https://idp.example/", "https://idp.example.evil/", true},
		{"", "https://login.microsoftonline.us.evil.example/", true},
	} {
		account := func(endpoint string, password string) *accounts.AzureServicePrincipalAccount {
			account, err := accounts.NewAzureServicePrincipalAccount("a", uuid.New(), uuid.New(), uuid.New(), core.NewSensitiveValue(password))
			require.NoError(t, err)
			account.AuthenticationEndpoint = endpoint
			return account
		}

		unknown := account(test.planned, "")
		err := keepUnknownAzurePassword(unknown, account(test.current, ""))
		require.Equal(t, test.refused, err != nil, "%+v", test)
		require.Equal(t, !test.refused, unknown.ApplicationPassword.HasValue, "%+v", test)
		require.Nil(t, unknown.ApplicationPassword.NewValue)

		// A password that Terraform knows can go anywhere.
		known := account(test.planned, "secret")
		require.NoError(t, keepUnknownAzurePassword(known, account(test.current, "")))
		require.Equal(t, "secret", *known.ApplicationPassword.NewValue)
	}
}
