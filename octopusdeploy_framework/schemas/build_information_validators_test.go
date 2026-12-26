package schemas

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestPackageIDProblem(t *testing.T) {
	for _, valid := range []string{"_", "MyPackage", "My.Package.Sample", "a--b", "a:b/c", "ünïcode", strings.Repeat("x", 450)} {
		require.Empty(t, packageIDProblem(valid), valid)
	}
	for _, invalid := range []string{"", " a", "a ", "a\n", "a/", "a b", "a\u200db", "\U00010400x", strings.Repeat("x", 451)} {
		require.NotEmpty(t, packageIDProblem(invalid), "%q", invalid)
	}

	// Octopus needs hours for this one.
	start := time.Now()
	require.NotEmpty(t, packageIDProblem(strings.Repeat("_", 400)+" "))
	require.Less(t, time.Since(start), time.Second)
}

func TestPackageVersionProblem(t *testing.T) {
	for _, valid := range []string{"1", "1.0", "01.0.0", "v1.0.0", "1.0.0.0", "1.0.0-beta.1+b.2", "2024-01-01", "1.0.0--", "2147483647.0"} {
		require.Empty(t, packageVersionProblem(valid), valid)
	}
	for _, invalid := range []string{"", "latest", "V1.0", "1.2.3.4.5", "1.0.0-", "1.0.0+", "1.0.0-a_b", "1.0.0-a..b", "1.0.0+a+b", "2147483648.0", "1.0.0\n", " 1.0.0", "1.0\n-a", "٣.0", "1+" + strings.Repeat("a", 349)} {
		require.NotEmpty(t, packageVersionProblem(invalid), "%q", invalid)
	}
}

func TestBuildInformationURLValidator(t *testing.T) {
	const none, warning, failure = "none", "warning", "error"
	for value, expected := range map[string]string{
		"https://github.com/acme/checkout":    none,
		"https://github.com/acme/a.git":       none,
		"https://e.com/a@b:c":                 none,
		"git@github.com:acme/checkout.git":    none,
		"ssh://git@e.com:22/a":                none,
		"not a uri":                           none,
		"https://token@e.com/a":               warning,
		"https://e.com/a/":                    warning,
		"https://e.com/a?b=c":                 warning,
		"https://user:SEKRET@e.com/a":         failure,
		"https://us%zer:SEKRET@e.com:99999/a": failure,
		"ssh://git:SEKRET@e.com/a":            failure,
		"https://user:SEK@RET@e.com":          failure,
		"JavaScript:alert(1)":                 failure,
		"java\tscript:alert(1)":               failure,
		"\x01javascript:alert(1)":             failure,
		"data:text/html,x":                    failure,
		"https://e.com/a\n":                   failure,
	} {
		resp := &validator.StringResponse{}
		buildInformationURLValidator{repository: true}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("vcs_root"), ConfigValue: types.StringValue(value)}, resp)
		actual := none
		if resp.Diagnostics.WarningsCount() > 0 {
			actual = warning
		}
		if resp.Diagnostics.HasError() {
			actual = failure
		}
		require.Equal(t, expected, actual, "%q", value)
		for _, diagnostic := range resp.Diagnostics {
			require.NotContains(t, diagnostic.Detail(), "SEK")
			// Terraform prints the line of the configuration for a diagnostic with a path.
			_, hasPath := diagnostic.(interface{ Path() path.Path })
			require.False(t, hasPath)
		}
	}
}

func TestBitbucketServerRootProblem(t *testing.T) {
	for _, valid := range []string{"https://e.com/scm/a/b", "https://e.com:7990/x/SCM/a/b", "ssh://git@e.com:7999/scm/a", "git@e.com:scm/a/b", "https://e.com/a"} {
		require.Empty(t, BitbucketServerRootProblem("Git", valid), valid)
	}
	for _, invalid := range []string{"git@e.com:/scm/a/b", "foo/scm/bar", "https://e.com:99999/scm/a"} {
		require.NotEmpty(t, BitbucketServerRootProblem("Git", invalid), invalid)
		require.Empty(t, BitbucketServerRootProblem("TFVC", invalid), invalid)
	}
}

func TestSameBuildInformationIdentity(t *testing.T) {
	require.True(t, SameBuildInformationIdentity("Acme.Checkout", "acme.CHECKOUT"))
	require.False(t, SameBuildInformationIdentity("1.0", "1.0.0"))
	// The Kelvin sign is a k to Go.
	require.False(t, SameBuildInformationIdentity("k", "\u212a"))
}
