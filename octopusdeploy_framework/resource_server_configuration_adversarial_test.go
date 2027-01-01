package octopusdeploy_framework

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Octopus stores userinfo, non-http schemes, queries, fragments and port 0
// verbatim, so the plan must refuse them before anything is written. Each
// case leaves the instance holding what it held before, which the
// CheckDestroy asserts.
func TestAccServerConfigurationRefusesDangerousURIsAtPlan(t *testing.T) {
	parallelExclusive(t, "server_configuration")
	for name, uri := range map[string]string{
		"credentials in userinfo": "https://user:pass@octopus.example.com",
		"javascript scheme":       "javascript:alert(1)",
		"ftp scheme":              "ftp://octopus.example.com",
		"protocol relative":       "//octopus.example.com",
		"query":                   "https://octopus.example.com?x=1",
		"fragment":                "https://octopus.example.com#frag",
		"port zero":               "https://octopus.example.com:0",
		"port too large":          "https://octopus.example.com:99999",
		"space in path":           "https://octopus.example.com/a b",
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				CheckDestroy:             testAccCheckServerConfigurationLeftAlone,
				Steps: []resource.TestStep{
					{
						PreConfig:   testAccSnapshotServerConfiguration,
						Config:      testAccServerConfigurationConfig(uri),
						ExpectError: regexp.MustCompile(`Invalid Server URI`),
					},
				},
			})
		})
	}
}

// Import accepts only the fixed ID of the singleton; any other ID would
// silently adopt the instance's configuration.
func TestAccServerConfigurationRefusesBogusImportID(t *testing.T) {
	parallelExclusive(t, "server_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckServerConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotServerConfiguration,
				Config:    testAccServerConfigurationConfig("https://octopus.example.com"),
			},
			{
				ResourceName:  "octopusdeploy_server_configuration.acceptance",
				ImportState:   true,
				ImportStateId: "bogus",
				ExpectError:   regexp.MustCompile(`only one server configuration`),
			},
		},
	})
}

// Two resources giving different URIs undo each other on every apply; the
// plan must refuse the conflict before anything is written.
func TestAccServerConfigurationRefusesConflictingResources(t *testing.T) {
	parallelExclusive(t, "server_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckServerConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotServerConfiguration,
				Config: `
resource "octopusdeploy_server_configuration" "first" {
  server_uri = "https://first.example.com"
}
resource "octopusdeploy_server_configuration" "second" {
  server_uri = "https://second.example.com"
}
`,
				ExpectError: regexp.MustCompile(`conflicting server configuration`),
			},
		},
	})
}
