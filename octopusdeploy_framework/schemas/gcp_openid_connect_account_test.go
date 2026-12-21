package schemas

import (
	"testing"

	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/stretchr/testify/require"
)

func TestValidateOpenIDConnectCustomClaimName(t *testing.T) {
	// The claims the token Octopus mints carries itself, and the namespace
	// Octopus writes its own claims into, are rejected here because the server
	// answers them with a server error rather than a validation message.
	for _, reserved := range []string{"iss", "sub", "aud", "exp", "nbf", "iat", "jti"} {
		require.Contains(t, ValidateOpenIDConnectCustomClaimName(reserved), "reserved claim name")
	}

	require.Contains(t, ValidateOpenIDConnectCustomClaimName(OpenIDConnectClaimNamespace+"/claims/team"), "namespace")
	require.Contains(t, ValidateOpenIDConnectCustomClaimName("HTTPS://octopus.com/claims/team"), "namespace")

	require.Empty(t, ValidateOpenIDConnectCustomClaimName("team"))
	require.Empty(t, ValidateOpenIDConnectCustomClaimName("https://example.com/claims/team"))
	// Only the exact names are reserved; the server compares them case
	// sensitively, and so does this.
	require.Empty(t, ValidateOpenIDConnectCustomClaimName("SUB"))
}

func TestGcpOpenIDConnectAccountObjectTypeMatchesDatasourceSchema(t *testing.T) {
	schema := GcpOpenIDConnectAccountSchema{}.GetDatasourceSchema()

	nested, ok := schema.Attributes["gcp_openid_connect_accounts"].(datasourceSchema.ListNestedAttribute)
	require.True(t, ok)

	require.Len(t, nested.NestedObject.Attributes, len(GcpOpenIDConnectAccountObjectType()))
	for name := range GcpOpenIDConnectAccountObjectType() {
		require.Contains(t, nested.NestedObject.Attributes, name)
	}
}

func TestGcpOpenIDConnectAccountResourceSchemaAttributesMatchModel(t *testing.T) {
	schema := GcpOpenIDConnectAccountSchema{}.GetResourceSchema()

	for _, name := range []string{
		"account_test_subject_keys",
		"audience",
		"custom_claims",
		"execution_subject_keys",
		"description",
		"environments",
		"health_subject_keys",
		"id",
		"name",
		"slug",
		"space_id",
		"tenant_tags",
		"tenants",
		"tenanted_deployment_participation",
		"token_lifetime_seconds",
	} {
		require.Contains(t, schema.Attributes, name)
	}

	require.Len(t, schema.Attributes, 15)
}
