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

func projectGroupValidatorErrors(t *testing.T, v validator.String, value types.String) []string {
	t.Helper()
	resp := &validator.StringResponse{}
	v.ValidateString(context.Background(), validator.StringRequest{
		Path:        path.Root("name"),
		ConfigValue: value,
	}, resp)
	errors := []string{}
	for _, d := range resp.Diagnostics.Errors() {
		errors = append(errors, d.Detail())
	}
	return errors
}

func TestProjectGroupNameValidator(t *testing.T) {
	v := projectGroupNameValidator{}
	require.Empty(t, projectGroupValidatorErrors(t, v, types.StringValue("Group")))
	require.Empty(t, projectGroupValidatorErrors(t, v, types.StringValue("a/b")))
	require.Empty(t, projectGroupValidatorErrors(t, v, types.StringValue(strings.Repeat("x", 200))))
	require.Empty(t, projectGroupValidatorErrors(t, v, types.StringNull()))
	require.Empty(t, projectGroupValidatorErrors(t, v, types.StringUnknown()))
	for _, value := range []string{"", "   ", " Group", "Group ", "  Group  ", "all", "ALL", strings.Repeat("x", 201), " " + strings.Repeat("x", 200) + " "} {
		require.Len(t, projectGroupValidatorErrors(t, v, types.StringValue(value)), 1, "name %q must be refused", value)
	}
}

func TestProjectGroupDescriptionValidator(t *testing.T) {
	v := projectGroupDescriptionValidator{}
	require.Empty(t, projectGroupValidatorErrors(t, v, types.StringValue("")))
	require.Empty(t, projectGroupValidatorErrors(t, v, types.StringValue("plain")))
	require.Empty(t, projectGroupValidatorErrors(t, v, types.StringNull()))
	for _, value := range []string{" desc", "desc ", "  desc  "} {
		require.Len(t, projectGroupValidatorErrors(t, v, types.StringValue(value)), 1, "description %q must be refused", value)
	}
}

func TestProjectGroupSpaceIDValidator(t *testing.T) {
	v := projectGroupSpaceIDValidator{}
	require.Empty(t, projectGroupValidatorErrors(t, v, types.StringValue("Spaces-1")))
	require.Empty(t, projectGroupValidatorErrors(t, v, types.StringValue("spaces-1")))
	require.Empty(t, projectGroupValidatorErrors(t, v, types.StringNull()))
	for _, value := range []string{"", "  ", "Projects-1", " Spaces-1", "Spaces-1 ", "Spaces-", "Spaces-1x"} {
		require.Len(t, projectGroupValidatorErrors(t, v, types.StringValue(value)), 1, "space_id %q must be refused", value)
	}
}
