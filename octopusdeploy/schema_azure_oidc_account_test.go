package octopusdeploy

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestValidateAzureEndpoint(t *testing.T) {
	for value, expected := range map[string]string{
		"https://login.microsoftonline.com/":    "",
		"https://login.microsoftonline.com":     "",
		"https://adfs.example.com:8443/adfs/":   "",
		"https://management.azure.com/.default": "",
		"http://login.microsoftonline.com/":     "error",
		"https://u:p@login.example.com/":        "error",
		"https://login.example.com/?a=1":        "error",
		"https://login.example.com/#a":          "error",
		"https://login.example.com/a b/":        "error",
		"https://login.example.com/\n":          "error",
		`https:\\login.example.com`:             "error",
		"https:///":                             "error",
		"":                                      "error",
	} {
		requireSeverity(t, expected, validateAzureEndpoint(value, nil), value)
	}
}

func TestSuppressDefaultAzureAudience(t *testing.T) {
	require.True(t, suppressDefaultAzureAudience("", defaultAzureAudience, " ", nil))
	require.True(t, suppressDefaultAzureAudience("", "api://x", " api://x ", nil))
	require.False(t, suppressDefaultAzureAudience("", "api://x", "", nil))
	// A new account has no audience yet, and the plan has to show it.
	require.False(t, suppressDefaultAzureAudience("", "", defaultAzureAudience, nil))
}

func TestWarnAboutOtherAzureCloud(t *testing.T) {
	for _, test := range []struct {
		environment, authentication, resourceManager string
		warnings                                     int
	}{
		{"", "", "", 0},
		{"", "https://login.microsoftonline.com/", "https://management.azure.com/", 0},
		{"", "https://login.microsoftonline.us/", "", 1},
		{"AzureUSGovernment", "https://LOGIN.microsoftonline.us", "https://management.usgovcloudapi.net/", 0},
		{"AzureChinaCloud", "https://login.microsoftonline.com/", "https://management.azure.com/", 2},
		{"AzureCloud", "https://proxy.example.com/", "https://proxy.example.com/", 0},
	} {
		account, err := accounts.NewAzureOIDCAccount("a", uuid.New(), uuid.New(), uuid.New())
		require.NoError(t, err)
		account.AzureEnvironment = test.environment
		account.AuthenticationEndpoint = test.authentication
		account.ResourceManagerEndpoint = test.resourceManager
		require.Len(t, warnAboutOtherAzureCloud(account), test.warnings, "%+v", test)
	}
}
