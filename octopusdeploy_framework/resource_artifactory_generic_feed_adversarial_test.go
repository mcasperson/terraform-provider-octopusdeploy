package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const artifactoryFeedType = "octopusdeploy_artifactory_generic_feed"

func artifactoryFeedHCL(name, uri string, extra string) string {
	return fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = %q\n repository = \"r\"\n %s\n}\n", artifactoryFeedType, name, uri, extra)
}

// artifactoryFeedHasPassword checks what Octopus holds, because the state can't tell.
func artifactoryFeedHasPassword(t *testing.T, id *string, expected bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		password, _ := feedDocument(t, *id, nil)["Password"].(map[string]any)
		if password["HasValue"] != expected {
			return fmt.Errorf("Octopus holds the password %v", password)
		}
		return nil
	}
}

// A password that was removed in Octopus planned no change, so the feed stayed anonymous.
func TestAccArtifactoryFeedRemovedPasswordIsPlannedAgain(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	config := artifactoryFeedHCL(name, "https://example.org", "username = \"u\"\npassword = \"p\"")
	feedTest(t, name,
		resource.TestStep{Config: config, Check: resource.ComposeTestCheckFunc(feedStringID(artifactoryFeedType, &id), artifactoryFeedHasPassword(t, &id, true))},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["Password"] = map[string]any{"HasValue": false} })
			},
			Config:           config,
			ConfigPlanChecks: feedAction(artifactoryFeedType, plancheck.ResourceActionUpdate),
			Check:            artifactoryFeedHasPassword(t, &id, true),
		},
		resource.TestStep{
			Config: artifactoryFeedHCL(name, "https://example.org", ""),
			Check:  artifactoryFeedHasPassword(t, &id, false),
		},
	)
}

// The first change after an import removed the password from Octopus, and the plan did not say so.
func TestAccArtifactoryFeedKeepsAPasswordItDoesNotKnow(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	feed, err := feeds.NewArtifactoryGenericFeed(name)
	require.NoError(t, err)
	feed.FeedURI, feed.Repository, feed.Password = "https://example.org", "r", core.NewSensitiveValue("p")
	created, err := feeds.Add(octoClient, feed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
	id := created.GetID()
	space := NewTestSpace(t)
	refused := regexp.MustCompile(`has\s+a\s+password\s+that\s+the\s+configuration\s+does\s+not\s+name`)

	feedTest(t, name,
		resource.TestStep{
			Config:             artifactoryFeedHCL(name, "https://example.org", ""),
			ResourceName:       artifactoryFeedType + ".test",
			ImportState:        true,
			ImportStateId:      id,
			ImportStatePersist: true,
		},
		resource.TestStep{Config: artifactoryFeedHCL(name+"2", "https://example.org/path", ""), Check: artifactoryFeedHasPassword(t, &id, true)},
		// Octopus would send the stored password to the new server, and a new feed would not have it.
		resource.TestStep{Config: artifactoryFeedHCL(name, "https://other.example.org", ""), ExpectError: refused},
		resource.TestStep{
			// The address is only known during the apply.
			Config:      "resource \"terraform_data\" \"uri\" {\n input = \"https://other.example.org\"\n}\n" + artifactoryFeedHCL(name, "${terraform_data.uri.output}", ""),
			ExpectError: refused,
		},
		resource.TestStep{Config: artifactoryFeedHCL(name, "https://example.org", fmt.Sprintf("space_id = %q", space.ID)), ExpectError: refused},
		resource.TestStep{
			Config:           artifactoryFeedHCL(name, "https://other.example.org", `password = "p2"`),
			ConfigPlanChecks: feedAction(artifactoryFeedType, plancheck.ResourceActionUpdate),
			Check:            artifactoryFeedHasPassword(t, &id, true),
		},
	)
}

// Octopus does not trim these values, but a change of the white space was not shown.
func TestAccArtifactoryFeedShowsAChangeOfWhiteSpace(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	config := artifactoryFeedHCL(name, "https://example.org", "username = \"u\"\npassword = \"p\"\nlayout_regex = \"a\"")
	steps := []resource.TestStep{{Config: config, Check: feedStringID(artifactoryFeedType, &id)}}
	for key, value := range map[string]string{"Username": " u", "LayoutRegex": "a "} {
		steps = append(steps, resource.TestStep{
			PreConfig:        func() { feedDocument(t, id, func(document map[string]any) { document[key] = value }) },
			Config:           config,
			ConfigPlanChecks: feedAction(artifactoryFeedType, plancheck.ResourceActionUpdate),
		})
	}
	feedTest(t, name, steps...)
}

// Each of these was created first and failed afterwards, or was stored although Octopus can't use it.
func TestAccArtifactoryFeedRefusesWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var steps []resource.TestStep
	for extra, message := range map[string]string{
		`package_acquisition_location_options = ["Server"]`:                    `package\s+acquisition\s+locations`,
		`package_acquisition_location_options = ["ExecutionTarget", "Server"]`: `package\s+acquisition\s+locations`,
		`package_acquisition_location_options = [null]`:                        `package\s+acquisition\s+locations`,
		`package_acquisition_location_options = []`:                            `package\s+acquisition\s+locations`,
		`space_id = ""`:  `length\s+must\s+be\s+at\s+least\s+1`,
		`password = " "`: `must\s+not\s+be\s+blank`,
	} {
		steps = append(steps, resource.TestStep{Config: artifactoryFeedHCL(name, "https://example.org", extra), PlanOnly: true, ExpectError: regexp.MustCompile(message)})
	}
	steps = append(steps, resource.TestStep{
		Config: artifactoryFeedHCL(name, "https://example.org", `package_acquisition_location_options = ["Server", "ExecutionTarget"]`),
	})
	feedTest(t, name, steps...)
}

func artifactoryFeedStringDiagnostics(attribute, value string) (errors, warnings int) {
	request := validator.StringRequest{ConfigValue: types.StringValue(value)}
	response := validator.StringResponse{}
	for _, v := range (schemas.ArtifactoryGenericFeedSchema{}).GetResourceSchema().Attributes[attribute].(resourceSchema.StringAttribute).Validators {
		v.ValidateString(context.Background(), request, &response)
	}
	return response.Diagnostics.ErrorsCount(), response.Diagnostics.WarningsCount()
}

func TestArtifactoryFeedAddresses(t *testing.T) {
	for address, expected := range map[string][2]int{
		"https://example.org":                 {0, 0},
		"HTTP://example.org:8081/proxy/":      {0, 0},
		" https://example.org/ ":              {0, 0},
		"https://[::1]:8081":                  {0, 0},
		"https://example.org/my-artifactory":  {0, 0},
		"https://example.org/artifactory":     {0, 1},
		"https://example.org/Artifactory//":   {0, 1},
		"https://user:secret@example.org":     {1, 0},
		"https://example.org?x=1":             {1, 0},
		"https://example.org/#":               {1, 0},
		"/etc/passwd":                         {1, 0},
		"file:///etc/passwd":                  {1, 0},
		"javascript:alert(1)":                 {1, 0},
		"https://":                            {1, 0},
		"example.org":                         {1, 0},
		"https://user:sec ret@example.org/%z": {1, 0},
		"":                                    {1, 0},
	} {
		errors, warnings := artifactoryFeedStringDiagnostics("feed_uri", address)
		require.Equal(t, expected, [2]int{errors, warnings}, address)
	}
}

func TestArtifactoryFeedLayouts(t *testing.T) {
	for layout, expected := range map[string]int{
		"":                                 0,
		`(?<module>[^/]+)-(?<baseRev>.+)`:  0,
		`(?'module'[^/]+)-(?'baseRev'.+)`:  0,
		`(?<module>[^/]+)-(.+)`:            1,
		`(?<Module>[^/]+)-(?<baserev>.+)`:  1,
		" ":                                1,
		`(?<modules>[^/]+)-(?<baseRev>.+)`: 1,
	} {
		errors, warnings := artifactoryFeedStringDiagnostics("layout_regex", layout)
		require.Equal(t, [2]int{0, expected}, [2]int{errors, warnings}, layout)
	}
}

func TestIsSameFeedServer(t *testing.T) {
	for other, expected := range map[string]bool{
		"https://example.org":          true,
		" https://EXAMPLE.org:443/a/ ": true,
		"http://example.org":           false,
		"https://example.org:8443":     false,
		"https://example.org.evil.com": false,
		"https://example.org@evil.com": false,
	} {
		require.Equal(t, expected, isSameFeedServer("https://example.org", other), other)
	}
}
