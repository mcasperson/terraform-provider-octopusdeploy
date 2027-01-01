package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// gitCommitSigningHeldServer answers the git commit signing configuration
// endpoint with held and every other request with the server setup document,
// which is all SetOctopus needs.
func gitCommitSigningHeldServer(t *testing.T, held string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == gitCommitSigningConfigurationPath() {
			_, _ = fmt.Fprint(w, held)
			return
		}
		_, _ = w.Write([]byte(approvalRuleServerSetup))
	}))
	t.Cleanup(server.Close)
	return server
}

// Octopus keeps one git commit signing configuration per instance and addresses
// it by its route rather than by an ID it allocates, so an import names a fixed
// ID. Anything else - a key ID, a space ID, a typo - used to be accepted and
// silently adopted the singleton, managing a configuration the user never named.
func TestGitCommitSigningConfigurationImportRefusesOtherIDs(t *testing.T) {
	r := &gitCommitSigningConfigurationResource{}

	// The state starts as everything null, which is what an import begins
	// with, so a refused import and a refused-then-panicking one can be told
	// apart: the refusal must arrive as a diagnostic, not as a crash.
	schema := schemas.GitCommitSigningConfigurationSchema{}.GetResourceSchema()

	for _, id := range []string{"", "banana", "git-commit-signing ", " git-commit-signing", "Git-Commit-Signing", "Spaces-1:git-commit-signing", "94769E8CB6008934"} {
		t.Run(fmt.Sprintf("%q", id), func(t *testing.T) {
			state := tfsdk.State{Schema: schema}
			require.False(t, state.Set(context.Background(), &schemas.GitCommitSigningConfigurationResourceModel{}).HasError())
			resp := &frameworkresource.ImportStateResponse{State: state}
			r.ImportState(context.Background(), frameworkresource.ImportStateRequest{ID: id}, resp)
			require.True(t, resp.Diagnostics.HasError(), "import of %q was not refused", id)
			require.Equal(t, "unexpected ID for git commit signing configuration", resp.Diagnostics.Errors()[0].Summary())
		})
	}

	// The fixed ID is adopted, and the state it is imported into names the
	// configuration of the instance.
	state := tfsdk.State{Schema: schema}
	require.False(t, state.Set(context.Background(), &schemas.GitCommitSigningConfigurationResourceModel{}).HasError())
	resp := &frameworkresource.ImportStateResponse{State: state}
	r.ImportState(context.Background(), frameworkresource.ImportStateRequest{ID: schemas.GitCommitSigningConfigurationID}, resp)
	require.False(t, resp.Diagnostics.HasError(), "import of the fixed ID was refused: %v", resp.Diagnostics.Errors())

	var imported schemas.GitCommitSigningConfigurationResourceModel
	require.False(t, resp.State.Get(context.Background(), &imported).HasError())
	require.Equal(t, schemas.GitCommitSigningConfigurationID, imported.ID.ValueString())
}

// An update this resource makes for another attribute plans the trailer flag a
// configuration leaves out as unknown, and an unknown flag carries no value of
// its own: writing the flag of the provider's own turned the flag of the
// instance off with every key write that left the flag out, and nothing in the
// plan said so. The flag the instance holds is the one such a write carries.
func TestAccGitCommitSigningConfigurationKeepsAFlagAnUpdateLeavesOut(t *testing.T) {
	parallelExclusive(t, "git_commit_signing_configuration")
	resourceName := "octopusdeploy_git_commit_signing_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckGitCommitSigningConfigurationRestored,
		Steps: []resource.TestStep{
			{
				// The key this test writes cannot be put back once it is
				// written, so it runs only on an instance that holds none.
				PreConfig: func() {
					testAccSnapshotGitCommitSigningConfiguration()

					if gitCommitSigningConfigurationHeld.HasSigningKey {
						t.Skip("the instance holds a signing key that these tests cannot put back")
					}
				},
				Config: testAccGitCommitSigningConfigurationConfig(true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationFlag(true),
					resource.TestCheckResourceAttr(resourceName, "has_signing_key", "false"),
				),
			},
			{
				// The flag drops out of the configuration while a key is
				// written. The plan cannot show the flag the instance holds,
				// so the write must carry it rather than a value of the
				// provider's own.
				Config: testAccGitCommitSigningConfigurationKeyOnlyConfig(gitCommitSigningFixturePrivateKey),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationFlag(true),
					testAccCheckGitCommitSigningConfigurationKey(gitCommitSigningFixtureKeyID),
					resource.TestCheckResourceAttr(resourceName, "add_co_author_trailer", "true"),
					resource.TestCheckResourceAttr(resourceName, "has_signing_key", "true"),
				),
			},
		},
	})
}

// A private key left installed by a resource that no longer manages it outlives
// every configuration that meant to protect it, so destroying this resource
// drops the key it wrote, leaving the trailer flag the instance holds in place.
// The destroy runs after the steps and this check runs before the configuration
// is restored, so a key still held here is one the destroy left behind.
func TestAccGitCommitSigningConfigurationDestroyDropsTheKeyItWrote(t *testing.T) {
	parallelExclusive(t, "git_commit_signing_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy: func(state *terraform.State) error {
			if err := testAccCheckGitCommitSigningConfigurationKey("")(state); err != nil {
				return fmt.Errorf("destroying the resource left the signing key it wrote in place: %w", err)
			}

			return testAccCheckGitCommitSigningConfigurationRestored(state)
		},
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					testAccSnapshotGitCommitSigningConfiguration()

					if gitCommitSigningConfigurationHeld.HasSigningKey {
						t.Skip("the instance holds a signing key that these tests cannot put back")
					}
				},
				Config: testAccGitCommitSigningConfigurationSigningKeyConfig(true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationFlag(true),
					testAccCheckGitCommitSigningConfigurationKey(gitCommitSigningFixtureKeyID),
				),
			},
		},
	})
}

// A key the instance holds that this resource never wrote is one it was told
// nothing about, so destroying the resource leaves it exactly where it is,
// while the key a configuration of this type wrote goes with the resource.
func TestAccGitCommitSigningConfigurationDestroyLeavesAnUnwrittenKeyAlone(t *testing.T) {
	parallelExclusive(t, "git_commit_signing_configuration")
	resourceName := "octopusdeploy_git_commit_signing_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy: func(state *terraform.State) error {
			if err := testAccCheckGitCommitSigningConfigurationHoldsKey()(state); err != nil {
				return fmt.Errorf("destroying the resource dropped a signing key it never wrote: %w", err)
			}

			return testAccCheckGitCommitSigningConfigurationRestored(state)
		},
		Steps: []resource.TestStep{
			{
				// The key of this test is one the instance made itself, so
				// its ID is not known here, and a key the tests found
				// already held cannot be put back afterwards.
				PreConfig: func() {
					testAccSnapshotGitCommitSigningConfiguration()

					if gitCommitSigningConfigurationHeld.HasSigningKey {
						t.Skip("the instance holds a signing key that these tests cannot put back")
					}

					testAccGenerateGitCommitSigningKey()
				},
				Config: testAccGitCommitSigningConfigurationConfig(true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationFlag(true),
					testAccCheckGitCommitSigningConfigurationHoldsKey(),
					resource.TestCheckNoResourceAttr(resourceName, "signing_key"),
				),
			},
		},
	})
}

// Octopus reads the bytes of a signing key as ASCII, so a UTF-8 byte order mark
// in front of the key and white space before the `-----BEGIN` line keep it from
// finding a signing key in the key ring, and a key copied out of a file, a
// secret store or an editor regularly carries one or both. The provider removes
// both before the key is sent, so a padded key is written as it is.
func TestAccGitCommitSigningConfigurationAcceptsAKeyWithAByteOrderMarkAndWhiteSpace(t *testing.T) {
	parallelExclusive(t, "git_commit_signing_configuration")
	resourceName := "octopusdeploy_git_commit_signing_configuration.acceptance"
	// The path is known before the test case is built, because the Config
	// string is built with it and PreConfig runs after that.
	keyPath := filepath.Join(t.TempDir(), "key.asc")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckGitCommitSigningConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					testAccSnapshotGitCommitSigningConfiguration()

					if gitCommitSigningConfigurationHeld.HasSigningKey {
						t.Skip("the instance holds a signing key that these tests cannot put back")
					}

					// A byte order mark, white space before the key and
					// white space after it, none of them part of the key.
					require.NoError(t, os.WriteFile(keyPath,
						[]byte("\uFEFF \t\n"+gitCommitSigningFixturePrivateKey+"\n\t "), 0600))
				},
				Config: fmt.Sprintf(`
resource "octopusdeploy_git_commit_signing_configuration" "acceptance" {
  add_co_author_trailer = true
  signing_key = file(%q)
}
`, keyPath),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationFlag(true),
					testAccCheckGitCommitSigningConfigurationKey(gitCommitSigningFixtureKeyID),
					resource.TestCheckResourceAttr(resourceName, "committer_name", gitCommitSigningFixtureCommitterName),
					resource.TestCheckResourceAttr(resourceName, "committer_email", gitCommitSigningFixtureCommitterEmail),
				),
			},
		},
	})
}

// Octopus reads a signing key as ASCII and replaces every character it does not
// know, which corrupts the key and is refused with a message that says nothing
// of the character that caused it. A key carrying a character outside ASCII is
// refused while planning, naming the character, instead.
func TestAccGitCommitSigningConfigurationRefusesANonASCIIKeyWhilePlanning(t *testing.T) {
	parallelExclusive(t, "git_commit_signing_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckGitCommitSigningConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig:   testAccSnapshotGitCommitSigningConfiguration,
				Config:      testAccGitCommitSigningConfigurationNonASCIIKeyConfig(),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?i)outside\s+ASCII`),
			},
		},
	})
}

// Octopus accepts a key whose expiry has passed and stores it, but it fails
// every commit it writes back to version control while it holds one, and it
// reports the expiry without complaint. The read warns about it, because a
// state that reports an expired key as held is otherwise indistinguishable
// from one that reports a healthy key.
func TestGitCommitSigningConfigurationReadWarnsAboutAnExpiredKey(t *testing.T) {
	ctx := context.Background()

	schema := schemas.GitCommitSigningConfigurationSchema{}.GetResourceSchema()
	nullRaw := tftypes.NewValue(schema.Type().TerraformType(ctx), nil)

	for name, test := range map[string]struct {
		held     string
		warnings int
	}{
		"a key that expired": {
			held:     `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934","Expires":"2020-06-01T00:00:00.000+00:00"}`,
			warnings: 1,
		},
		"a key that has not expired": {
			held:     `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934","Expires":"2099-06-01T00:00:00.000+00:00"}`,
			warnings: 0,
		},
		"a key that never expires": {
			held:     `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934"}`,
			warnings: 0,
		},
		"an instance that holds no key": {
			held:     `{"AddCoAuthorTrailer":true,"HasSigningKey":false}`,
			warnings: 0,
		},
		"an expiry Octopus rendered in a layout the provider cannot read": {
			held:     `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934","Expires":"not a date"}`,
			warnings: 0,
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := gitCommitSigningHeldServer(t, test.held)
			config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
			require.Empty(t, config.SetOctopus(ctx).Errors())

			state := tfsdk.State{Schema: schema, Raw: nullRaw}
			require.Empty(t, state.Set(ctx, &schemas.GitCommitSigningConfigurationResourceModel{}))

			response := &frameworkresource.ReadResponse{State: state}
			(&gitCommitSigningConfigurationResource{Config: config}).Read(ctx,
				frameworkresource.ReadRequest{State: state}, response)

			require.Empty(t, response.Diagnostics.Errors())
			require.Len(t, response.Diagnostics.Warnings(), test.warnings)
			if test.warnings == 1 {
				require.Contains(t, response.Diagnostics.Warnings()[0].Summary(), "expired")
				require.Contains(t, response.Diagnostics.Warnings()[0].Detail(), "2020-06-01T00:00:00.000+00:00")
			}
		})
	}
}

// A byte order mark and the white space around a key are removed before it is
// sent, because Octopus reads the key as ASCII and refuses a key either of them
// hides the `-----BEGIN` line from, and a key of nothing but white space is an
// empty key, which is one Octopus cannot use.
func TestGitCommitSigningConfigurationRequestNormalizesTheKey(t *testing.T) {
	// A padded key is sent as the key without its padding.
	request := gitCommitSigningConfigurationRequest(nil, &schemas.GitCommitSigningConfigurationResourceModel{
		AddCoAuthorTrailer: types.BoolValue(true),
		SigningKey:         types.StringValue("\uFEFF \n" + gitCommitSigningFixturePrivateKey + "\n "),
	})

	require.NotNil(t, request.SigningKey)
	require.True(t, request.SigningKey.HasValue)
	require.Equal(t, gitCommitSigningFixturePrivateKey, *request.SigningKey.NewValue)

	// A key of nothing but white space is an empty key after the padding is
	// removed, and an empty key is sent as the key to drop.
	request = gitCommitSigningConfigurationRequest(nil, &schemas.GitCommitSigningConfigurationResourceModel{
		AddCoAuthorTrailer: types.BoolValue(true),
		SigningKey:         types.StringValue("  \t\n "),
	})

	require.NotNil(t, request.SigningKey)
	require.False(t, request.SigningKey.HasValue)
	require.Nil(t, request.SigningKey.NewValue)
}

func testAccGitCommitSigningConfigurationKeyOnlyConfig(signingKey string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_git_commit_signing_configuration" "acceptance" {
  signing_key = <<-KEY
%s
KEY
}
`, signingKey)
}

func testAccGitCommitSigningConfigurationNonASCIIKeyConfig() string {
	return `
resource "octopusdeploy_git_commit_signing_configuration" "acceptance" {
  signing_key = "-----BEGIN PGP PRIVATE KEY BLOCK-----\ncafé signing key\n-----END PGP PRIVATE KEY BLOCK-----"
}
`
}
