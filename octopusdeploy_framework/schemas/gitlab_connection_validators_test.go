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

func stringDiags(v validator.String, value string) string {
	resp := &validator.StringResponse{}
	v.ValidateString(context.Background(), validator.StringRequest{
		Path:        path.Root("attribute"),
		ConfigValue: types.StringValue(value),
	}, resp)
	var messages []string
	for _, diagnostic := range resp.Diagnostics {
		messages = append(messages, diagnostic.Summary()+": "+diagnostic.Detail())
	}
	return strings.Join(messages, "\n")
}

func TestGitLabBaseURLValidator(t *testing.T) {
	v := gitLabBaseURLValidator{}

	for _, valid := range []string{
		"https://gitlab.com",
		"https://gitlab.com/",
		"https://gitlab.example.com/group/",
		"http://127.0.0.1:18443",
		"HTTP://GitLab.Example.com",
		"https://gitlab.example.com:8443/x",
		"https://gitlab.example.com/?a=b#c",
		"http://gitlab.example.com/junk junk",
		"http://gitlab.example.com//double//",
		"  https://gitlab.example.com/gitlab  ",
		"http://[::1]:18443/",
		"http://gitlab.example.com:018443/",
	} {
		require.Empty(t, stringDiags(v, valid), "%q", valid)
	}

	for _, invalid := range []string{
		"",
		"not a url",
		"ftp://gitlab.example.com",
		"//gitlab.example.com",
		"http://",
		"http://user:pass@gitlab.example.com/",
		"http://user@gitlab.example.com/",
		`http://gitlab.example.com\a\b`,
		"http://gitlab.example.com/a/../b",
		"http://gitlab.example.com/./x/",
		"http://gitlab.example.com/..",
		"https://гитлаб.экзэмпл/",
		"http://gitlab.example.com/a\nb",
		"http://gitlab.example.com/\tx",
		"http://gitlab.example.com/" + strings.Repeat("u", 477),
	} {
		require.NotEmpty(t, stringDiags(v, invalid), "%q", invalid)
	}

	// the column holds 500 characters once Octopus normalises the URL:
	// "http://gitlab.example.com/" is 26 characters, plus the path and one trailing slash
	require.Empty(t, stringDiags(v, "http://gitlab.example.com/"+strings.Repeat("u", 473)))
	require.NotEmpty(t, stringDiags(v, "http://gitlab.example.com/"+strings.Repeat("u", 474)))

	// unknown and null values are refused nowhere: the attribute validators answer them
	resp := &validator.StringResponse{}
	gitLabBaseURLValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("attribute"), ConfigValue: types.StringUnknown()}, resp)
	require.Empty(t, resp.Diagnostics)
	resp = &validator.StringResponse{}
	gitLabBaseURLValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("attribute"), ConfigValue: types.StringNull()}, resp)
	require.Empty(t, resp.Diagnostics)
}

func TestGitLabTrimmedTextValidator(t *testing.T) {
	v := gitLabTrimmedTextValidator{}

	for _, valid := range []string{
		"name",
		"  name  ",
		strings.Repeat("n", 200),
		"  " + strings.Repeat("n", 200) + "  ",
	} {
		require.Empty(t, stringDiags(v, valid), "%q", valid)
	}

	for _, invalid := range []string{
		"",
		"   ",
		"\t\n",
		strings.Repeat("n", 201),
		"  " + strings.Repeat("n", 201) + "  ",
	} {
		require.NotEmpty(t, stringDiags(v, invalid), "%q", invalid)
	}
}

func TestGitLabNonBlankTextValidator(t *testing.T) {
	v := gitLabNonBlankTextValidator{}

	for _, valid := range []string{"secret", "  secret  ", "secret with spaces", "\tsome secret\t"} {
		require.Empty(t, stringDiags(v, valid), "%q", valid)
	}

	for _, invalid := range []string{"", "   ", "\t\n "} {
		require.NotEmpty(t, stringDiags(v, invalid), "%q", invalid)
	}
}

func TestNormalizeGitLabBaseURLPortAndPathForms(t *testing.T) {
	// .NET's Uri writes a port as a number and removes dot segments; the normaliser mirrors the port
	// rewrite so a zero-padded one compares equal to the stored URL
	require.Equal(t, "http://host:18443/", NormalizeGitLabBaseURL("http://host:018443"))
	require.Equal(t, "http://host/", NormalizeGitLabBaseURL("http://host:00080"))
	require.Equal(t, "https://host/", NormalizeGitLabBaseURL("https://host:00443"))
	// dot segments are not mirrored: the validator refuses them instead
	require.Equal(t, "http://host/a/../b/", NormalizeGitLabBaseURL("http://host/a/../b"))
}