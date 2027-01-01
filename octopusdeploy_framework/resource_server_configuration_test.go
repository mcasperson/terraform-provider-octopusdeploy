package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// serverConfigurationHeld holds what the instance reported before the tests of
// this resource wrote to it. The instance has one server configuration and every
// space shares it, so these tests put it back the way they found it, which they
// can do because Octopus reports the one setting the configuration holds.
//
// What the instance held is captured once for a run of these tests rather than
// once per test, so every test puts the instance back as it was when the run
// began, which is what keeping the capture means a test of these tests cannot
// leave the instance holding a URI of its own.
var serverConfigurationHeld *serverConfiguration

// The instance holds one server configuration, so these tests write it, change
// it and put it back at the end of each one. The URIs named here name hosts that
// nothing reaches, which is what keeps a test writing one from pointing the
// instance at anything it would rather not be pointed at.
func TestAccServerConfiguration(t *testing.T) {
	parallelExclusive(t, "server_configuration")
	resourceName := "octopusdeploy_server_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckServerConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotServerConfiguration,
				Config:    testAccServerConfigurationConfig("https://octopus.example.com"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServerConfigurationURI("https://octopus.example.com"),
					resource.TestCheckResourceAttr(resourceName, "id", schemas.ServerConfigurationID),
					resource.TestCheckResourceAttr(resourceName, "server_uri", "https://octopus.example.com"),
				),
			},
			// The imported state is everything Octopus reports, which is
			// everything this resource holds.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     schemas.ServerConfigurationID,
				ImportStateVerify: true,
			},
			// The URI can be changed, and Octopus replaces the whole
			// configuration with every write, so the change lands on its own.
			{
				Config: testAccServerConfigurationConfig("https://octopus.example.com:8443"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServerConfigurationURI("https://octopus.example.com:8443"),
					resource.TestCheckResourceAttr(resourceName, "server_uri", "https://octopus.example.com:8443"),
				),
			},
		},
	})
}

// A configuration naming no URI keeps the URI the instance holds rather than
// clearing it, which is what a configuration written around a URI set in the web
// interface has to do to adopt it, and is not the same as naming nothing at all.
func TestAccServerConfigurationKeepsTheURITheInstanceHolds(t *testing.T) {
	parallelExclusive(t, "server_configuration")
	resourceName := "octopusdeploy_server_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckServerConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSetServerConfiguration("https://held.example.com"),
				Config:    testAccServerConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServerConfigurationURI("https://held.example.com"),
					resource.TestCheckResourceAttr(resourceName, "server_uri", "https://held.example.com"),
				),
			},
			// A URI named beside one the instance already holds replaces it the
			// same way a created configuration names one on an instance that has
			// never held one.
			{
				Config: testAccServerConfigurationConfig("https://octopus.example.com"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServerConfigurationURI("https://octopus.example.com"),
					resource.TestCheckResourceAttr(resourceName, "server_uri", "https://octopus.example.com"),
				),
			},
		},
	})
}

// Naming nothing at all clears the URI of the instance, which is the state an
// instance is installed holding, and is what returning it to answering wherever
// a URI is needed with one of its own listen prefixes is.
func TestAccServerConfigurationClearsTheURI(t *testing.T) {
	parallelExclusive(t, "server_configuration")
	resourceName := "octopusdeploy_server_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckServerConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotServerConfiguration,
				Config:    testAccServerConfigurationConfig("https://octopus.example.com"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServerConfigurationURI("https://octopus.example.com"),
					resource.TestCheckResourceAttr(resourceName, "server_uri", "https://octopus.example.com"),
				),
			},
			{
				Config: testAccServerConfigurationEmptyURIConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServerConfigurationHoldingNoURI(),
					resource.TestCheckResourceAttr(resourceName, "server_uri", ""),
				),
			},
			// A URI named again replaces the absence of one the same way it
			// replaces another URI.
			{
				Config: testAccServerConfigurationConfig("https://octopus.example.com"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServerConfigurationURI("https://octopus.example.com"),
					resource.TestCheckResourceAttr(resourceName, "server_uri", "https://octopus.example.com"),
				),
			},
		},
	})
}

// Octopus trims the URI it stores of surrounding whitespace and of any trailing
// slash, so this resource keeps the URI a configuration names as it is named and
// compares it to the trimmed URI of the instance under the same trimming, which
// leaves a URI written with a trailing slash with nothing left to change the next
// time the configuration is planned.
func TestAccServerConfigurationTrimsTheURIOctopusStores(t *testing.T) {
	parallelExclusive(t, "server_configuration")
	resourceName := "octopusdeploy_server_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckServerConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotServerConfiguration,
				Config:    testAccServerConfigurationConfig("https://octopus.example.com/"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServerConfigurationURI("https://octopus.example.com"),
					resource.TestCheckResourceAttr(resourceName, "server_uri", "https://octopus.example.com/"),
				),
			},
			{
				Config: testAccServerConfigurationConfig("  https://octopus.example.com//  "),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServerConfigurationURI("https://octopus.example.com"),
					resource.TestCheckResourceAttr(resourceName, "server_uri", "  https://octopus.example.com//  "),
				),
			},
			// The trimmed spelling of the same URI names the URI the instance
			// already holds, so the change settles on the name rather than on a
			// different URI.
			{
				Config: testAccServerConfigurationConfig("https://octopus.example.com"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServerConfigurationURI("https://octopus.example.com"),
					resource.TestCheckResourceAttr(resourceName, "server_uri", "https://octopus.example.com"),
				),
			},
		},
	})
}

// A URI changed on the instance behind Terraform's back is read back and
// corrected, because the configuration of the instance is what this resource
// reads rather than anything it remembers of its last write.
func TestAccServerConfigurationCorrectsAChangeMadeOutsideTerraform(t *testing.T) {
	parallelExclusive(t, "server_configuration")
	resourceName := "octopusdeploy_server_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckServerConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotServerConfiguration,
				Config:    testAccServerConfigurationConfig("https://octopus.example.com"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServerConfigurationURI("https://octopus.example.com"),
					resource.TestCheckResourceAttr(resourceName, "server_uri", "https://octopus.example.com"),
				),
			},
			{
				PreConfig: testAccSetServerConfiguration("https://changed.example.com"),
				Config:    testAccServerConfigurationConfig("https://octopus.example.com"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckServerConfigurationURI("https://octopus.example.com"),
					resource.TestCheckResourceAttr(resourceName, "server_uri", "https://octopus.example.com"),
				),
			},
		},
	})
}

// Octopus refuses a name it cannot read as a URI, and it refuses it without
// changing what it holds, so the URI of the instance is left as it was.
func TestAccServerConfigurationRefusesANameThatIsNotAURI(t *testing.T) {
	parallelExclusive(t, "server_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckServerConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotServerConfiguration,
				Config:    testAccServerConfigurationConfig("not a uri"),
				// The plan-time validator refuses this before Octopus is
				// asked, so the instance is left holding what it held.
				ExpectError: regexp.MustCompile(`Invalid Server URI`),
			},
		},
	})
}

func TestServerConfigurationPath(t *testing.T) {
	require.Equal(t, "/api/serverconfiguration", serverConfigurationPath())
}

func TestServerConfigurationRequest(t *testing.T) {
	// A configuration naming a URI writes the URI it names, and one naming the
	// empty string writes nothing, which is how Octopus is told to hold none:
	// the configuration it stores is replaced whole with every request.
	named := serverConfigurationRequest(&schemas.ServerConfigurationResourceModel{
		ServerUri: types.StringValue("https://octopus.example.com"),
	})

	require.Equal(t, "https://octopus.example.com", named.ServerUri)

	cleared := serverConfigurationRequest(&schemas.ServerConfigurationResourceModel{
		ServerUri: types.StringValue(""),
	})

	require.Equal(t, "", cleared.ServerUri)
}

func TestTrimServerURI(t *testing.T) {
	testCases := []struct {
		name     string
		named    string
		expected string
	}{
		{"a URI as stored is left alone", "https://octopus.example.com", "https://octopus.example.com"},
		{"a trailing slash is dropped", "https://octopus.example.com/", "https://octopus.example.com"},
		{"every trailing slash is dropped", "https://octopus.example.com///", "https://octopus.example.com"},
		{"surrounding whitespace is dropped", "  https://octopus.example.com  ", "https://octopus.example.com"},
		{"both are dropped together", " https://octopus.example.com/ ", "https://octopus.example.com"},
		{"nothing named is nothing held", "", ""},
		{"whitespace alone is nothing held", "   ", ""},
		{"a slash alone is nothing held", "/", ""},
		{"an interior slash is kept", "https://octopus.example.com/base", "https://octopus.example.com/base"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.expected, trimServerURI(testCase.named))
		})
	}
}

func TestServerURIsAgree(t *testing.T) {
	require.True(t, serverURIsAgree("https://octopus.example.com/", "https://octopus.example.com"))
	require.True(t, serverURIsAgree(" https://octopus.example.com// ", "https://octopus.example.com"))
	require.True(t, serverURIsAgree("", ""))

	// A name of only slashes is the nothing Octopus stores of it, so naming a
	// slash agrees with holding nothing however the two are written.
	require.True(t, serverURIsAgree("/", ""))

	require.False(t, serverURIsAgree("https://octopus.example.com", "https://octopus.example.org"))
}

func TestResolvedServerUri(t *testing.T) {
	// The URI a plan or a state holds is kept wherever the instance reports that
	// same URI trimmed, which is what a URI configured with a trailing slash
	// settles on.
	require.Equal(t, "https://octopus.example.com/", resolvedServerUri(types.StringValue("https://octopus.example.com/"), "https://octopus.example.com"))
	require.Equal(t, "https://octopus.example.com", resolvedServerUri(types.StringValue("https://octopus.example.com"), "https://octopus.example.com"))

	// Wherever the instance reports another URI, that is what is reported, which
	// is how a URI changed behind Terraform's back is brought back.
	require.Equal(t, "https://changed.example.com", resolvedServerUri(types.StringValue("https://octopus.example.com/"), "https://changed.example.com"))

	// A held value of nothing at all, and one still to be settled on, are both
	// answered with the URI of the instance.
	require.Equal(t, "https://octopus.example.com", resolvedServerUri(types.StringNull(), "https://octopus.example.com"))
	require.Equal(t, "https://octopus.example.com", resolvedServerUri(types.StringUnknown(), "https://octopus.example.com"))
	require.Equal(t, "", resolvedServerUri(types.StringNull(), ""))
}

func TestFlattenServerConfiguration(t *testing.T) {
	model := schemas.ServerConfigurationResourceModel{}

	flattenServerConfiguration(&serverConfiguration{
		ID:        schemas.ServerConfigurationID,
		ServerUri: "https://octopus.example.com",
	}, &model)

	require.Equal(t, schemas.ServerConfigurationID, model.ID.ValueString())
	require.Equal(t, "https://octopus.example.com", model.ServerUri.ValueString())

	// An instance holding no URI is reported as the empty string rather than as
	// nothing at all, which is the state an instance is installed holding.
	empty := schemas.ServerConfigurationResourceModel{}

	flattenServerConfiguration(&serverConfiguration{
		ID:        schemas.ServerConfigurationID,
		ServerUri: "",
	}, &empty)

	require.Equal(t, schemas.ServerConfigurationID, empty.ID.ValueString())
	require.Equal(t, "", empty.ServerUri.ValueString())
	require.False(t, empty.ServerUri.IsNull())

	// The URI a state holds is kept as it was named wherever the instance reports
	// that same URI trimmed, which is what a URI configured with a trailing slash
	// is read as, and what leaves such a configuration with nothing to change.
	named := schemas.ServerConfigurationResourceModel{
		ServerUri: types.StringValue("https://octopus.example.com/"),
	}

	flattenServerConfiguration(&serverConfiguration{
		ID:        schemas.ServerConfigurationID,
		ServerUri: "https://octopus.example.com",
	}, &named)

	require.Equal(t, "https://octopus.example.com/", named.ServerUri.ValueString())

	// Where the instance reports another URI altogether, that is what comes back.
	drifted := schemas.ServerConfigurationResourceModel{
		ServerUri: types.StringValue("https://octopus.example.com/"),
	}

	flattenServerConfiguration(&serverConfiguration{
		ID:        schemas.ServerConfigurationID,
		ServerUri: "https://changed.example.com",
	}, &drifted)

	require.Equal(t, "https://changed.example.com", drifted.ServerUri.ValueString())
}

func TestFlattenServerConfigurationDataSource(t *testing.T) {
	data := flattenServerConfigurationDataSource(&serverConfiguration{
		ID:        schemas.ServerConfigurationID,
		ServerUri: "https://octopus.example.com",
	})

	require.Equal(t, schemas.ServerConfigurationID, data.ID.ValueString())
	require.Equal(t, "https://octopus.example.com", data.ServerUri.ValueString())

	alone := flattenServerConfigurationDataSource(&serverConfiguration{
		ID:        schemas.ServerConfigurationID,
		ServerUri: "",
	})

	require.Equal(t, schemas.ServerConfigurationID, alone.ID.ValueString())
	require.Equal(t, "", alone.ServerUri.ValueString())
}

// testAccSnapshotServerConfiguration remembers what the instance holds before a
// test writes to it, because the instance holds one server configuration for
// every space it has.
//
// What the instance held is captured once per test. The harness asks for the
// pre-config of a step more than once - once for the apply and again for the plan
// it checks afterwards - and a second capture would remember the URI the test
// itself had just written, which is not the state the instance was found in and
// would leave that URI behind when the test ended.
func testAccSnapshotServerConfiguration() {
	if serverConfigurationHeld != nil {
		return
	}

	if octoClient == nil {
		return
	}

	configuration, err := getServerConfiguration(octoClient)
	if err != nil {
		panic(fmt.Sprintf("unable to read the server configuration before changing it: %s", err))
	}

	serverConfigurationHeld = configuration
}

// testAccSetServerConfiguration writes a URI to the instance before a test
// begins, which is how a URI set outside this resource - in the web interface, or
// by the configure command of the instance - is put in front of it. The capture of
// what the instance held is guarded, so asking for this pre-config twice leaves
// the same URI written rather than capturing what the first asking had already
// written.
func testAccSetServerConfiguration(serverURI string) func() {
	return func() {
		testAccSnapshotServerConfiguration()

		if octoClient == nil {
			return
		}

		if _, err := modifyServerConfiguration(octoClient, &serverConfiguration{ServerUri: serverURI}); err != nil {
			panic(fmt.Sprintf("unable to set the server configuration before the test: %s", err))
		}
	}
}

// testAccCheckServerConfigurationRestored puts the server configuration of the
// instance back as it was found, and fails when that did not take.
func testAccCheckServerConfigurationRestored(_ *terraform.State) error {
	if serverConfigurationHeld == nil {
		return fmt.Errorf("the server configuration of the instance was never captured, so it cannot be restored")
	}

	if _, err := modifyServerConfiguration(octoClient, &serverConfiguration{
		ServerUri: serverConfigurationHeld.ServerUri,
	}); err != nil {
		return fmt.Errorf("error restoring the server configuration: %s", err)
	}

	configuration, err := getServerConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving server configuration: %s", err)
	}

	if configuration.ServerUri != serverConfigurationHeld.ServerUri {
		return fmt.Errorf("the server configuration was not restored: ServerUri should be %q but is %q", serverConfigurationHeld.ServerUri, configuration.ServerUri)
	}

	return nil
}

// testAccCheckServerConfigurationLeftAlone asks the instance at the end of a test
// whether it still holds what it held before the test began, which is what a test
// refused before it wrote anything leaves behind.
func testAccCheckServerConfigurationLeftAlone(_ *terraform.State) error {
	if serverConfigurationHeld == nil {
		return fmt.Errorf("the server configuration of the instance was never captured, so it cannot be compared")
	}

	configuration, err := getServerConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving server configuration: %s", err)
	}

	if configuration.ServerUri != serverConfigurationHeld.ServerUri {
		return fmt.Errorf("the server configuration should have been left alone: ServerUri should be %q but is %q", serverConfigurationHeld.ServerUri, configuration.ServerUri)
	}

	return nil
}

// testAccCheckServerConfigurationURI asks the instance which URI it holds for
// itself, which is the only place the trimmed URI Octopus stores is known.
func testAccCheckServerConfigurationURI(serverURI string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getServerConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving server configuration: %s", err)
		}

		if configuration.ServerUri != serverURI {
			return fmt.Errorf("the server configuration should hold %q, but holds %q", serverURI, configuration.ServerUri)
		}

		return nil
	}
}

// testAccCheckServerConfigurationHoldingNoURI asks the instance whether it holds
// no URI at all, which is what naming nothing leaves behind, and is what an
// instance installed is found holding.
func testAccCheckServerConfigurationHoldingNoURI() resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getServerConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving server configuration: %s", err)
		}

		if configuration.ServerUri != "" {
			return fmt.Errorf("the server configuration should hold no URI, but holds %q", configuration.ServerUri)
		}

		return nil
	}
}

func testAccServerConfigurationConfig(serverURI string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_server_configuration" "acceptance" {
  server_uri = %q
}
`, serverURI)
}

// testAccServerConfigurationEmptyConfig names no URI at all, which is how a
// configuration asks for the URI the instance already holds rather than for
// nothing.
func testAccServerConfigurationEmptyConfig() string {
	return `
resource "octopusdeploy_server_configuration" "acceptance" {}
`
}

// testAccServerConfigurationEmptyURIConfig names nothing for the URI, which is
// how the URI of the instance is cleared rather than kept.
func testAccServerConfigurationEmptyURIConfig() string {
	return `
resource "octopusdeploy_server_configuration" "acceptance" {
  server_uri = ""
}
`
}
