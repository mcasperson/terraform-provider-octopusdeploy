package schemas

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestScriptModuleNameValidator(t *testing.T) {
	validate := func(value string) bool {
		resp := &validator.StringResponse{}
		scriptModuleNameValidator{}.ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("name"),
			ConfigValue: types.StringValue(value),
		}, resp)
		return resp.Diagnostics.HasError()
	}
	require.False(t, validate("  padded name  "))
	require.False(t, validate(strings.Repeat("x", 200)))
	require.True(t, validate("   "))
	require.True(t, validate("all"))
	require.True(t, validate("ALL"))
	require.True(t, validate("  all  "))
	require.True(t, validate(strings.Repeat("x", 201)))
	require.False(t, validate(strings.Repeat("x", 199)+"  "))
}
