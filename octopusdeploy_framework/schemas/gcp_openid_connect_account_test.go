package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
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
	// The server's check is unanchored and matches either scheme in any case,
	// so these are refused here too; the earlier prefix check let them through
	// and the server answered them with a 500.
	require.Contains(t, ValidateOpenIDConnectCustomClaimName("http://octopus.com/claims/team"), "namespace")
	require.Contains(t, ValidateOpenIDConnectCustomClaimName("xhttps://octopus.com/claims/team"), "namespace")
	require.Contains(t, ValidateOpenIDConnectCustomClaimName("prefix HTTP://Octopus.com/suffix"), "namespace")

	// The names Newtonsoft.Json reads as metadata are not stored as claims.
	for _, metadata := range []string{"$id", "$ref", "$type", "$values"} {
		require.Contains(t, ValidateOpenIDConnectCustomClaimName(metadata), "JSON format")
	}

	// A blank name is refused, because the server stores it under an empty key.
	require.Contains(t, ValidateOpenIDConnectCustomClaimName(""), "must not be blank")
	require.Contains(t, ValidateOpenIDConnectCustomClaimName("   "), "must not be blank")

	require.Empty(t, ValidateOpenIDConnectCustomClaimName("team"))
	require.Empty(t, ValidateOpenIDConnectCustomClaimName("https://example.com/claims/team"))
	// Only the exact names are reserved; the server compares them case
	// sensitively, and so does this.
	require.Empty(t, ValidateOpenIDConnectCustomClaimName("SUB"))
	// A name that merely contains a reserved name is not reserved.
	require.Empty(t, ValidateOpenIDConnectCustomClaimName("issuer"))
}

// The subject key warnings name the keys Octopus actually uses, and warn on the
// ones it stores but leaves out of the token subject.
func TestIgnoredSubjectKeyWarning(t *testing.T) {
	warn := ignoredSubjectKeyWarning{used: []string{"space", "target"}, defaults: "`space`", when: "a health check"}

	for _, key := range []string{"space", "target"} {
		response := validator.StringResponse{}
		warn.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("health_subject_keys"), ConfigValue: types.StringValue(key)}, &response)
		require.False(t, response.Diagnostics.HasError(), key)
		require.Equal(t, 0, response.Diagnostics.WarningsCount(), key)
	}

	response := validator.StringResponse{}
	warn.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("health_subject_keys"), ConfigValue: types.StringValue("project")}, &response)
	require.False(t, response.Diagnostics.HasError())
	require.Equal(t, 1, response.Diagnostics.WarningsCount())
	require.Contains(t, response.Diagnostics[0].Detail(), "space, target")

	// Null and unknown are skipped, so a computed value never warns.
	response = validator.StringResponse{}
	warn.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("health_subject_keys"), ConfigValue: types.StringNull()}, &response)
	require.Equal(t, 0, response.Diagnostics.WarningsCount())
	response = validator.StringResponse{}
	warn.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("health_subject_keys"), ConfigValue: types.StringUnknown()}, &response)
	require.Equal(t, 0, response.Diagnostics.WarningsCount())
}

// The length validator counts UTF-16 code units, the way Octopus does, and
// refuses a longer text while planning rather than letting the server answer a
// 400.
func TestMaxUTF16LengthValidator(t *testing.T) {
	lengthValidator := maxUTF16LengthValidator{maximum: 5, what: "name"}

	for _, value := range []string{"", "abcde", "abc"} {
		response := validator.StringResponse{}
		lengthValidator.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue(value)}, &response)
		require.False(t, response.Diagnostics.HasError(), value)
	}

	response := validator.StringResponse{}
	lengthValidator.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue("abcdef")}, &response)
	require.True(t, response.Diagnostics.HasError())

	// Five ASCII characters are five code units; an astral character is two, so
	// three emoji are six code units and refuse a maximum of five.
	response = validator.StringResponse{}
	lengthValidator.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue("\U0001F600\U0001F600\U0001F600")}, &response)
	require.True(t, response.Diagnostics.HasError())

	response = validator.StringResponse{}
	lengthValidator.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue("\U0001F600\U0001F600")}, &response)
	require.False(t, response.Diagnostics.HasError())
}

// The custom claim validator refuses the metadata names and the date-like values
// on the whole map, not just on a single element.
func TestOpenIDConnectCustomClaimValidator(t *testing.T) {
	claimValidator := &openIDConnectCustomClaimValidator{}

	response := validator.MapResponse{}
	claimValidator.ValidateMap(context.Background(), validator.MapRequest{Path: path.Root("custom_claims"), ConfigValue: validatorMapRequest(map[string]types.String{
		"$id":   types.StringValue("x"),
		"team":  types.StringValue("sre"),
		"iss":   types.StringValue("x"),
		"space": types.StringValue("2024-01-01T00:00:00Z"),
	})}, &response)
	require.True(t, response.Diagnostics.HasError())
	require.Equal(t, 3, response.Diagnostics.ErrorsCount())

	// A date inside a list or object stays as it is, so only a bare date value
	// is refused.
	response = validator.MapResponse{}
	claimValidator.ValidateMap(context.Background(), validator.MapRequest{Path: path.Root("custom_claims"), ConfigValue: validatorMapRequest(map[string]types.String{
		"team":  types.StringValue(`jsonencode(["2024-01-01T00:00:00Z"])`),
		"space": types.StringValue("2024-01-01"),
	})}, &response)
	require.False(t, response.Diagnostics.HasError())

	// Null and unknown are skipped.
	response = validator.MapResponse{}
	claimValidator.ValidateMap(context.Background(), validator.MapRequest{Path: path.Root("custom_claims"), ConfigValue: validatorMapRequest(nil)}, &response)
	require.False(t, response.Diagnostics.HasError())
}

func validatorMapRequest(elements map[string]types.String) types.Map {
	if elements == nil {
		return types.MapNull(types.StringType)
	}

	values := make(map[string]attr.Value, len(elements))
	for name, value := range elements {
		values[name] = value
	}
	return types.MapValueMust(types.StringType, values)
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
