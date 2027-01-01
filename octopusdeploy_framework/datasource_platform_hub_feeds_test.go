package octopusdeploy_framework

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDataSourcePlatformHubFeeds(t *testing.T) {
	t.Parallel()
	localName := strings.ToLower(acctest.RandStringFromCharSet(12, acctest.CharSetAlpha))
	token := strings.ToLower(acctest.RandStringFromCharSet(12, acctest.CharSetAlpha))
	dockerName := fmt.Sprintf("%s docker", token)
	bucketName := fmt.Sprintf("%s bucket", token)
	dockerResource := "octopusdeploy_platform_hub_feed.docker"
	bucketResource := "octopusdeploy_platform_hub_feed.bucket"
	nameAttribute := fmt.Sprintf("data.octopusdeploy_platform_hub_feeds.%s_name", localName)
	partialAttribute := fmt.Sprintf("data.octopusdeploy_platform_hub_feeds.%s_partial", localName)
	idsAttribute := fmt.Sprintf("data.octopusdeploy_platform_hub_feeds.%s_ids", localName)
	feedTypeAttribute := fmt.Sprintf("data.octopusdeploy_platform_hub_feeds.%s_types", localName)

	feeds := testAccPlatformHubFeedDockerConfig("docker", dockerName, "https://example.com/registry", "registry user", "registry password") +
		testAccPlatformHubFeedS3Config("bucket", bucketName, "example-bucket", "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/bucket", "ap-southeast-2", true)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The name is applied by the provider as a whole-name filter because
			// Octopus takes the name it is given as a search term rather than as
			// the whole name of one feed.
			{
				Config: feeds + testAccDataSourcePlatformHubFeedsByNameConfig(localName, dockerName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourcePlatformHubFeedsID(nameAttribute),
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_feeds.#", "1"),
					resource.TestCheckResourceAttrPair(nameAttribute, "platform_hub_feeds.0.id", dockerResource, "id"),
					resource.TestCheckResourceAttrPair(nameAttribute, "platform_hub_feeds.0.name", dockerResource, "name"),
					resource.TestCheckResourceAttrPair(nameAttribute, "platform_hub_feeds.0.slug", dockerResource, "slug"),
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_feeds.0.feed_type", "Docker"),
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_feeds.0.feed_uri", "https://example.com/registry"),
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_feeds.0.download_attempts", "5"),
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_feeds.0.download_retry_backoff_seconds", "10"),
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_feeds.0.username", "registry user"),
					// Octopus answers a list of feeds without the secrets of any of
					// them, so the data source leaves the password, the secret key
					// and the service account key out rather than inventing a
					// value for them.
					resource.TestCheckNoResourceAttr(nameAttribute, "platform_hub_feeds.0.password"),
					resource.TestCheckNoResourceAttr(nameAttribute, "platform_hub_feeds.0.secret_key"),
					resource.TestCheckNoResourceAttr(nameAttribute, "platform_hub_feeds.0.service_account_json_key"),
				),
			},
			// Octopus takes a name without regard to case, so the same whole name
			// in another case still answers with the one feed that carries it.
			{
				Config: feeds + testAccDataSourcePlatformHubFeedsByNameConfig(localName, strings.ToUpper(dockerName)),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_feeds.#", "1"),
					resource.TestCheckResourceAttrPair(nameAttribute, "platform_hub_feeds.0.id", dockerResource, "id"),
				),
			},
			// A name that is only part of the name of a feed matches nothing,
			// because the name is an exact filter.
			{
				Config: feeds + testAccDataSourcePlatformHubFeedsByNameConfig(localName, token),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(nameAttribute, "platform_hub_feeds.#", "0"),
				),
			},
			// The partial name is the filter Octopus answers with, so it reaches
			// both feeds through the word their names share.
			{
				Config: feeds + testAccDataSourcePlatformHubFeedsByPartialNameConfig(localName, token),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(partialAttribute, "platform_hub_feeds.#", "2"),
					testAccCheckPlatformHubFeedsNamed(partialAttribute, dockerName, bucketName),
				),
			},
			{
				Config: feeds + testAccDataSourcePlatformHubFeedsByIDConfig(localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(idsAttribute, "platform_hub_feeds.#", "1"),
					resource.TestCheckResourceAttrPair(idsAttribute, "platform_hub_feeds.0.id", dockerResource, "id"),
					resource.TestCheckResourceAttrPair(idsAttribute, "platform_hub_feeds.0.name", dockerResource, "name"),
				),
			},
			// The feed types are matched against the type Octopus reports, so
			// naming one answers with the feeds of that type.
			{
				Config: feeds + testAccDataSourcePlatformHubFeedsByTypeConfig(localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(feedTypeAttribute, "platform_hub_feeds.#", "1"),
					resource.TestCheckResourceAttrPair(feedTypeAttribute, "platform_hub_feeds.0.id", bucketResource, "id"),
					resource.TestCheckResourceAttr(feedTypeAttribute, "platform_hub_feeds.0.feed_type", "S3"),
					resource.TestCheckResourceAttr(feedTypeAttribute, "platform_hub_feeds.0.region", "ap-southeast-2"),
					resource.TestCheckResourceAttr(feedTypeAttribute, "platform_hub_feeds.0.use_machine_credentials", "true"),
				),
			},
		},
	})
}

func testAccCheckDataSourcePlatformHubFeedsID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("cannot find Platform Hub feeds data source: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("Platform Hub feeds data source ID not set")
		}

		return nil
	}
}

// testAccCheckPlatformHubFeedsNamed looks through every feed the data source
// returned for each name in turn, because Octopus answers a list of feeds in an
// order of its own.
func testAccCheckPlatformHubFeedsNamed(dataSourceName string, names ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[dataSourceName]
		if !ok {
			return fmt.Errorf("cannot find Platform Hub feeds data source: %s", dataSourceName)
		}

		attributes := rs.Primary.Attributes
		for _, name := range names {
			found := false
			foundNames := []string{}

			for index := 0; !found; index++ {
				value, ok := attributes[fmt.Sprintf("platform_hub_feeds.%d.name", index)]
				if !ok {
					break
				}

				foundNames = append(foundNames, value)
				found = value == name
			}

			if !found {
				return fmt.Errorf("the data source %s returned %v rather than a feed named %s", dataSourceName, foundNames, name)
			}
		}

		return nil
	}
}

func testAccDataSourcePlatformHubFeedsByNameConfig(localName string, name string) string {
	return fmt.Sprintf(`
data "octopusdeploy_platform_hub_feeds" "%[1]s_name" {
  name       = %[2]q
  depends_on = [octopusdeploy_platform_hub_feed.docker, octopusdeploy_platform_hub_feed.bucket]
}
`, localName, name)
}

func testAccDataSourcePlatformHubFeedsByPartialNameConfig(localName string, partialName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_platform_hub_feeds" "%[1]s_partial" {
  partial_name = %[2]q
  depends_on   = [octopusdeploy_platform_hub_feed.docker, octopusdeploy_platform_hub_feed.bucket]
}
`, localName, partialName)
}

func testAccDataSourcePlatformHubFeedsByIDConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_platform_hub_feeds" "%[1]s_ids" {
  ids        = [octopusdeploy_platform_hub_feed.docker.id]
  depends_on = [octopusdeploy_platform_hub_feed.docker, octopusdeploy_platform_hub_feed.bucket]
}
`, localName)
}

func testAccDataSourcePlatformHubFeedsByTypeConfig(localName string) string {
	return fmt.Sprintf(`
data "octopusdeploy_platform_hub_feeds" "%[1]s_types" {
  feed_types = ["S3"]
  depends_on = [octopusdeploy_platform_hub_feed.docker, octopusdeploy_platform_hub_feed.bucket]
}
`, localName)
}
