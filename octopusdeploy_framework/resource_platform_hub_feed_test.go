package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// A Platform Hub feed is shared by every space, so the acceptance tests name the
// attributes of one feed type at a time, which is how Octopus reads them.

func TestAccPlatformHubFeedDocker(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_feed." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckPlatformHubFeedDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubFeedDockerConfig(name, name, "https://registry.example.com/v1", "registry user", "registry password"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubFeedExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "feed_type", "Docker"),
					resource.TestCheckResourceAttr(resourceName, "feed_uri", "https://registry.example.com/v1"),
					resource.TestCheckResourceAttr(resourceName, "username", "registry user"),
					resource.TestCheckResourceAttr(resourceName, "password", "registry password"),
					// Octopus answers with the download defaults for a feed that
					// does not name its own download policy.
					resource.TestCheckResourceAttr(resourceName, "download_attempts", "5"),
					resource.TestCheckResourceAttr(resourceName, "download_retry_backoff_seconds", "10"),
					resource.TestMatchResourceAttr(resourceName, "id", regexp.MustCompile(`^Feeds-\d+$`)),
					// Octopus derives the slug from the name when the
					// configuration leaves it out.
					resource.TestMatchResourceAttr(resourceName, "slug", regexp.MustCompile(`^[\w-]+$`)),
					// A container registry acquires its packages on the target it
					// deploys to or not at all, which is the pair Octopus reports
					// for the type whatever the request asked for.
					resource.TestCheckResourceAttr(resourceName, "package_acquisition_location_options.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "package_acquisition_location_options.0", "ExecutionTarget"),
					resource.TestCheckResourceAttr(resourceName, "package_acquisition_location_options.1", "NotAcquired"),
					// The attributes of another feed type are left out of the
					// document Octopus answers with, so only the switches that
					// have a default of their own are reported.
					resource.TestCheckResourceAttr(resourceName, "enhanced_mode", "false"),
					resource.TestCheckResourceAttr(resourceName, "use_machine_credentials", "false"),
					resource.TestCheckResourceAttr(resourceName, "use_service_account_key", "false"),
					resource.TestCheckNoResourceAttr(resourceName, "region"),
					resource.TestCheckNoResourceAttr(resourceName, "access_key"),
					resource.TestCheckNoResourceAttr(resourceName, "oidc_authentication"),
				),
			},
			{
				// Octopus never reports the password, so an import carries no
				// credentials, which are the ones state already holds for them.
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password", "secret_key", "service_account_json_key"},
			},
			{
				// The modify endpoint changes the feed it addresses rather than
				// replacing it, so the ID and the derived slug stay put while the
				// name, the URI and the credentials move.
				Config: testAccPlatformHubFeedDockerConfig(name, name+" renamed", "https://renamed.example.com/v2", "renamed user", "renamed password"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubFeedExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "name", name+" renamed"),
					resource.TestCheckResourceAttr(resourceName, "feed_uri", "https://renamed.example.com/v2"),
					resource.TestCheckResourceAttr(resourceName, "username", "renamed user"),
					resource.TestCheckResourceAttr(resourceName, "password", "renamed password"),
				),
			},
		},
	})
}

// A NuGet feed has a download policy of its own, and its enhanced mode is read
// back as it was written.
func TestAccPlatformHubFeedNuGet(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_feed." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubFeedNuGetConfig(name, name, "https://nuget.example.com/v3/index.json", 3, 4, true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubFeedExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "feed_type", "NuGet"),
					resource.TestCheckResourceAttr(resourceName, "feed_uri", "https://nuget.example.com/v3/index.json"),
					resource.TestCheckResourceAttr(resourceName, "download_attempts", "3"),
					resource.TestCheckResourceAttr(resourceName, "download_retry_backoff_seconds", "4"),
					resource.TestCheckResourceAttr(resourceName, "enhanced_mode", "true"),
					// Octopus narrows the acquisition locations of a NuGet feed to
					// the server and the execution target.
					resource.TestCheckResourceAttr(resourceName, "package_acquisition_location_options.0", "Server"),
					resource.TestCheckResourceAttr(resourceName, "package_acquisition_location_options.1", "ExecutionTarget"),
				),
			},
			{
				Config: testAccPlatformHubFeedNuGetConfig(name, name, "https://nuget.example.com/v3/index.json", 7, 8, false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "download_attempts", "7"),
					resource.TestCheckResourceAttr(resourceName, "download_retry_backoff_seconds", "8"),
					resource.TestCheckResourceAttr(resourceName, "enhanced_mode", "false"),
				),
			},
		},
	})
}

// An S3 bucket feed authenticates with AWS credentials rather than with a
// username and a password, and names its bucket in feed_uri without Octopus
// reporting it back, so the configuration is what state holds it in.
func TestAccPlatformHubFeedS3(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_feed." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubFeedS3Config(name, name, "octopus-test-bucket", "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/bucket", "ap-southeast-2", false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubFeedExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "feed_type", "S3"),
					resource.TestCheckResourceAttr(resourceName, "feed_uri", "octopus-test-bucket"),
					resource.TestCheckResourceAttr(resourceName, "access_key", "AKIAIOSFODNN7EXAMPLE"),
					resource.TestCheckResourceAttr(resourceName, "secret_key", "wJalrXUtnFEMI/bucket"),
					resource.TestCheckResourceAttr(resourceName, "region", "ap-southeast-2"),
					resource.TestCheckResourceAttr(resourceName, "use_machine_credentials", "false"),
					resource.TestCheckNoResourceAttr(resourceName, "username"),
					resource.TestCheckNoResourceAttr(resourceName, "password"),
					resource.TestCheckResourceAttr(resourceName, "enhanced_mode", "false"),
					resource.TestCheckResourceAttr(resourceName, "use_service_account_key", "false"),
				),
			},
			{
				// The credentials of a bucket are replaced in place, and the worker
				// may hold them instead of the feed.
				Config: testAccPlatformHubFeedS3Config(name, name, "octopus-test-bucket", "AKIAIOSFODNN7OTHER", "wJalrXUtnFEMI/other", "us-west-2", true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "access_key", "AKIAIOSFODNN7OTHER"),
					resource.TestCheckResourceAttr(resourceName, "secret_key", "wJalrXUtnFEMI/other"),
					resource.TestCheckResourceAttr(resourceName, "region", "us-west-2"),
					resource.TestCheckResourceAttr(resourceName, "use_machine_credentials", "true"),
				),
			},
		},
	})
}

// An elastic container registry authenticates either with an access key and a
// secret key or with a workload identity, which Octopus reports with the session
// duration it defaults to and the other identity properties left empty.
func TestAccPlatformHubFeedAwsElasticContainerRegistry(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_feed." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubFeedAwsElasticContainerRegistryConfig(name, name, "us-east-1", "AKIAIOSFODNN7REGISTRY", "wJalrXUtnFEMI/registry"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubFeedExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "feed_type", "AwsElasticContainerRegistry"),
					resource.TestCheckResourceAttr(resourceName, "region", "us-east-1"),
					resource.TestCheckResourceAttr(resourceName, "access_key", "AKIAIOSFODNN7REGISTRY"),
					resource.TestCheckResourceAttr(resourceName, "secret_key", "wJalrXUtnFEMI/registry"),
					resource.TestCheckResourceAttr(resourceName, "use_machine_credentials", "false"),
					resource.TestCheckNoResourceAttr(resourceName, "oidc_authentication"),
				),
			},
			{
				Config: testAccPlatformHubFeedAwsElasticContainerRegistryOidcConfig(name, name, "us-east-1", "arn:aws:iam::123456789012:role/octopus", "01:00:00"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubFeedExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "oidc_authentication.role_arn", "arn:aws:iam::123456789012:role/octopus"),
					resource.TestCheckResourceAttr(resourceName, "oidc_authentication.session_duration", "01:00:00"),
					resource.TestCheckResourceAttr(resourceName, "oidc_authentication.audience", "octopus-registry"),
					resource.TestCheckResourceAttr(resourceName, "oidc_authentication.subject_keys.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "oidc_authentication.subject_keys.0", "space"),
					resource.TestCheckResourceAttr(resourceName, "oidc_authentication.subject_keys.1", "project"),
					// The keys of a registry that authenticates with a workload
					// identity are no longer needed, and Octopus reports them as
					// absent.
					resource.TestCheckNoResourceAttr(resourceName, "access_key"),
					resource.TestCheckNoResourceAttr(resourceName, "secret_key"),
				),
			},
		},
	})
}

// A Google Cloud storage bucket names its project rather than a URI, and reads
// its packages with a service account key Octopus never reports.
func TestAccPlatformHubFeedGcsStorage(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_feed." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubFeedGcsStorageConfig(name, name, "octopus-labs", `{"type":"service_account","project_id":"octopus-labs"}`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubFeedExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "feed_type", "GcsStorage"),
					resource.TestCheckResourceAttr(resourceName, "project", "octopus-labs"),
					resource.TestCheckResourceAttr(resourceName, "use_service_account_key", "true"),
					resource.TestCheckResourceAttr(resourceName, "service_account_json_key", `{"type":"service_account","project_id":"octopus-labs"}`),
					resource.TestCheckResourceAttr(resourceName, "download_attempts", "6"),
					resource.TestCheckResourceAttr(resourceName, "download_retry_backoff_seconds", "7"),
					resource.TestCheckNoResourceAttr(resourceName, "feed_uri"),
				),
			},
		},
	})
}

// Octopus refuses to change the type of a feed it has created, so the resource
// replaces the feed when feed_type changes, which is the only way the platform
// accepts a different type.
func TestAccPlatformHubFeedTypeChangeReplacesFeed(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_feed." + name
	var id string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubFeedDockerConfig(name, name, "https://replace.example.com", "", ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubFeedExists(resourceName),
					testAccCapturePlatformHubFeedID(resourceName, &id),
				),
			},
			{
				Config: testAccPlatformHubFeedHelmConfig(name, name, "https://charts.example.com"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubFeedExists(resourceName),
					testAccCheckPlatformHubFeedIDChanged(resourceName, &id),
					resource.TestCheckResourceAttr(resourceName, "feed_type", "Helm"),
					resource.TestCheckResourceAttr(resourceName, "feed_uri", "https://charts.example.com"),
					// A Helm repository also acquires its packages on the server,
					// which Octopus adds to the set it reports for the type.
					resource.TestCheckResourceAttr(resourceName, "package_acquisition_location_options.#", "3"),
					resource.TestCheckResourceAttr(resourceName, "package_acquisition_location_options.2", "NotAcquired"),
				),
			},
		},
	})
}

// Naming the slug keeps the address of a feed stable while its name changes,
// which is how a feed referenced by name from a project outlives a rename.
func TestAccPlatformHubFeedSlugRetained(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_feed." + name
	var id string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubFeedSlugConfig(name, name, name+"-stable", "https://slug.example.com"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubFeedExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "slug", name+"-stable"),
					testAccCapturePlatformHubFeedID(resourceName, &id),
				),
			},
			{
				Config: testAccPlatformHubFeedSlugConfig(name, name+" renamed", name+"-stable", "https://slug.example.com"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubFeedIDUnchanged(resourceName, &id),
					resource.TestCheckResourceAttr(resourceName, "slug", name+"-stable"),
				),
			},
		},
	})
}

// Octopus limits a feed name to 44 characters and reports a longer one with
// "The field Name must be a string with a maximum length of 44.", which the
// resource answers before the API is called.
func TestAccPlatformHubFeedNameTooLong(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccPlatformHubFeedDockerConfig(localName, strings.Repeat("a", 45), "https://long.example.com", "", ""),
				ExpectError: regexp.MustCompile(`string\s+length\s+must\s+be\s+at\s+most\s+44`),
			},
		},
	})
}

// Octopus creates only the feed types the Platform Hub knows about, and answers
// another with "Unable to determine type to deserialize.", which is what the list
// of types the resource validates against is taken from.
func TestAccPlatformHubFeedUnsupportedType(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "%s" {
  name      = "%s"
  feed_type = "BuiltIn"
  feed_uri  = "https://builtin.example.com"
}
`, localName, localName),
				ExpectError: regexp.MustCompile(`value\s+must\s+be\s+one\s+of:`),
			},
		},
	})
}

// Octopus refuses a name another Platform Hub feed already has, which is the
// instance wide uniqueness a space scoped feed does not have to answer to.
func TestAccPlatformHubFeedDuplicateName(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "%[1]s_one" {
  name      = "%[2]s"
  feed_type = "Docker"
  feed_uri  = "https://duplicate.example.com"
}

resource "octopusdeploy_platform_hub_feed" "%[1]s_two" {
  name       = "%[2]s"
  feed_type  = "Helm"
  feed_uri   = "https://duplicate.example.com/charts"
  depends_on = [octopusdeploy_platform_hub_feed.%[1]s_one]
}
`, name, name+" duplicate"),
				ExpectError: regexp.MustCompile(`A platform hub\s+feed with this name already exists`),
			},
		},
	})
}

func TestFilterPlatformHubFeeds(t *testing.T) {
	feeds := []*platformHubFeed{
		{ID: "Feeds-1", Name: "Docker registry", FeedType: "Docker"},
		{ID: "Feeds-2", Name: "NuGet gallery", FeedType: "NuGet"},
		{ID: "Feeds-3", Name: "docker cache", FeedType: "Docker"},
	}

	byID := filterPlatformHubFeeds(feeds, []string{"Feeds-1", "Feeds-99"}, nil, "", "")
	require.Len(t, byID, 1)
	require.Equal(t, "Feeds-1", byID[0].ID)

	byType := filterPlatformHubFeeds(feeds, nil, []string{"Docker", "Helm"}, "", "")
	require.Len(t, byType, 2)

	// The name is matched whole, so only the feed that carries it is answered.
	exact := filterPlatformHubFeeds(feeds, nil, nil, "NuGet gallery", "")
	require.Len(t, exact, 1)
	require.Equal(t, "Feeds-2", exact[0].ID)

	// Octopus takes a name without regard to case, and the provider matches the
	// whole name the same way.
	require.Len(t, filterPlatformHubFeeds(feeds, nil, nil, "DOCKER CACHE", ""), 1)

	// A name that is only part of the name of a feed matches nothing, because the
	// name is an exact filter.
	require.Empty(t, filterPlatformHubFeeds(feeds, nil, nil, "docker", ""))

	partial := filterPlatformHubFeeds(feeds, nil, nil, "", "DOCKER")
	require.Len(t, partial, 2)

	require.Empty(t, filterPlatformHubFeeds(feeds, nil, nil, "missing", ""))
}

func TestPagePlatformHubFeeds(t *testing.T) {
	feeds := []*platformHubFeed{
		{ID: "Feeds-1"},
		{ID: "Feeds-2"},
		{ID: "Feeds-3"},
	}

	require.Len(t, pagePlatformHubFeeds(feeds, 0, 0), 3)
	require.Len(t, pagePlatformHubFeeds(feeds, 1, 0), 2)
	require.Len(t, pagePlatformHubFeeds(feeds, 0, 2), 2)
	require.Len(t, pagePlatformHubFeeds(feeds, 2, 2), 1)
	require.Empty(t, pagePlatformHubFeeds(feeds, 5, 2))
}

// The Platform Hub reports the workload identity properties of a feed that has
// none as an empty set, which the resource reads as no workload identity at all.
func TestIsEmptyPlatformHubFeedOidcAuthentication(t *testing.T) {
	require.True(t, isEmptyPlatformHubFeedOidcAuthentication(&platformHubFeedOidcAuthentication{
		SessionDuration: "",
		Audience:        "",
		SubjectKeys:     []string{},
		RoleArn:         "",
		ClientId:        "",
		TenantId:        "",
	}))

	require.False(t, isEmptyPlatformHubFeedOidcAuthentication(&platformHubFeedOidcAuthentication{
		Audience: "octopus",
	}))

	require.False(t, isEmptyPlatformHubFeedOidcAuthentication(&platformHubFeedOidcAuthentication{
		SubjectKeys: []string{"space"},
	}))
}

func testAccCheckPlatformHubFeedExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		feed, err := getPlatformHubFeed(octoClient, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving Platform Hub feed: %s", err)
		}

		if feed == nil {
			return fmt.Errorf("no Platform Hub feed with the ID %s", rs.Primary.ID)
		}

		if feed.Name != rs.Primary.Attributes["name"] {
			return fmt.Errorf("the Platform Hub feed %s is named %q rather than %q", rs.Primary.ID, feed.Name, rs.Primary.Attributes["name"])
		}

		return nil
	}
}

func testAccCheckPlatformHubFeedDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_platform_hub_feed" {
			continue
		}

		if _, err := getPlatformHubFeed(octoClient, rs.Primary.ID); err == nil {
			return fmt.Errorf("the Platform Hub feed %s still exists", rs.Primary.ID)
		}
	}

	return nil
}

func testAccCapturePlatformHubFeedID(name string, id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		*id = rs.Primary.ID
		return nil
	}
}

func testAccCheckPlatformHubFeedIDUnchanged(name string, id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID != *id {
			return fmt.Errorf("the Platform Hub feed %s should have been modified rather than replaced", *id)
		}

		return nil
	}
}

func testAccCheckPlatformHubFeedIDChanged(name string, id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == *id {
			return fmt.Errorf("the Platform Hub feed %s should have been replaced", *id)
		}

		return nil
	}
}

func testAccPlatformHubFeedDockerConfig(resourceID string, name string, feedUri string, username string, password string) string {
	attributes := fmt.Sprintf(`
  name      = %q
  feed_type = "Docker"
  feed_uri  = %q
`, name, feedUri)

	if username != "" {
		attributes += fmt.Sprintf("  username = %q\n", username)
	}

	if password != "" {
		attributes += fmt.Sprintf("  password = %q\n", password)
	}

	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "%s" {%s}
`, resourceID, attributes)
}

func testAccPlatformHubFeedHelmConfig(resourceID string, name string, feedUri string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "%s" {
  name      = %q
  feed_type = "Helm"
  feed_uri  = %q
}
`, resourceID, name, feedUri)
}

func testAccPlatformHubFeedNuGetConfig(resourceID string, name string, feedUri string, downloadAttempts int, downloadRetryBackoffSeconds int, enhancedMode bool) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "%s" {
  name                           = %q
  feed_type                      = "NuGet"
  feed_uri                       = %q
  download_attempts              = %d
  download_retry_backoff_seconds = %d
  enhanced_mode                  = %t
}
`, resourceID, name, feedUri, downloadAttempts, downloadRetryBackoffSeconds, enhancedMode)
}

func testAccPlatformHubFeedS3Config(resourceID string, name string, bucketName string, accessKey string, secretKey string, region string, useMachineCredentials bool) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "%s" {
  name                    = %q
  feed_type               = "S3"
  feed_uri                = %q
  access_key              = %q
  secret_key              = %q
  region                  = %q
  use_machine_credentials = %t
}
`, resourceID, name, bucketName, accessKey, secretKey, region, useMachineCredentials)
}

func testAccPlatformHubFeedAwsElasticContainerRegistryConfig(resourceID string, name string, region string, accessKey string, secretKey string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "%s" {
  name        = %q
  feed_type   = "AwsElasticContainerRegistry"
  region      = %q
  access_key  = %q
  secret_key  = %q
}
`, resourceID, name, region, accessKey, secretKey)
}

func testAccPlatformHubFeedAwsElasticContainerRegistryOidcConfig(resourceID string, name string, region string, roleArn string, sessionDuration string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "%s" {
  name      = %q
  feed_type = "AwsElasticContainerRegistry"
  region    = %q
  oidc_authentication = {
    role_arn         = %q
    audience         = "octopus-registry"
    session_duration = %q
    subject_keys     = ["space", "project"]
  }
}
`, resourceID, name, region, roleArn, sessionDuration)
}

func testAccPlatformHubFeedGcsStorageConfig(resourceID string, name string, project string, serviceAccountJsonKey string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "%s" {
  name                           = %q
  feed_type                      = "GcsStorage"
  project                        = %q
  use_service_account_key        = true
  service_account_json_key       = %q
  download_attempts              = 6
  download_retry_backoff_seconds = 7
}
`, resourceID, name, project, serviceAccountJsonKey)
}

func testAccPlatformHubFeedSlugConfig(resourceID string, name string, slug string, feedUri string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "%s" {
  name      = %q
  slug      = %q
  feed_type = "Docker"
  feed_uri  = %q
}
`, resourceID, name, slug, feedUri)
}
