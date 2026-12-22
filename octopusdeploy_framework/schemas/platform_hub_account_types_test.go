package schemas

import (
	"testing"

	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/stretchr/testify/require"
)

// The shared testableSchemas list in schema_test.go is not extended here so that
// parallel changes to it do not conflict; the same checks are run directly.
func TestPlatformHubAccountTypeSchemasUseCorrectTypes(t *testing.T) {
	for _, schema := range []EntitySchema{PlatformHubAzureSubscriptionAccountSchema{}, PlatformHubGcpOpenIDConnectAccountSchema{}} {
		resourceTest(t, schema)
		datasourceTest(t, schema)
	}
}

func TestPlatformHubAccountTypeObjectTypesMatchDatasourceSchemas(t *testing.T) {
	azure, ok := PlatformHubAzureSubscriptionAccountSchema{}.GetDatasourceSchema().Attributes["platform_hub_azure_subscription_accounts"].(datasourceSchema.ListNestedAttribute)
	require.True(t, ok)
	require.Len(t, azure.NestedObject.Attributes, len(PlatformHubAzureSubscriptionAccountObjectType()))
	for name := range PlatformHubAzureSubscriptionAccountObjectType() {
		require.Contains(t, azure.NestedObject.Attributes, name)
	}
	require.NotContains(t, azure.NestedObject.Attributes, "certificate")

	gcp, ok := PlatformHubGcpOpenIDConnectAccountSchema{}.GetDatasourceSchema().Attributes["platform_hub_gcp_openid_connect_accounts"].(datasourceSchema.ListNestedAttribute)
	require.True(t, ok)
	require.Len(t, gcp.NestedObject.Attributes, len(PlatformHubGcpOpenIDConnectAccountObjectType()))
	for name := range PlatformHubGcpOpenIDConnectAccountObjectType() {
		require.Contains(t, gcp.NestedObject.Attributes, name)
	}
}

func TestPlatformHubAccountTypeResourceSchemas(t *testing.T) {
	azure := PlatformHubAzureSubscriptionAccountSchema{}.GetResourceSchema()
	require.Len(t, azure.Attributes, 10)
	require.True(t, azure.Attributes["certificate"].IsSensitive())
	require.True(t, azure.Attributes["certificate_thumbprint"].IsComputed())
	require.False(t, azure.Attributes["certificate_thumbprint"].IsOptional())

	gcp := PlatformHubGcpOpenIDConnectAccountSchema{}.GetResourceSchema()
	require.Len(t, gcp.Attributes, 10)
	// Platform Hub accounts belong to the instance, so they carry no space or
	// environment and tenant scoping.
	for _, name := range []string{"space_id", "environments", "tenants", "tenant_tags", "tenanted_deployment_participation"} {
		require.NotContains(t, azure.Attributes, name)
		require.NotContains(t, gcp.Attributes, name)
	}
}

func TestAzureSubscriptionIDPattern(t *testing.T) {
	require.True(t, azureSubscriptionIDPattern.MatchString("00000000-0000-0000-0000-000000000001"))
	require.True(t, azureSubscriptionIDPattern.MatchString("ABCDEF01-2345-6789-abcd-ef0123456789"))
	require.False(t, azureSubscriptionIDPattern.MatchString("not-a-guid"))
	require.False(t, azureSubscriptionIDPattern.MatchString("00000000000000000000000000000001"))
}
