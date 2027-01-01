package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/credentials"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// gitCredentialAddress and gitCredentialConfig describe a credential with the given attributes.
func gitCredentialAddress(name string) string { return "octopusdeploy_git_credential." + name }

func gitCredentialConfig(name string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_git_credential" "%s" {
  %s
}
`, name, strings.Join(attributes, "\n  "))
}

func gitCredentialTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func gitCredentialAction(name string, action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(gitCredentialAddress(name), action)}}
}

func gitCredentialTestName() string {
	return acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
}

// saveGitCredentialIDAndSpace stores the ID and the space for changes made outside Terraform.
func saveGitCredentialIDAndSpace(name string, id, spaceID *string) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttrWith(gitCredentialAddress(name), "id", func(value string) error {
			*id = value
			return nil
		}),
		resource.TestCheckResourceAttrWith(gitCredentialAddress(name), "space_id", func(value string) error {
			*spaceID = value
			return nil
		}),
	)
}

// Octopus trims the name and the description, stores at most 200 and 10240 characters, refuses a blank username, and
// creates a username and password credential whatever the dead `type` attribute says. Each of these ended in an
// inconsistent result, a database error, or a credential of a type the configuration never asked for.
func TestAccGitCredentialRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	base := []string{`username = "git_user"`, `password = "secret"`}
	attribute := func(extra ...string) []string {
		return append(append([]string{}, base...), extra...)
	}
	restrictions := func(enabled string, repositories string) string {
		return fmt.Sprintf("repository_restrictions = { enabled = %s, allowed_repositories = [%s] }", enabled, repositories)
	}
	for name, test := range map[string]struct {
		attributes []string
		message    string
	}{
		"padded name":        {attribute(fmt.Sprintf(`name = "  %s  "`, "test")), `white\s+space`},
		"blank name":         {attribute(`name = "   "`), `must not be\s+blank`},
		"long name":          {attribute(fmt.Sprintf(`name = %q`, strings.Repeat("n", 201))), `200 characters`},
		"padded description": {append(attribute(`name = "test"`), `description = "  d  "`), `white\s+space`},
		"long description":   {append(attribute(`name = "test"`), fmt.Sprintf(`description = %q`, strings.Repeat("d", 10241))), `10240 characters`},
		"blank username":     {[]string{`name = "test"`, `username = "   "`, `password = "secret"`}, `must not be\s+blank`},
		"ssh key type":       {attribute(`name = "test"`, `type = "SshKey"`), `octopusdeploy_ssh_key_git_credential`},
		"unknown type":       {attribute(`name = "test"`, `type = "Token"`), `only credential type`},
		"blank space":        {append(attribute(`name = "test"`), `space_id = ""`), `must not be\s+blank`},
		"enabled and empty":  {append(attribute(`name = "test"`), restrictions("true", "")), `Url allow list cannot be\s+empty`},
		"disabled and list":  {append(attribute(`name = "test"`), restrictions("false", `"https://github.com/example-org/repo.git"`)), `never\s+converge`},
		"padded repository":  {append(attribute(`name = "test"`), restrictions("true", `" https://github.com/example-org/repo.git "`)), `white\s+space`},
		"mid wildcard":       {append(attribute(`name = "test"`), restrictions("true", `"https://github*/example-org/repo.git"`)), `wildcard`},
		"blank repository":   {append(attribute(`name = "test"`), restrictions("true", `""`)), `must not be\s+blank`},
		"invalid repository": {append(attribute(`name = "test"`), restrictions("true", `"notaurl"`)), `valid Git remote\s+URL`},
		"null repository":    {append(attribute(`name = "test"`), restrictions("true", "null")), `Null Set\s+Element`},
	} {
		t.Run(name, func(t *testing.T) {
			gitCredentialTest(t, resource.TestStep{
				PlanOnly:    true,
				Config:      gitCredentialConfig("test", test.attributes...),
				ExpectError: regexp.MustCompile(test.message),
			})
		})
	}
}

// The scp form and a trailing wildcard are the entry shapes Octopus accepts, and the credential converges through an
// update and an import.
func TestAccGitCredentialAcceptsTheRepositoryForms(t *testing.T) {
	t.Parallel()
	name := gitCredentialTestName()
	id := ""
	config := func(repositories string) string {
		return gitCredentialConfig(name,
			fmt.Sprintf("name = %q", name),
			`username = "git_user"`,
			`password = "secret"`,
			fmt.Sprintf(`repository_restrictions = { enabled = true, allowed_repositories = [%s] }`, repositories),
		)
	}
	scpAndWildcard := config(`"git@github.com:example-org/repo1.git", "https://github.com/example-org/*"`)
	gitCredentialTest(t,
		resource.TestStep{
			Config: scpAndWildcard,
			Check: resource.ComposeTestCheckFunc(
				saveGitCredentialIDAndSpace(name, &id, new(string)),
				resource.TestCheckResourceAttr(gitCredentialAddress(name), "repository_restrictions.allowed_repositories.#", "2"),
			),
		},
		resource.TestStep{
			Config:           scpAndWildcard,
			ConfigPlanChecks: gitCredentialAction(name, plancheck.ResourceActionNoop),
		},
		resource.TestStep{
			Config:           config(`"https://github.com/example-org/repo1.git"`),
			ConfigPlanChecks: gitCredentialAction(name, plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckResourceAttr(gitCredentialAddress(name), "repository_restrictions.allowed_repositories.#", "1"),
		},
		// The password is never answered by Octopus, so an import reads the credential without it.
		resource.TestStep{
			ResourceName:            gitCredentialAddress(name),
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{"password"},
		},
	)
}

// Octopus keeps a credential in the space it was created in and refuses to move it, so a space change replaces it. A
// credential of another space imports as <space-id>:<id>, and an ID that would change the address is refused.
func TestAccGitCredentialSpaceChangeReplaces(t *testing.T) {
	t.Parallel()
	name := gitCredentialTestName()
	space := NewTestSpace(t)
	address := gitCredentialAddress(name)
	config := func(spaceAttribute string) string {
		return gitCredentialConfig(name,
			fmt.Sprintf("name = %q", name),
			`username = "git_user"`,
			`password = "secret"`,
			spaceAttribute,
		)
	}
	gitCredentialTest(t,
		resource.TestStep{
			Config: config(""),
			Check:  resource.TestCheckResourceAttr(address, "space_id", "Spaces-1"),
		},
		resource.TestStep{
			Config:           config(fmt.Sprintf(`space_id = %q`, space.ID)),
			ConfigPlanChecks: gitCredentialAction(name, plancheck.ResourceActionReplace),
			Check:            resource.TestCheckResourceAttr(address, "space_id", space.ID),
		},
		resource.TestStep{
			ResourceName:            address,
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{"password"},
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				return space.ID + ":" + s.RootModule().Resources[address].Primary.ID, nil
			},
		},
		resource.TestStep{
			ResourceName: address, ImportState: true, ImportStateId: "../spaces/Spaces-1",
			ExpectError: regexp.MustCompile(`Cannot import non-existent`),
		},
	)
}

// A credential deleted in Octopus after the plan was made failed the destroy, because the delete answered a 404.
func TestAccGitCredentialDeletedBetweenPlanAndApply(t *testing.T) {
	t.Parallel()
	name, id, spaceID := gitCredentialTestName(), "", ""
	gitCredentialTest(t,
		resource.TestStep{
			Config: gitCredentialConfig(name, fmt.Sprintf("name = %q", name), `username = "git_user"`, `password = "secret"`),
			Check:  saveGitCredentialIDAndSpace(name, &id, &spaceID),
		},
		resource.TestStep{
			Config: fmt.Sprintf("# %s is gone from the configuration\n", name),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return credentials.DeleteByID(octoClient, spaceID, id)
			})}},
		},
	)
}

// A rename and a restriction change made in Octopus are shown by the next plan and written back by the apply.
func TestAccGitCredentialChangedOutsideTerraform(t *testing.T) {
	t.Parallel()
	name, id := gitCredentialTestName(), ""
	config := gitCredentialConfig(name,
		fmt.Sprintf("name = %q", name),
		`description = "managed"`,
		`username = "git_user"`,
		`password = "secret"`,
		`repository_restrictions = { enabled = true, allowed_repositories = ["https://github.com/example-org/repo1.git"] }`,
	)
	gitCredentialTest(t,
		resource.TestStep{Config: config, Check: saveGitCredentialIDAndSpace(name, &id, new(string))},
		resource.TestStep{
			PreConfig: func() {
				octopusDocument(t, "git-credentials/"+id, func(document map[string]any) {
					document["Name"] = name + "-renamed"
					document["RepositoryRestrictions"] = map[string]any{
						"Enabled":             true,
						"AllowedRepositories": []string{"https://github.com/example-org/other.git"},
					}
				})
			},
			Config:           config,
			ConfigPlanChecks: gitCredentialAction(name, plancheck.ResourceActionUpdate),
			Check: func(*terraform.State) error {
				document := octopusDocument(t, "git-credentials/"+id, nil)
				if document["Name"] != name {
					return fmt.Errorf("Octopus kept the out-of-band name %v", document["Name"])
				}
				return nil
			},
		},
		resource.TestStep{Config: config, ConfigPlanChecks: gitCredentialAction(name, plancheck.ResourceActionNoop)},
	)
}

// The v1 endpoint refuses any SSH key credential with a message that does not name the resource that manages one,
// and a read of a credential Octopus no longer holds must drop it from the state rather than fail.
func TestGitCredentialReadReportsWhatOctopusAnswers(t *testing.T) {
	const sshKeyRefusal = "This API does not support SSH key credentials. Use the v2 endpoint to retrieve credentials that include SSH keys."
	for name, test := range map[string]struct {
		status  int
		body    string
		gone    bool
		message string
	}{
		"ssh key credential": {
			status: http.StatusBadRequest, body: fmt.Sprintf(`{"ErrorMessage":"There was a problem with your request.","Errors":[%q],"Details":{}}`, sshKeyRefusal),
			message: "octopusdeploy_ssh_key_git_credential",
		},
		"deleted credential": {status: http.StatusNotFound, body: `{"ErrorMessage":"Resource is not found"}`, gone: true},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if strings.Contains(r.URL.Path, "git-credentials") {
					w.WriteHeader(test.status)
					_, _ = w.Write([]byte(test.body))
					return
				}
				_, _ = w.Write([]byte(gitCredentialServerSetup))
			}))
			defer server.Close()

			subject := gitCredentialSubject(t, server)
			refreshed := frameworkresource.ReadResponse{State: gitCredentialState()}
			subject.Read(context.Background(), frameworkresource.ReadRequest{State: gitCredentialState()}, &refreshed)

			if test.gone {
				require.True(t, refreshed.State.Raw.IsNull())
				require.Empty(t, refreshed.Diagnostics.Errors())
				return
			}
			require.True(t, refreshed.Diagnostics.HasError())
			require.Contains(t, refreshed.Diagnostics.Errors()[0].Detail(), test.message)
		})
	}
}

// A delete of a credential Octopus no longer holds failed the destroy, because the delete answered a 404.
func TestGitCredentialDeleteToleratesAMissingCredential(t *testing.T) {
	for name, test := range map[string]struct {
		status   int
		tolerate bool
	}{
		"delete answers 404": {status: http.StatusNotFound, tolerate: true},
		"delete answers 200": {status: http.StatusOK, tolerate: true},
		"delete answers 500": {status: http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if strings.Contains(r.URL.Path, "git-credentials") {
					w.WriteHeader(test.status)
					_, _ = w.Write([]byte(`{"ErrorMessage":"boom"}`))
					return
				}
				_, _ = w.Write([]byte(gitCredentialServerSetup))
			}))
			defer server.Close()

			subject := gitCredentialSubject(t, server)
			deleted := frameworkresource.DeleteResponse{State: gitCredentialState()}
			subject.Delete(context.Background(), frameworkresource.DeleteRequest{State: gitCredentialState()}, &deleted)

			if test.tolerate {
				require.Empty(t, deleted.Diagnostics.Errors())
			} else {
				require.True(t, deleted.Diagnostics.HasError())
			}
		})
	}
}

const gitCredentialServerSetup = `{"Version":"2099.1.1","Id":"Spaces-1","Items":[{"Id":"Spaces-1","IsDefault":true}],"Links":{"Self":"/api","Spaces":"/api/spaces{/id}"}}`

const gitCredentialDocument = `{"Id":"GitCredentials-1","SpaceId":"Spaces-1","Name":"credential","Description":"","Details":{"Type":"UsernamePassword","Username":"git_user","Password":{"HasValue":true,"NewValue":null}},"RepositoryRestrictions":{"Enabled":false,"AllowedRepositories":[]}}`

func gitCredentialSubject(t *testing.T, server *httptest.Server) *gitCredentialResource {
	t.Helper()
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
	require.Empty(t, config.SetOctopus(context.Background()).Errors())
	return &gitCredentialResource{Config: config}
}

// gitCredentialState names GitCredentials-1 in Spaces-1, the state a refresh or a destroy starts from.
func gitCredentialState() tfsdk.State {
	schema := schemas.GitCredentialSchema{}.GetResourceSchema()
	objectType := schema.Type().TerraformType(context.Background()).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for attribute, attributeType := range objectType.AttributeTypes {
		values[attribute] = tftypes.NewValue(attributeType, nil)
	}
	values["id"] = tftypes.NewValue(tftypes.String, "GitCredentials-1")
	values["space_id"] = tftypes.NewValue(tftypes.String, "Spaces-1")
	values["name"] = tftypes.NewValue(tftypes.String, "credential")
	return tfsdk.State{Schema: schema, Raw: tftypes.NewValue(objectType, values)}
}

// An import takes a bare ID in the provider's space, or <space-id>:<id>, and refuses anything else.
func TestGitCredentialImportStateParsesTheIdentifier(t *testing.T) {
	for name, test := range map[string]struct {
		id         string
		spaceID    string
		credential string
	}{
		// A bare id keeps the space in the state; the read resolves the credential in the provider's space.
		"bare id":     {"GitCredentials-1", "Spaces-1", "GitCredentials-1"},
		"composite":   {"Spaces-2:GitCredentials-1", "Spaces-2", "GitCredentials-1"},
		"empty space": {"Spaces-2:", "", ""},
		"empty id":    {":GitCredentials-1", "", ""},
		"extra colon": {"Spaces-2:GitCredentials-1:x", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			state := gitCredentialState()
			resp := &frameworkresource.ImportStateResponse{State: state}
			(&gitCredentialResource{}).ImportState(context.Background(), frameworkresource.ImportStateRequest{ID: test.id}, resp)

			if test.credential == "" {
				require.True(t, resp.Diagnostics.HasError())
				return
			}
			require.False(t, resp.Diagnostics.HasError())

			var importedID, importedSpace types.String
			diags := resp.State.GetAttribute(context.Background(), path.Root("id"), &importedID)
			diags.Append(resp.State.GetAttribute(context.Background(), path.Root("space_id"), &importedSpace)...)
			require.False(t, diags.HasError())
			require.Equal(t, test.credential, importedID.ValueString())
			require.Equal(t, test.spaceID, importedSpace.ValueString())
		})
	}
}
