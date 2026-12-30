package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestRolloutGroupNameProblem(t *testing.T) {
	// Measured on the server: every one of these is stored as written,
	// including `#`, `..` inside a name and leading or trailing dots.
	for _, valid := range []string{"canary", "#", "a#b", "a..b", ".dotstart", "dotend.", "gröup-✓-日本", "all"} {
		require.Empty(t, rolloutGroupNameProblem(valid), valid)
	}
	// Padded names are stored trimmed, whitespace-only names are stored
	// empty, and `/`, `{`, `}` and all-dot names are refused by the server.
	for _, invalid := range []string{"", "   ", "  padded  ", "padded ", "a/b", "a{b}", "x}", "{x}", ".", "..", "...", "  "} {
		require.NotEmpty(t, rolloutGroupNameProblem(invalid), "%q", invalid)
	}
}

func TestRolloutGroupIDProblem(t *testing.T) {
	for _, valid := range []string{"Projects-1", "projects-1", "Spaces-1", "spaces-1"} {
		require.Empty(t, rolloutGroupIDProblem(valid), valid)
	}
	for _, invalid := range []string{"", "   ", " Projects-1", "Projects-1 ", "\tProjects-1"} {
		require.NotEmpty(t, rolloutGroupIDProblem(invalid), "%q", invalid)
	}
}

func TestRolloutGroupValidatorsSkipUnknownAndNull(t *testing.T) {
	for _, value := range []types.String{types.StringNull(), types.StringUnknown()} {
		for _, v := range []validator.String{rolloutGroupNameValidator{}, rolloutGroupProjectIDValidator{}, rolloutGroupSpaceIDValidator{}} {
			resp := &validator.StringResponse{}
			v.ValidateString(context.Background(), validator.StringRequest{
				Path:        path.Root("name"),
				ConfigValue: value,
			}, resp)
			require.False(t, resp.Diagnostics.HasError())
		}
	}
}

func TestRolloutGroupNameValidatorRefusesPaddedAndInvalid(t *testing.T) {
	for _, invalid := range []string{" padded", "a/b", ".."} {
		resp := &validator.StringResponse{}
		rolloutGroupNameValidator{}.ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("name"),
			ConfigValue: types.StringValue(invalid),
		}, resp)
		require.True(t, resp.Diagnostics.HasError(), invalid)
	}
}
