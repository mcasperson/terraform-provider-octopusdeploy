package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// The generic OpenID Connect scopes must hold the three scopes Octopus refuses a write without, whichever order
// and with whatever else, and a list the configuration leaves out or does not know yet is left alone.
func TestGenericOIDCScopeMustContain(t *testing.T) {
	var field ConfigurationField
	for _, section := range ConfigurationSections {
		if section.ResourceName == "generic_oidc_authentication_configuration" {
			field = section.Field("scopes")
			break
		}
	}
	require.Equal(t, []string{"openid", "profile", "email"}, field.MustContain)

	v := configurationMustContainValidator{items: field.MustContain}
	require.Equal(t, "must contain `openid`, `profile`, `email`", v.Description(context.Background()))

	list := func(elements ...string) types.List {
		values := make([]attr.Value, len(elements))
		for i, element := range elements {
			values[i] = types.StringValue(element)
		}
		return types.ListValueMust(types.StringType, values)
	}
	check := func(value types.List) []string {
		var response validator.ListResponse
		v.ValidateList(context.Background(), validator.ListRequest{Path: path.Root("scopes"), ConfigValue: value}, &response)
		var problems []string
		for _, diagnostic := range response.Diagnostics.Errors() {
			problems = append(problems, diagnostic.Detail())
		}
		return problems
	}

	require.Empty(t, check(list("openid", "profile", "email")))
	require.Empty(t, check(list("email", "openid", "profile", "groups")))
	require.Empty(t, check(types.ListNull(types.StringType)))
	require.Empty(t, check(types.ListUnknown(types.StringType)))

	problems := check(list("openid", "profile"))
	require.Len(t, problems, 1)
	require.Contains(t, problems[0], "must contain `email`")

	problems = check(list())
	require.Len(t, problems, 1)
	require.Contains(t, problems[0], "`openid`, `profile`, `email`")
}