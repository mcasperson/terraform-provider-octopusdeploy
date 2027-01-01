package octopusdeploy_framework

import (
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The data source reports the one git commit signing configuration the instance
// holds, including what Octopus read out of a key it holds, which is the only
// thing anyone is ever told of a private key.
func TestAccGitCommitSigningConfigurationDataSource(t *testing.T) {
	parallelExclusive(t, "git_commit_signing_configuration")
	dataSourceName := "data.octopusdeploy_git_commit_signing_configuration.acceptance"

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
				},
				Config: testAccGitCommitSigningConfigurationSigningKeyConfig(false) + testAccGitCommitSigningConfigurationDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.GitCommitSigningConfigurationID),
					resource.TestCheckResourceAttr(dataSourceName, "add_co_author_trailer", "false"),
					resource.TestCheckResourceAttr(dataSourceName, "has_signing_key", "true"),
					resource.TestCheckResourceAttr(dataSourceName, "committer_name", gitCommitSigningFixtureCommitterName),
					resource.TestCheckResourceAttr(dataSourceName, "committer_email", gitCommitSigningFixtureCommitterEmail),
					resource.TestCheckResourceAttr(dataSourceName, "key_id", gitCommitSigningFixtureKeyID),
					resource.TestCheckResourceAttr(dataSourceName, "algorithm", gitCommitSigningFixtureAlgorithm),
					resource.TestCheckResourceAttr(dataSourceName, "key_length", gitCommitSigningFixtureKeyLength),
					resource.TestCheckResourceAttrSet(dataSourceName, "created"),
					// A key that never expires is reported with no
					// expiry at all.
					resource.TestCheckNoResourceAttr(dataSourceName, "expires"),
				),
			},
		},
	})
}

// A configuration of no key at all is reported as the instance holds it, which
// is the flag it was written with and nothing of a key.
func TestAccGitCommitSigningConfigurationDataSourceWithoutAKey(t *testing.T) {
	parallelExclusive(t, "git_commit_signing_configuration")
	dataSourceName := "data.octopusdeploy_git_commit_signing_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckGitCommitSigningConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotGitCommitSigningConfiguration,
				Config:    testAccGitCommitSigningConfigurationConfig(true) + testAccGitCommitSigningConfigurationDataSourceConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.GitCommitSigningConfigurationID),
					resource.TestCheckResourceAttr(dataSourceName, "add_co_author_trailer", "true"),
					resource.TestCheckResourceAttr(dataSourceName, "has_signing_key", "false"),
					resource.TestCheckNoResourceAttr(dataSourceName, "key_id"),
					resource.TestCheckNoResourceAttr(dataSourceName, "key_length"),
					resource.TestCheckNoResourceAttr(dataSourceName, "committer_name"),
					resource.TestCheckNoResourceAttr(dataSourceName, "algorithm"),
					resource.TestCheckNoResourceAttr(dataSourceName, "created"),
					resource.TestCheckNoResourceAttr(dataSourceName, "expires"),
				),
			},
		},
	})
}
