package octopusdeploy_framework

import (
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// These cases are what Octopus answered for each name.
func TestGeneratedCertificateNameProblem(t *testing.T) {
	for name, refused := range map[string]bool{
		strings.Repeat("x", 47): false,
		strings.Repeat("x", 48): true,
		strings.Repeat("é", 47): false,
		strings.Repeat("😀", 24): true, // 48 UTF-16 units
		"Production, EU":        true,
		"a+b":                   true,
		`a"b`:                   true,
		`a\b`:                   true,
		"a=b;c <d> #1":          false,
	} {
		require.Equal(t, refused, generatedCertificateNameProblem(name) != "", name)
	}
}

func TestSameThumbprint(t *testing.T) {
	require.True(t, sameThumbprint("45:b5:be", "45B5BE"))
	require.True(t, sameThumbprint(" 45 b5 be\n", "45B5BE"))
	require.False(t, sameThumbprint("45B5BF", "45B5BE"))
	require.NoError(t, checkCertificateThumbprint(types.StringNull(), "45B5BE"))
	require.Error(t, checkCertificateThumbprint(types.StringValue("AA"), "45B5BE"))
}

// The test framework cannot check warnings.
func TestAzureSubscriptionAccountWarnsAboutAnotherCloud(t *testing.T) {
	for _, test := range []struct {
		cloud, endpoint, suffix string
		warnings                int
	}{
		{"AzureUSGovernment", "https://management.core.usgovcloudapi.net/", "core.usgovcloudapi.net", 0},
		{"AzureUSGovernment", "https://MANAGEMENT.core.windows.net", "core.windows.net", 2},
		{"AzureChinaCloud", "https://management.core.chinacloudapi.cn/", "core.cloudapi.de", 1},
		{"AzureCloud", "https://proxy.example.org/", "storage.example.org", 0},
		{"", "", "", 0},
	} {
		response := frameworkresource.ModifyPlanResponse{}
		warnAboutOtherAzureSubscriptionCloud(schemas.AzureSubscriptionAccountModel{
			AzureEnvironment:      types.StringValue(test.cloud),
			ManagementEndpoint:    types.StringValue(test.endpoint),
			StorageEndpointSuffix: types.StringValue(test.suffix),
		}, &response)
		require.Equal(t, test.warnings, response.Diagnostics.WarningsCount(), "%+v", test)
	}
}
