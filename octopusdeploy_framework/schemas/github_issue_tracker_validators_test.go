package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestGitHubIssueTrackerURLProblem(t *testing.T) {
	for _, value := range []string{
		"https://github.com",
		"https://github.example.com/",
		"http://github.example.com/org/repo",
		"HTTPS://GITHUB.COM",
		"https://[::1]:8080/a",
		"https://b\u00fccher.example/x",
		"https://github.com/a/b/c",
	} {
		require.Equal(t, "", parseGitHubIssueTrackerURL(value), "%q", value)
	}

	for value, want := range map[string]string{
		"":                          "empty",
		" https://github.com":       "white space",
		"https://github.com\n":      "white space",
		"not a url":                 "http",
		"github.com/example":        "http",
		"https://":                  "no host",
		"javascript:alert(1)":       "http",
		"ftp://github.com":          "http",
		"https://github.com?x=1":    "query or a fragment",
		"https://github.com#x":      "query or a fragment",
		`https://github.com\a`:      "not a valid URL", // url.Parse refuses a backslash in the host
		`https://github.com/a\b`:    "backslash",
		"https://github.com/..":     "only dots",
		"https://github.com/a/../b": "only dots",
		"https://github.com//a":     "empty part",
	} {
		require.Contains(t, parseGitHubIssueTrackerURL(value), want, "%q", value)
	}
	// The problem never repeats the value, which can hold a password.
	require.NotContains(t, parseGitHubIssueTrackerURL("https://user:s3cr3t-token@github.com"), "s3cr3t-token")
	require.Contains(t, parseGitHubIssueTrackerURL("https://user:s3cr3t-token@github.com"), "user name or password")
	require.Contains(t, parseGitHubIssueTrackerURL("https://github.exa\u200bmple"), "invisible character")
}

func TestGitHubIssueTrackerURLValidator(t *testing.T) {
	v := githubIssueTrackerURLValidator{}
	for _, value := range []types.String{types.StringNull(), types.StringUnknown()} {
		var response validator.StringResponse
		v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("base_url"), ConfigValue: value}, &response)
		require.Empty(t, response.Diagnostics)
	}

	var response validator.StringResponse
	v.ValidateString(context.Background(), validator.StringRequest{
		Path:        path.Root("base_url"),
		ConfigValue: types.StringValue("https://user:s3cr3t-token@github.com"),
	}, &response)
	require.True(t, response.Diagnostics.HasError())
	require.NotContains(t, response.Diagnostics[0].Detail(), "s3cr3t-token")
	// With a path, Terraform prints the line of the configuration, which can hold the password.
	for _, diagnostic := range response.Diagnostics {
		_, hasPath := diagnostic.(interface{ Path() path.Path })
		require.False(t, hasPath, "%v", diagnostic)
	}

	response = validator.StringResponse{}
	v.ValidateString(context.Background(), validator.StringRequest{
		Path:        path.Root("base_url"),
		ConfigValue: types.StringValue("https://github.example.com"),
	}, &response)
	require.Empty(t, response.Diagnostics)
}

func TestGitHubReleaseNotePrefixValidator(t *testing.T) {
	v := githubReleaseNotePrefixValidator{}
	for _, value := range []types.String{types.StringNull(), types.StringUnknown()} {
		var response validator.StringResponse
		v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("release_note_options").AtName("release_note_prefix"), ConfigValue: value}, &response)
		require.Empty(t, response.Diagnostics)
	}

	for _, prefix := range []string{"Release note [", "Release note (v2:", "a{2,1}", "\\1", "(?i)*"} {
		var response validator.StringResponse
		v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("release_note_options").AtName("release_note_prefix"), ConfigValue: types.StringValue(prefix)}, &response)
		require.True(t, response.Diagnostics.HasError(), "%q", prefix)
		for _, diagnostic := range response.Diagnostics {
			_, hasPath := diagnostic.(interface{ Path() path.Path })
			require.False(t, hasPath, "%v", diagnostic)
		}
	}

	for _, prefix := range []string{"", "Release note:", `Release note \(v2\):`, `(?i)release note:`, "(a)b\\1"} {
		var response validator.StringResponse
		v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("release_note_options").AtName("release_note_prefix"), ConfigValue: types.StringValue(prefix)}, &response)
		require.Empty(t, response.Diagnostics, "%q", prefix)
	}
}

// The accepted and refused patterns below were each compiled with the .NET regex engine Octopus uses
// (new Regex("^" + prefix, RegexOptions.Compiled | RegexOptions.IgnoreCase)), from some 8,700 generated and
// hand-picked probes. The checker is deliberately conservative: it refuses only what .NET definitely refuses.
func TestDotNetRegexProblem(t *testing.T) {
	for _, prefix := range []string{
		"",
		"Release note:",
		`Release note \(v2\):`,
		// The parentheses compile: they capture "v2", so the pattern matches "Release note v2:" and never the
		// comment the author means. The checker accepts anything that might compile.
		"Release note (v2):",
		"[A-Z]issue",
		`\d+ issues?`,
		"(?i)release note:",
		"(?im)^release",
		"(?-i:Release)",
		"(?x) a b ",
		"a{2,5}",
		"a{2147483647}",
		"a{,3}",
		"a{3,}",
		"x{0}y{1,}?z*?",
		"(a)b\\1",
		"(?<Name>a)\\k<Name>",
		"(?'name'x)\\k'name'",
		"(?:x|y)",
		"()",
		"((a))",
		"(?=x)look",
		"(?!x)no",
		"(?<=x)lookbehind",
		"(?<!x)negative",
		"(?#comment)x",
		"# literal hash",
		"(?<open>x)|(?<-open>y)",
		"(a)(?(1)b|c)",
		"(?<Name>a)(?(Name)b)",
		"\\d\\D\\w\\W\\s\\S",
		"\\bword\\B",
		"\\x41\\u0042\\cA",
		"\\0\\012",
		// A first digit of 1 to 7 followed by a second digit is an octal escape or a backreference,
		// and .NET accepts either reading.
		"\\10",
		"\\79",
		"\\p{L}+\\p{Lu}",
		"\\p{Lu}&&\\p{Ll}",
		"\\$\\.\\*\\+\\?",
		"\\\\",
		"\\ ",
		"[]]",
		"[^abc]",
		"[a-z]+",
		"a|b",
		`[\\]`,
		// A backslash before an astral character is accepted whatever its category.
		"\\\U0001F600",
	} {
		require.Equal(t, "", dotNetRegexProblem("^"+prefix), "%q", prefix)
	}

	for prefix, want := range map[string]string{
		"Release note [":    "character class it does not close",
		"Release note )":    "closes more groups than it opens",
		"Release note (v2:": "opens a group it does not close",
		`Release note \(v2`: "", // the escaped paren is a literal, so this compiles
		"a|*b":              "nothing to repeat",
		"a**":               "two quantifiers",
		"a{2,1}":            "end is before its start",
		"a{2147483648}":     "repeats more times than .NET allows",
		"[z-a]":             "end is before its start",
		`[a-\d]`:            "character class inside a character range",
		"[^]":               "character class it does not close",
		"(?)":               "grouping construct .NET does not have",
		"(?i)*":             "nothing to repeat",
		"a(?i)*":            "nothing to repeat",
		"\\1":               "capture group the pattern does not define",
		"\\9":               "capture group the pattern does not define",
		"\\8x":              "capture group the pattern does not define",
		"(a)\\2":            "capture group the pattern does not define",
		"(?<N>a)\\k<M>":     "group name the pattern does not define",
		"\\k<unclosed":      "incomplete group reference",
		"\\u12":             "escape sequence .NET does not have",
		"\\x4":              "escape sequence .NET does not have",
		"\\c":               "control character escape",
		"\\p{":              "incomplete property escape",
		"\\p{}":             "escape sequence .NET does not have",
		// .NET has no literal-quoting escape, unlike PCRE and Python.
		"\\Q":       "escape sequence .NET does not have",
		"a\\Qb\\Ec": "escape sequence .NET does not have",
		"\\_":       "escape sequence .NET does not have",
		"abc\\":     "backslash with nothing to escape",
		`[\B]`:      "escape sequence .NET does not have",
		"\\89":      "escape sequence .NET does not have",
		`[\8]`:      "escape sequence .NET does not have",
		// A backslash before a letter category, a mark, a decimal digit or connector punctuation is
		// refused; before most other non-ASCII characters it is accepted.
		"\\é": "escape sequence .NET does not have",
		"\\١": "escape sequence .NET does not have",
		"\\́": "escape sequence .NET does not have",
		"\\＿": "escape sequence .NET does not have",
		"\\一": "escape sequence .NET does not have",
	} {
		if want == "" {
			require.Equal(t, "", dotNetRegexProblem("^"+prefix), "%q", prefix)
			continue
		}
		require.Contains(t, dotNetRegexProblem("^"+prefix), want, "%q", prefix)
	}
}

func TestRejectsNonASCIIEscape(t *testing.T) {
	// Lu, Ll, Lt, Lm, Lo, Mn, Nd and Pc are refused inside the BMP; everything else, and every astral
	// character, is accepted.
	for _, r := range []rune{'\u00c9', '\u00e9', '\u01c5', '\u2090', '\u4e00', '\u0301', '\u0661', '\uff3f'} {
		require.True(t, rejectsNonASCIIEscape(r), "%U", r)
	}
	for _, r := range []rune{'\u00a9', '\u20ac', '\u00b2', '\U0001F600', '\U0001D11E'} {
		require.False(t, rejectsNonASCIIEscape(r), "%U", r)
	}
}
