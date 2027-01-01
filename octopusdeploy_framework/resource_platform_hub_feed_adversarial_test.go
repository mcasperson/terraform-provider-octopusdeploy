package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func newPlatformHubFeedPlan(feedType string) schemas.PlatformHubFeedResourceModel {
	return schemas.PlatformHubFeedResourceModel{
		Name:                        types.StringValue("feed"),
		FeedType:                    types.StringValue(feedType),
		UseMachineCredentials:       types.BoolValue(false),
		EnhancedMode:                types.BoolValue(false),
		UseServiceAccountKey:        types.BoolValue(false),
		DownloadAttempts:            types.Int64Value(5),
		DownloadRetryBackoffSeconds: types.Int64Value(10),
	}
}

func platformHubFeedPlanErrors(plan schemas.PlatformHubFeedResourceModel) []string {
	diags := &diag.Diagnostics{}
	validatePlatformHubFeedPlan(plan, diags)
	summaries := []string{}
	for _, diagnostic := range diags.Errors() {
		summaries = append(summaries, diagnostic.Summary())
	}
	return summaries
}

// The endpoints take a download policy of the container registries between 1
// and 5 attempts and a back off between 0 and 3600 seconds, a repository and a
// region of the two AWS feed types, a pair of credentials of an S3 bucket that
// does not use the credentials of the worker, and a URI that reads as an
// absolute one. Each of these is refused during an apply, and a configuration
// that replaces a feed is destroyed before the refusal, so the plan refuses it.
func TestValidatePlatformHubFeedPlan(t *testing.T) {
	for label, test := range map[string]func(t *testing.T){
		"container registry download policy": func(t *testing.T) {
			for _, feedType := range []string{"Docker", "AzureContainerRegistry", "GoogleContainerRegistry"} {
				plan := newPlatformHubFeedPlan(feedType)
				plan.FeedUri = types.StringValue("https://registry.example.com/v2")
				require.Empty(t, platformHubFeedPlanErrors(plan), feedType)

				plan.DownloadAttempts = types.Int64Value(6)
				require.Equal(t, []string{"Invalid DownloadAttempts"}, platformHubFeedPlanErrors(plan), feedType)
				plan.DownloadAttempts = types.Int64Value(5)
				require.Empty(t, platformHubFeedPlanErrors(plan), feedType)

				plan.DownloadRetryBackoffSeconds = types.Int64Value(3601)
				require.Equal(t, []string{"Invalid DownloadRetryBackoffSeconds"}, platformHubFeedPlanErrors(plan), feedType)
				plan.DownloadRetryBackoffSeconds = types.Int64Value(0)
				require.Empty(t, platformHubFeedPlanErrors(plan), feedType)
			}
		},
		"nuget has no container registry limits": func(t *testing.T) {
			plan := newPlatformHubFeedPlan("NuGet")
			plan.FeedUri = types.StringValue("https://nuget.example.com/v3/index.json")
			plan.DownloadAttempts = types.Int64Value(1000)
			plan.DownloadRetryBackoffSeconds = types.Int64Value(100000)
			require.Empty(t, platformHubFeedPlanErrors(plan))
		},
		"nuget credentials need an http uri": func(t *testing.T) {
			plan := newPlatformHubFeedPlan("NuGet")
			plan.FeedUri = types.StringValue("file:///var/feeds/nuget")
			require.Empty(t, platformHubFeedPlanErrors(plan))

			plan.Username = types.StringValue("user")
			require.Equal(t, []string{"Username and Password, are only supported for HTTP/HTTPS feeds"}, platformHubFeedPlanErrors(plan))

			plan.FeedUri = types.StringValue("https://nuget.example.com/v3/index.json")
			require.Empty(t, platformHubFeedPlanErrors(plan))
		},
		"artifactory generic needs a repository": func(t *testing.T) {
			plan := newPlatformHubFeedPlan("ArtifactoryGeneric")
			plan.FeedUri = types.StringValue("https://artifactory.example.com/artifactory")
			require.Equal(t, []string{"The Repository field is required."}, platformHubFeedPlanErrors(plan))

			plan.Repository = types.StringValue("repo")
			require.Empty(t, platformHubFeedPlanErrors(plan))
		},
		"elastic container registry needs a region and credentials": func(t *testing.T) {
			plan := newPlatformHubFeedPlan("AwsElasticContainerRegistry")
			require.Equal(t, []string{"The Region field is required.", "The registry has no credentials"}, platformHubFeedPlanErrors(plan))

			plan.Region = types.StringValue("us-east-1")
			require.Equal(t, []string{"The registry has no credentials"}, platformHubFeedPlanErrors(plan))

			plan.AccessKey = types.StringValue("AKIAIOSFODNN7EXAMPLE")
			require.Equal(t, []string{"The access key has no secret key"}, platformHubFeedPlanErrors(plan))

			plan.SecretKey = types.StringValue("wJalrXUtnFEMI/bucket")
			require.Empty(t, platformHubFeedPlanErrors(plan))
		},
		"elastic container registry ignores a workload identity beside an access key": func(t *testing.T) {
			plan := newPlatformHubFeedPlan("AwsElasticContainerRegistry")
			plan.Region = types.StringValue("us-east-1")
			plan.AccessKey = types.StringValue("AKIAIOSFODNN7EXAMPLE")
			plan.SecretKey = types.StringValue("wJalrXUtnFEMI/bucket")
			plan.OidcAuthentication = &schemas.PlatformHubFeedOidcAuthenticationResourceModel{RoleArn: types.StringValue("arn")}

			diags := &diag.Diagnostics{}
			validatePlatformHubFeedPlan(plan, diags)
			require.False(t, diags.HasError())
			require.Len(t, diags.Warnings(), 1)
			require.Equal(t, "Octopus ignores oidc_authentication", diags.Warnings()[0].Summary())
		},
		"elastic container registry with the credentials of the worker needs none": func(t *testing.T) {
			plan := newPlatformHubFeedPlan("AwsElasticContainerRegistry")
			plan.Region = types.StringValue("us-east-1")
			plan.UseMachineCredentials = types.BoolValue(true)
			require.Empty(t, platformHubFeedPlanErrors(plan))
		},
		"s3 needs a pair of credentials": func(t *testing.T) {
			plan := newPlatformHubFeedPlan("S3")
			plan.FeedUri = types.StringValue("octopus-test-bucket")
			require.Equal(t, []string{"AccessKey and SecretKey are required"}, platformHubFeedPlanErrors(plan))

			plan.AccessKey = types.StringValue("AKIAIOSFODNN7EXAMPLE")
			require.Equal(t, []string{"AccessKey and SecretKey are required"}, platformHubFeedPlanErrors(plan))

			plan.SecretKey = types.StringValue("wJalrXUtnFEMI/bucket")
			require.Empty(t, platformHubFeedPlanErrors(plan))

			plan.SecretKey = types.StringValue(" ")
			require.Equal(t, []string{"AccessKey and SecretKey are required"}, platformHubFeedPlanErrors(plan))

			plan.UseMachineCredentials = types.BoolValue(true)
			require.Empty(t, platformHubFeedPlanErrors(plan))
		},
		"the feed types that address a feed by a uri require one": func(t *testing.T) {
			for _, feedType := range []string{"NuGet", "Docker", "Maven", "GitHub", "Helm", "ArtifactoryGeneric", "Npm", "PyPi", "AzureContainerRegistry", "GoogleContainerRegistry"} {
				plan := newPlatformHubFeedPlan(feedType)
				if feedType == "ArtifactoryGeneric" {
					// An Artifactory generic feed reads its packages from a repository, so the plan names one for the only error left to be the URI's.
					plan.Repository = types.StringValue("repo")
				}
				require.Equal(t, []string{"The FeedUri field is required."}, platformHubFeedPlanErrors(plan), feedType)

				plan.FeedUri = types.StringValue("not a uri")
				require.Len(t, platformHubFeedPlanErrors(plan), 1, feedType)

				plan.FeedUri = types.StringValue("  https://padded.example.com/v2  ")
				require.Empty(t, platformHubFeedPlanErrors(plan), feedType)
			}
		},
		"the uri types octopus does not read as a uri are left alone": func(t *testing.T) {
			// An S3 bucket names its bucket, an elastic container registry its
			// region, and a Google Cloud storage feed its project, so none of
			// them is addressed by a URI the plan reads. Each of the first two is
			// given the configuration its own checks need, so the only question
			// left is that no URI check runs for it: a bucket name that is not a
			// URI, or no URI at all, would be refused for a URI type.
			s3 := newPlatformHubFeedPlan("S3")
			s3.FeedUri = types.StringValue("example-bucket")
			s3.UseMachineCredentials = types.BoolValue(true)
			require.Empty(t, platformHubFeedPlanErrors(s3))

			ecr := newPlatformHubFeedPlan("AwsElasticContainerRegistry")
			ecr.Region = types.StringValue("us-east-1")
			ecr.UseMachineCredentials = types.BoolValue(true)
			require.Empty(t, platformHubFeedPlanErrors(ecr))

			require.Empty(t, platformHubFeedPlanErrors(newPlatformHubFeedPlan("GcsStorage")))
		},
		"an oci registry needs the oci scheme": func(t *testing.T) {
			plan := newPlatformHubFeedPlan("OciRegistry")
			plan.FeedUri = types.StringValue("https://registry.example.com")
			require.Len(t, platformHubFeedPlanErrors(plan), 1)

			plan.FeedUri = types.StringValue("oci://registry.example.com/chart")
			require.Empty(t, platformHubFeedPlanErrors(plan))

			plan.FeedUri = types.StringValue("OCI://registry.example.com/chart")
			require.Empty(t, platformHubFeedPlanErrors(plan))
		},
		"unknown values are left out": func(t *testing.T) {
			plan := newPlatformHubFeedPlan("Docker")
			plan.FeedUri = types.StringUnknown()
			plan.DownloadAttempts = types.Int64Unknown()
			require.Empty(t, platformHubFeedPlanErrors(plan))
		},
	} {
		t.Run(label, test)
	}
}

// Octopus trims the surrounding white space from the address, the access key and
// the user name of a feed as it reads them, and takes the trailing slash of the
// address of an Artifactory generic feed. Answering with the trimmed value for a
// value that was only trimmed ended the apply with "Provider produced
// inconsistent result after apply", so the spelling the configuration holds is
// kept when Octopus answers the same value without it.
func TestPlatformHubFeedPreservedStringTrimmed(t *testing.T) {
	padded := types.StringValue("  https://padded.example.com/v2  ")

	// The configured spelling is kept when the answer differs only by white space.
	require.True(t, platformHubFeedPreservedStringTrimmed("https://padded.example.com/v2", padded, false).Equal(padded))

	// A value that changed beyond the white space is answered with what Octopus holds.
	require.True(t, platformHubFeedPreservedStringTrimmed("https://changed.example.com", padded, false).
		Equal(types.StringValue("https://changed.example.com")))

	// The address of an Artifactory generic feed loses its trailing slash as well.
	slash := types.StringValue("https://example.org/artifactory/")
	require.True(t, platformHubFeedPreservedStringTrimmed("https://example.org/artifactory", slash, true).Equal(slash))
	require.True(t, platformHubFeedPreservedStringTrimmed("https://example.org/other", slash, true).
		Equal(types.StringValue("https://example.org/other")))

	// Nothing answered keeps the configured value, and nothing configured takes the answer.
	require.True(t, platformHubFeedPreservedStringTrimmed("", padded, false).Equal(padded))
	require.True(t, platformHubFeedPreservedStringTrimmed("answered", types.StringNull(), false).
		Equal(types.StringValue("answered")))
	require.True(t, platformHubFeedPreservedStringTrimmed("answered", types.StringUnknown(), false).
		Equal(types.StringValue("answered")))
}

// Octopus answers a download policy only for the feed types that have one. A
// feed without one keeps the value the configuration holds rather than being
// answered with a default no deployment of the feed uses, and a zero back off,
// which the container registries accept, is kept as it is.
func TestPlatformHubFeedDownloadPolicyFlatten(t *testing.T) {
	attempts, zero := 3, 0

	plan := schemas.PlatformHubFeedResourceModel{
		DownloadAttempts:            types.Int64Value(9),
		DownloadRetryBackoffSeconds: types.Int64Value(9),
	}
	flattenPlatformHubFeed(&platformHubFeed{ID: "Feeds-1", FeedType: "Docker", DownloadAttempts: &attempts, DownloadRetryBackoffSeconds: &zero}, &plan)
	require.True(t, plan.DownloadAttempts.Equal(types.Int64Value(3)))
	require.True(t, plan.DownloadRetryBackoffSeconds.Equal(types.Int64Value(0)))

	// A feed type without a download policy keeps the configured values.
	plan = schemas.PlatformHubFeedResourceModel{
		DownloadAttempts:            types.Int64Value(5),
		DownloadRetryBackoffSeconds: types.Int64Value(0),
	}
	flattenPlatformHubFeed(&platformHubFeed{ID: "Feeds-2", FeedType: "Helm"}, &plan)
	require.True(t, plan.DownloadAttempts.Equal(types.Int64Value(5)))
	require.True(t, plan.DownloadRetryBackoffSeconds.Equal(types.Int64Value(0)))

	// A zero number of attempts is the zero a server that does not know the policy answers with.
	plan = schemas.PlatformHubFeedResourceModel{DownloadAttempts: types.Int64Value(5), DownloadRetryBackoffSeconds: types.Int64Value(10)}
	flattenPlatformHubFeed(&platformHubFeed{ID: "Feeds-3", FeedType: "Docker", DownloadAttempts: &zero}, &plan)
	require.True(t, plan.DownloadAttempts.Equal(types.Int64Value(5)))
}

// The data source reports a download policy only for the feed types that have
// one, rather than answering every feed with the defaults of the ones that do.
func TestPlatformHubFeedDataSourceHasNoInventedDownloadPolicy(t *testing.T) {
	value, diags := flattenPlatformHubFeedForDataSource(&platformHubFeed{ID: "Feeds-1", FeedType: "S3"})
	require.False(t, diags.HasError())
	attributes := value.(types.Object).Attributes()
	require.True(t, attributes["download_attempts"].IsNull())
	require.True(t, attributes["download_retry_backoff_seconds"].IsNull())

	attempts, backoff := 5, 10
	value, diags = flattenPlatformHubFeedForDataSource(&platformHubFeed{ID: "Feeds-2", FeedType: "Docker", DownloadAttempts: &attempts, DownloadRetryBackoffSeconds: &backoff})
	require.False(t, diags.HasError())
	attributes = value.(types.Object).Attributes()
	require.True(t, attributes["download_attempts"].Equal(types.Int64Value(5)))
	require.True(t, attributes["download_retry_backoff_seconds"].Equal(types.Int64Value(10)))
}

// The create endpoint of an elastic container registry stores the access key
// exactly as it is sent, while the modify endpoint trims it, so the request
// sends the trimmed key to keep a create and a modify of the same configuration
// storing the key AWS sees.
func TestPlatformHubFeedRequestTrimsTheEcrAccessKey(t *testing.T) {
	plan := newPlatformHubFeedPlan("AwsElasticContainerRegistry")
	plan.AccessKey = types.StringValue("  AKIAIOSFODNN7EXAMPLE  ")
	require.Equal(t, "AKIAIOSFODNN7EXAMPLE", platformHubFeedRequestFromPlan(plan).AccessKey)

	plan.FeedType = types.StringValue("S3")
	require.Equal(t, "  AKIAIOSFODNN7EXAMPLE  ", platformHubFeedRequestFromPlan(plan).AccessKey)
}

// The names and the slugs the endpoints refuse are refused by the plan, which
// is where a replacement has to be refused: a configuration that replaces a
// feed destroys it before the new one is created.
func TestAccPlatformHubFeedRefusesInvalidNamesAndSlugs(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckPlatformHubFeedDestroy,
		Steps: []resource.TestStep{
			{
				Config:      testAccPlatformHubFeedDockerConfig(name, "a/slash", "https://plan.example.com", "", ""),
				ExpectError: regexp.MustCompile(`contains\s+invalid\s+characters`),
			},
			{
				Config:      testAccPlatformHubFeedDockerConfig(name, "   ", "https://plan.example.com", "", ""),
				ExpectError: regexp.MustCompile(`The\s+Name\s+field\s+is\s+required`),
			},
			{
				Config:      testAccPlatformHubFeedSlugConfig(name, name, "Upper-Slug", "https://plan.example.com"),
				ExpectError: regexp.MustCompile(`must\s+contain\s+only\s+lowercase`),
			},
			{
				Config:      testAccPlatformHubFeedSlugConfig(name, name, "", "https://plan.example.com"),
				ExpectError: regexp.MustCompile(`must\s+contain\s+only\s+lowercase`),
			},
			// An invalid configuration must not be the last one, because the
			// destroy uses the last configuration.
			{Config: "# an invalid configuration must not be the last one"},
		},
	})
}

// The configurations the endpoints answer with an error only during an apply are
// refused by the plan, so a replacement of a feed is never destroyed for a
// configuration that could not be created.
func TestAccPlatformHubFeedRefusesIncompleteConfigurations(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	cases := map[string]struct {
		config   string
		expected *regexp.Regexp
	}{
		"container registry attempts": {
			config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "test" {
  name               = %q
  feed_type          = "Docker"
  feed_uri           = "https://plan.example.com/v2"
  download_attempts  = 6
}
`, name),
			expected: regexp.MustCompile(`must\s+be\s+between\s+1\s+and\s+5`),
		},
		"container registry back off": {
			config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "test" {
  name                           = %q
  feed_type                      = "Docker"
  feed_uri                       = "https://plan.example.com/v2"
  download_retry_backoff_seconds = 3601
}
`, name),
			expected: regexp.MustCompile(`must\s+be\s+between\s+0\s+and\s+3600`),
		},
		"missing repository": {
			config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "test" {
  name      = %q
  feed_type = "ArtifactoryGeneric"
  feed_uri  = "https://plan.example.com/artifactory"
}
`, name),
			expected: regexp.MustCompile(`The\s+Repository\s+field\s+is\s+required`),
		},
		"missing region": {
			config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "test" {
  name      = %q
  feed_type = "AwsElasticContainerRegistry"
}
`, name),
			expected: regexp.MustCompile(`The\s+Region\s+field\s+is\s+required`),
		},
		"access key without secret key": {
			config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "test" {
  name       = %q
  feed_type  = "AwsElasticContainerRegistry"
  region     = "us-east-1"
  access_key = "AKIAIOSFODNN7EXAMPLE"
}
`, name),
			expected: regexp.MustCompile(`access\s+key\s+has\s+no\s+secret\s+key`),
		},
		"missing secret key": {
			config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "test" {
  name       = %q
  feed_type  = "S3"
  feed_uri   = "octopus-test-bucket"
  access_key = "AKIAIOSFODNN7EXAMPLE"
  region     = "us-east-1"
}
`, name),
			expected: regexp.MustCompile(`AccessKey\s+and\s+SecretKey\s+are\s+required`),
		},
		"nuget credentials on a local path": {
			config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "test" {
  name      = %q
  feed_type = "NuGet"
  feed_uri  = "file:///var/feeds/nuget"
  username  = "user"
  password  = "secret"
}
`, name),
			expected: regexp.MustCompile(`only\s+supported\s+for\s+HTTP/HTTPS\s+feeds`),
		},
		"oci registry without the scheme": {
			config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "test" {
  name      = %q
  feed_type = "OciRegistry"
  feed_uri  = "https://plan.example.com"
}
`, name),
			expected: regexp.MustCompile(`must\s+start\s+with\s+.oci://`),
		},
		"missing feed uri": {
			config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "test" {
  name      = %q
  feed_type = "Docker"
}
`, name),
			expected: regexp.MustCompile(`The\s+FeedUri\s+field\s+is\s+required`),
		},
		"invalid feed uri": {
			config: fmt.Sprintf(`
resource "octopusdeploy_platform_hub_feed" "test" {
  name      = %q
  feed_type = "Docker"
  feed_uri  = "not a uri"
}
`, name),
			expected: regexp.MustCompile(`must\s+be\s+an\s+absolute\s+URI`),
		},
	}

	for label, testCase := range cases {
		t.Run(label, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{Config: testCase.config, ExpectError: testCase.expected},
					// An invalid configuration must not be the last one, because the
					// destroy uses the last configuration.
					{Config: "# an invalid configuration must not be the last one"},
				},
			})
		})
	}
}

// Octopus trims the address, the access key and the user name of a feed as it
// reads them, and takes the trailing slash of the address of an Artifactory
// generic feed. Each of these ended the apply with "Provider produced
// inconsistent result after apply", and each now converges: the apply succeeds
// and the plan after it is empty.
func TestAccPlatformHubFeedKeepsTheConfiguredValue(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"padded docker uri": `
resource "octopusdeploy_platform_hub_feed" "test" {
  name      = %q
  feed_type = "Docker"
  feed_uri  = "  https://padded.example.com/v2  "
}
`,
		"padded ecr access key": `
resource "octopusdeploy_platform_hub_feed" "test" {
  name       = %q
  feed_type  = "AwsElasticContainerRegistry"
  region     = "us-east-1"
  access_key = "  AKIAIOSFODNN7EXAMPLE  "
  secret_key = "wJalrXUtnFEMI/bucket"
}
`,
		"padded acr username": `
resource "octopusdeploy_platform_hub_feed" "test" {
  name      = %q
  feed_type = "AzureContainerRegistry"
  feed_uri  = "https://padded.example.com"
  username  = "  padded user  "
  password  = "secret"
}
`,
		"artifactory trailing slash": `
resource "octopusdeploy_platform_hub_feed" "test" {
  name       = %q
  feed_type  = "ArtifactoryGeneric"
  feed_uri   = "https://padded.example.com/artifactory/"
  repository = "repo"
}
`,
		"zero back off": `
resource "octopusdeploy_platform_hub_feed" "test" {
  name                           = %q
  feed_type                      = "Docker"
  feed_uri                       = "https://padded.example.com/v2"
  download_retry_backoff_seconds = 0
}
`,
	}

	for label, config := range cases {
		t.Run(label, func(t *testing.T) {
			name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				CheckDestroy:             testAccCheckPlatformHubFeedDestroy,
				Steps: []resource.TestStep{
					{Config: fmt.Sprintf(config, name)},
					// The framework plans again after each step and fails when
					// anything is left to change.
					{Config: fmt.Sprintf(config, name+"2")},
				},
			})
		})
	}
}

// Released servers up to at least 2027.0 ignore the endpoint of a Platform Hub
// feed and answer the feed without one, so they have nothing an update can lose.
func skipUnlessPlatformHubFeedsHoldAnEndpoint(t *testing.T) {
	t.Helper()
	machineCredentials := true
	feed, err := createPlatformHubFeed(octoClient, &platformHubFeed{
		Name:                  acctest.RandStringFromCharSet(20, acctest.CharSetAlpha),
		FeedType:              "S3",
		Region:                "us-west-2",
		UseMachineCredentials: &machineCredentials,
		Endpoint:              "https://custom.example.com:9000",
	})
	require.NoError(t, err)
	require.NoError(t, deletePlatformHubFeed(octoClient, feed.ID))
	if feed.Endpoint == "" {
		t.Skip("this Octopus Server does not store the endpoint of a Platform Hub feed")
	}
}

// The modify endpoint replaces the endpoint of an S3 bucket feed with the one
// the request names, and the resource has no attribute for it, so an update
// that named none cleared the endpoint a feed held. The endpoint is read back
// and sent with the update to keep it.
func TestAccPlatformHubFeedS3EndpointSurvivesUpdate(t *testing.T) {
	t.Parallel()
	TestAccPreCheck(t)
	skipUnlessPlatformHubFeedsHoldAnEndpoint(t)

	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_platform_hub_feed." + name
	var id string

	checkEndpoint := func(*terraform.State) error {
		feed, err := getPlatformHubFeed(octoClient, id)
		if err != nil {
			return err
		}
		if feed.Endpoint != "https://custom.example.com:9000" {
			return fmt.Errorf("the feed lost its endpoint, which Octopus now holds as %q", feed.Endpoint)
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckPlatformHubFeedDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPlatformHubFeedS3Config(name, name, "octopus-test-bucket", "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/bucket", "ap-southeast-2", false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPlatformHubFeedExists(resourceName),
					testAccCapturePlatformHubFeedID(resourceName, &id),
				),
			},
			{
				// The endpoint is set outside Terraform, because the resource has
				// no attribute for it.
				PreConfig: func() {
					feed, err := getPlatformHubFeed(octoClient, id)
					require.NoError(t, err)
					feed.Endpoint = "https://custom.example.com:9000"
					updated, err := updatePlatformHubFeed(octoClient, id, feed)
					require.NoError(t, err)
					require.Equal(t, "https://custom.example.com:9000", updated.Endpoint)
				},
				// The region change is an update of the feed, which sends the
				// endpoint the feed holds back with it.
				Config: testAccPlatformHubFeedS3Config(name, name, "octopus-test-bucket", "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/bucket", "us-west-2", false),
				Check:  checkEndpoint,
			},
			{
				Config: testAccPlatformHubFeedS3Config(name, name, "octopus-test-bucket", "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/bucket", "us-west-2", false),
				Check:  checkEndpoint,
			},
		},
	})
}
