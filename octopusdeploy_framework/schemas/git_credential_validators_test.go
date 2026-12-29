package schemas

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestGitCredentialNameProblem(t *testing.T) {
	require.Equal(t, "", gitCredentialNameProblem("deployment-credential"))
	require.Equal(t, "", gitCredentialNameProblem("name with spaces"))
	require.Equal(t, "", gitCredentialNameProblem(strings.Repeat("n", 200)))
	// 100 emoji are 200 UTF-16 code units, which is what SQL Server counts.
	require.Equal(t, "", gitCredentialNameProblem(strings.Repeat("\U0001F600", 100)))

	require.Contains(t, gitCredentialNameProblem(""), "must not be blank")
	require.Contains(t, gitCredentialNameProblem("   "), "must not be blank")
	require.Contains(t, gitCredentialNameProblem("\t\n"), "must not be blank")
	require.Contains(t, gitCredentialNameProblem("  padded  "), "white space")
	require.Contains(t, gitCredentialNameProblem(" padded"), "white space")
	require.Contains(t, gitCredentialNameProblem("padded "), "white space")
	require.Contains(t, gitCredentialNameProblem(strings.Repeat("n", 201)), "200 characters")
	require.Contains(t, gitCredentialNameProblem(strings.Repeat("\U0001F600", 101)), "200 characters")
}

func TestSshKeyGitCredentialRepositoryURLProblem(t *testing.T) {
	require.Equal(t, "", sshKeyGitCredentialRepositoryURLProblem("git@github.com:org/repo.git"))
	require.Equal(t, "", sshKeyGitCredentialRepositoryURLProblem("ssh://git@github.com/org/repo.git"))
	require.Equal(t, "", sshKeyGitCredentialRepositoryURLProblem("ssh://git@github.com:2222/org/repo.git"))
	require.Equal(t, "", sshKeyGitCredentialRepositoryURLProblem("git@github.com:org/*"))

	require.Contains(t, sshKeyGitCredentialRepositoryURLProblem(""), "must not be blank")
	require.Contains(t, sshKeyGitCredentialRepositoryURLProblem(" git@github.com:org/repo.git"), "white space")
	require.Contains(t, sshKeyGitCredentialRepositoryURLProblem("git@github.com:org/*.git"), "wildcard")
	require.Contains(t, sshKeyGitCredentialRepositoryURLProblem("https://github.com/org/repo.git"), "ssh:// or SCP-style")
	require.Contains(t, sshKeyGitCredentialRepositoryURLProblem("ftp://example.com/repo"), "ssh:// or SCP-style")
	require.Contains(t, sshKeyGitCredentialRepositoryURLProblem("github.com:org/repo.git"), "ssh:// or SCP-style")
	require.Contains(t, sshKeyGitCredentialRepositoryURLProblem("ssh:///org/repo.git"), "ssh:// or SCP-style")
}

func TestGitCredentialDescriptionProblem(t *testing.T) {
	require.Equal(t, "", gitCredentialDescriptionProblem(""))
	require.Equal(t, "", gitCredentialDescriptionProblem("a description"))
	require.Equal(t, "", gitCredentialDescriptionProblem(strings.Repeat("d", 10240)))
	require.Contains(t, gitCredentialDescriptionProblem("  padded  "), "white space")
	require.Contains(t, gitCredentialDescriptionProblem(strings.Repeat("d", 10241)), "10240 characters")
}

func TestGitCredentialUsernameProblem(t *testing.T) {
	require.Equal(t, "", gitCredentialUsernameProblem("git"))
	// Octopus stores the username exactly as it is written, so a padded username is allowed.
	require.Equal(t, "", gitCredentialUsernameProblem(" git "))
	require.Contains(t, gitCredentialUsernameProblem(""), "must not be blank")
	require.Contains(t, gitCredentialUsernameProblem("   "), "must not be blank")
}

func TestGitCredentialTypeProblem(t *testing.T) {
	require.Equal(t, "", gitCredentialTypeProblem(""))
	require.Equal(t, "", gitCredentialTypeProblem("UsernamePassword"))

	sshKeyProblem := gitCredentialTypeProblem("SshKey")
	require.Contains(t, sshKeyProblem, "UsernamePassword")
	require.Contains(t, sshKeyProblem, "octopusdeploy_ssh_key_git_credential")
	require.Contains(t, gitCredentialTypeProblem("sshkey"), "octopusdeploy_ssh_key_git_credential")
	require.Contains(t, gitCredentialTypeProblem("Token"), "the only credential type this resource manages")
}

func TestGitCredentialRepositoryURLProblem(t *testing.T) {
	require.Equal(t, "", gitCredentialRepositoryURLProblem("https://github.com/example-org/repo1.git"))
	require.Equal(t, "", gitCredentialRepositoryURLProblem("http://github.com/example-org/repo1.git"))
	require.Equal(t, "", gitCredentialRepositoryURLProblem("git@github.com:example-org/repo1.git"))
	require.Equal(t, "", gitCredentialRepositoryURLProblem("ssh://git@github.com/example-org/repo1.git"))
	require.Equal(t, "", gitCredentialRepositoryURLProblem("https://github.com/example-org/*"))
	require.Equal(t, "", gitCredentialRepositoryURLProblem("mailto:someone@example.com"))

	require.Contains(t, gitCredentialRepositoryURLProblem(""), "must not be blank")
	require.Contains(t, gitCredentialRepositoryURLProblem("   "), "must not be blank")
	require.Contains(t, gitCredentialRepositoryURLProblem(" https://github.com/x.git "), "white space")
	require.Contains(t, gitCredentialRepositoryURLProblem("https://github*/x.git"), "wildcard")
	require.Contains(t, gitCredentialRepositoryURLProblem("https://github.com/x.git**"), "wildcard")
	// A lone '*' strips to an empty text, which the server refuses as a Git URI rather than as a wildcard.
	require.Contains(t, gitCredentialRepositoryURLProblem("*"), "valid Git remote URL")
	require.Contains(t, gitCredentialRepositoryURLProblem("notaurl"), "valid Git remote URL")
	require.Contains(t, gitCredentialRepositoryURLProblem("/relative/path"), "valid Git remote URL")
	require.Contains(t, gitCredentialRepositoryURLProblem("git@github.com"), "valid Git remote URL")
}

func TestGitCredentialRestrictionsProblem(t *testing.T) {
	require.Equal(t, "", GitCredentialRestrictionsProblem(true, 1))
	require.Equal(t, "", GitCredentialRestrictionsProblem(false, 0))

	enabledEmpty := GitCredentialRestrictionsProblem(true, 0)
	require.Contains(t, enabledEmpty, "Url allow list cannot be empty.")
	require.Contains(t, enabledEmpty, "enabled")

	disabledList := GitCredentialRestrictionsProblem(false, 2)
	require.Contains(t, disabledList, "discards allowed_repositories")
	require.Contains(t, disabledList, "never converge")
}

func TestUtf16Length(t *testing.T) {
	require.Equal(t, 0, utf16Length(""))
	require.Equal(t, 3, utf16Length("abc"))
	require.Equal(t, 2, utf16Length("\U0001F600"))
	require.Equal(t, 3, utf16Length("a\U0001F600"))
}

// TestGitCredentialValidatorsSkipUnknown checks the schema validators leave null and unknown values to Terraform,
// and refuse the values Octopus refuses, through the real validator interfaces.
func TestGitCredentialValidatorsSkipUnknown(t *testing.T) {
	validate := func(v validator.String, value types.String) diag.Diagnostics {
		resp := &validator.StringResponse{}
		v.ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("name"),
			ConfigValue: value,
		}, resp)
		return resp.Diagnostics
	}

	require.False(t, validate(gitCredentialNameValidator{}, types.StringNull()).HasError())
	require.False(t, validate(gitCredentialNameValidator{}, types.StringUnknown()).HasError())
	require.True(t, validate(gitCredentialNameValidator{}, types.StringValue("  x  ")).HasError())
	require.False(t, validate(gitCredentialNameValidator{}, types.StringValue("x")).HasError())

	require.False(t, validate(gitCredentialRepositoryURLValidator{}, types.StringUnknown()).HasError())
	require.True(t, validate(gitCredentialRepositoryURLValidator{}, types.StringValue("notaurl")).HasError())

	require.True(t, validate(gitCredentialTypeValidator{}, types.StringValue("SshKey")).HasError())
	require.False(t, validate(gitCredentialTypeValidator{}, types.StringValue("UsernamePassword")).HasError())
}
