package schemas

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestGitTriggerNameProblem(t *testing.T) {
	for _, valid := range []string{"trigger", "allgood", "all x", "  padded  ", "a", " ALL x ", strings.Repeat("x", 200)} {
		require.Empty(t, gitTriggerNameProblem(valid), valid)
	}
	// Octopus refuses "all" on the raw value, and stores the trimmed name, so a
	// padded "all" would be stored as the reserved name. A name of nothing but
	// white space passes every check and is stored empty.
	for _, invalid := range []string{"all", "ALL", " All ", "all\n", " all\t", "", "   ", "\t\n"} {
		require.NotEmpty(t, gitTriggerNameProblem(invalid), "%q", invalid)
	}
}

func TestGitTriggerDescriptionProblem(t *testing.T) {
	for _, valid := range []string{"", "   ", "short", "  padded  ", strings.Repeat("d", 10240), "  " + strings.Repeat("d", 10240) + "  "} {
		require.Empty(t, gitTriggerDescriptionProblem(valid), valid)
	}
	for _, invalid := range []string{strings.Repeat("d", 10241), "  " + strings.Repeat("d", 10241) + "  "} {
		require.NotEmpty(t, gitTriggerDescriptionProblem(invalid))
	}
}

func TestGitTriggerNameValidatorSkipsUnknownAndNull(t *testing.T) {
	for _, value := range []types.String{types.StringNull(), types.StringUnknown()} {
		resp := &validator.StringResponse{}
		gitTriggerNameValidator{}.ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("name"),
			ConfigValue: value,
		}, resp)
		require.False(t, resp.Diagnostics.HasError())
	}

	resp := &validator.StringResponse{}
	gitTriggerNameValidator{}.ValidateString(context.Background(), validator.StringRequest{
		Path:        path.Root("name"),
		ConfigValue: types.StringValue("all"),
	}, resp)
	require.True(t, resp.Diagnostics.HasError())
}

func TestGitTriggerDescriptionValidatorRefusesWhatOctopusRefuses(t *testing.T) {
	resp := &validator.StringResponse{}
	gitTriggerDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{
		Path:        path.Root("description"),
		ConfigValue: types.StringValue(strings.Repeat("d", 10241)),
	}, resp)
	require.True(t, resp.Diagnostics.HasError())

	resp = &validator.StringResponse{}
	gitTriggerDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{
		Path:        path.Root("description"),
		ConfigValue: types.StringValue(strings.Repeat("d", 10240)),
	}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

// The patterns below carry the verdict of the NuGet "Glob" 1.1.9 library that
// Octopus evaluates path patterns with, measured over the library itself: the
// THROWS set is what Glob.IsMatch throws GlobPatternException on, and the OK
// set is what it parses. The set covers every rule of the grammar the provider
// models, including the two that look like bugs and are not: a stray ] } or ,
// stops the parse and the rest of the pattern is ignored, and a leading drive
// root that is not followed by a separator parses one segment and ignores the
// rest.
func TestGlobPatternThrows(t *testing.T) {
	parses := []string{
		"", "src", "src/**", "*.cs", "**/*.cs", "{a,b}", "{a,b}/x", "[abc]", "[!abc]", "[a-z]",
		"a/[b]c", "src\\**", "a:", "c:\\", "c:\\foo", "a:b", "a:{.}", "a:!/[", "a::!",
		"a::!\\[]", "a:!x/[", "a:**/[", "a:*/[", "a:,[", "a::", "a,b", "]x[", "{x,b}]",
		"x/**/y", "a/**b", "?.txt", "a{b,c}d", "x}", ",[", "a,[", ",,", "/", "//", "\\",
		"a\\", "[a-]", "{a,b,c}", "src/{a,b}/**/*.{cs,vb}", "a,,b", "a//b", "/a[?b]c",
		"a:{.}\\/[ /",
	}
	for _, pattern := range parses {
		require.False(t, globPatternThrows(pattern), "%q", pattern)
	}

	throws := []string{
		"[", "{a", "a[b", "**[", "[**]", "a:[", "{a,}", "{,}", "[!]", "{}}",
		"c:\\foo[", "a[!]c", "a:!foo[", "1:/[", "xa:![/", "a:!x[/", "[?]",
	}
	for _, pattern := range throws {
		require.True(t, globPatternThrows(pattern), "%q", pattern)
	}
}

func TestGitTriggerGlobListValidator(t *testing.T) {
	elements := []attr.Value{
		types.StringValue("src/**"),
		types.StringValue("[unterminated"),
		types.StringNull(),
		types.StringUnknown(),
	}
	list, diags := types.ListValue(types.StringType, elements)
	require.False(t, diags.HasError())

	resp := &validator.ListResponse{}
	gitTriggerGlobListValidator{}.ValidateList(context.Background(), validator.ListRequest{
		Path:        path.Root("include_file_paths"),
		ConfigValue: list,
	}, resp)

	// Only the pattern that throws is refused; the null element belongs to the
	// no-null validator and the unknown one is not known yet.
	require.Equal(t, 1, resp.Diagnostics.ErrorsCount(), "%v", resp.Diagnostics)
	require.Contains(t, resp.Diagnostics[0].Detail(), "[unterminated")
}