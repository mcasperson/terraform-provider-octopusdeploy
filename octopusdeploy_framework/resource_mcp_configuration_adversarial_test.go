package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// The MCP controls section is a two-bool singleton: Octopus deserialises a
// write into McpControlsConfigurationSettings, where a missing or null
// property is refused (with a 500, not a 400) and a non-boolean one is
// coerced ("false" stores false, 1 stores true). The provider always sends
// the whole section - the settings Octopus holds with the managed values
// applied - so none of those paths is reachable from Terraform.

func mcpConfigurationConfig(name string, body string) string {
	return fmt.Sprintf("resource \"octopusdeploy_mcp_configuration\" %q {\n%s\n}\n", name, body)
}

func writeMcpControls(remote, local bool) error {
	return writeConfigurationSection(octoClient, mcpConfigurationSection(), map[string]any{
		"EnableRemoteMcp": remote,
		"EnableLocalMcp":  local,
	})
}

func setMcpControls(t *testing.T, remote, local bool) {
	t.Helper()
	require.NoError(t, writeMcpControls(remote, local))
}

func mcpConfigurationSection() schemas.ConfigurationSection {
	for _, section := range schemas.ConfigurationSections {
		if section.ResourceName == "mcp_configuration" {
			return section
		}
	}
	panic("there is no mcp_configuration section")
}

// testMcpConfiguration runs the steps and puts the controls back whatever
// happens, so the shared test server is left as it was found.
func testMcpConfiguration(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	TestAccPreCheck(t)
	section := mcpConfigurationSection()
	before, err := readConfigurationSection(octoClient, section)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, writeConfigurationSection(octoClient, section, before))
	})
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

func checkMcpControls(section schemas.ConfigurationSection, remote, local string) resource.TestCheckFunc {
	return testConfigurationSectionAPI(section, map[string]string{
		"EnableRemoteMcp": remote,
		"EnableLocalMcp":  local,
	})
}

// probeLocalMcpRequest makes a request with the user agent the locally
// installed MCP server sends, which is the only thing identifying it: Octopus
// refuses it with a 403 while EnableLocalMcp is off. The provider's own
// requests use a different user agent, so they are unaffected either way.
func probeLocalMcpRequest(want int) resource.TestCheckFunc {
	return func(*terraform.State) error {
		req, err := http.NewRequest(http.MethodGet, "/api/users/me", nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "ts-octopusdeploy octopus-mcp-server/adversarial-probe")
		resp, err := octoClient.HttpSession().DoRawRequest(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			return fmt.Errorf("a request from the local MCP user agent answered %d, expected %d", resp.StatusCode, want)
		}
		return nil
	}
}

// The import guard accepts only the singleton's fixed ID. Octopus itself
// matches the section ID case-insensitively, so "MCP-Controls" would work at
// the API; the provider refuses it and says which ID to use.
func TestMcpConfigurationImportStateRefusesWrongID(t *testing.T) {
	section := mcpConfigurationSection()
	require.Equal(t, "mcp-controls", section.ID, "there is no mcp_configuration section")

	// The guard refuses before it touches the state, so the refusals are
	// checked without a schema; the accepted ID is checked by the import
	// step of the acceptance test, which needs the schema and a live instance.
	r := &configurationSectionResource{section: section}
	for _, id := range []string{"bogus", "MCP-Controls", "mcp-controls/extra", "Spaces-1:mcp-controls", "", "mcp"} {
		resp := &fwresource.ImportStateResponse{}
		r.ImportState(context.Background(), fwresource.ImportStateRequest{ID: id}, resp)
		require.True(t, resp.Diagnostics.HasError(), "import with ID %q should be refused", id)
		require.Equal(t, "unexpected ID for MCP settings", resp.Diagnostics.Errors()[0].Summary())
	}
}

func TestAccMcpConfigurationAdversarialImportRefusesWrongID(t *testing.T) {
	parallelExclusive(t, "mcp_configuration")
	section := mcpConfigurationSection()
	address := "octopusdeploy_mcp_configuration.test"
	testMcpConfiguration(t,
		resource.TestStep{
			Config: mcpConfigurationConfig("test", "  enable_remote_mcp = true\n  enable_local_mcp  = true"),
			Check:  checkMcpControls(section, "true", "true"),
		},
		resource.TestStep{
			ResourceName:  address,
			ImportState:   true,
			ImportStateId: "bogus",
			ExpectError:   regexp.MustCompile(`unexpected ID for MCP settings`),
		},
		resource.TestStep{
			ResourceName:  address,
			ImportState:   true,
			ImportStateId: "MCP-Controls",
			ExpectError:   regexp.MustCompile(`unexpected ID for MCP settings`),
		},
		resource.TestStep{
			ResourceName:      address,
			ImportState:       true,
			ImportStateId:     section.ID,
			ImportStateVerify: true,
		},
	)
}

// Two resources that give one control different values would undo each other
// in every apply: Octopus replaces both properties on every write and holds
// no version of the document to refuse a stale one. The plan refuses the
// pair; resources that agree, or that each manage a different control, are
// fine.
func TestAccMcpConfigurationAdversarialConflictingResourcesRefused(t *testing.T) {
	parallelExclusive(t, "mcp_configuration")
	section := mcpConfigurationSection()
	conflict := mcpConfigurationConfig("a", "  enable_remote_mcp = true") +
		mcpConfigurationConfig("b", "  enable_remote_mcp = false")
	agreed := mcpConfigurationConfig("a", "  enable_remote_mcp = true\n  enable_local_mcp  = true") +
		mcpConfigurationConfig("b", "  enable_remote_mcp = true")
	complementary := mcpConfigurationConfig("a", "  enable_remote_mcp = false") +
		mcpConfigurationConfig("b", "  enable_local_mcp  = false")
	testMcpConfiguration(t,
		resource.TestStep{
			Config:      conflict,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`another resource gives enable_remote_mcp a different value`),
		},
		resource.TestStep{
			Config: agreed,
			Check:  checkMcpControls(section, "true", "true"),
		},
		// Each resource manages one control; each write sends the whole
		// section, so neither undoes the other's control.
		resource.TestStep{
			Config: complementary,
			Check:  checkMcpControls(section, "false", "false"),
		},
		resource.TestStep{
			Config: mcpConfigurationConfig("a", "  enable_remote_mcp = true") +
				mcpConfigurationConfig("b", "  enable_local_mcp  = false"),
			Check: checkMcpControls(section, "true", "false"),
		},
	)
}

// A control the configuration leaves out keeps the value Octopus holds, also
// when that value changes between the plan and the apply: the write sends
// what the server holds for it, and the next refresh reads it into the state.
func TestAccMcpConfigurationLeftOutKeepsTheValueInOctopus(t *testing.T) {
	parallelExclusive(t, "mcp_configuration")
	section := mcpConfigurationSection()
	setMcpControls(t, true, true)
	address := "octopusdeploy_mcp_configuration.test"
	onlyRemote := func(remote bool) string {
		return mcpConfigurationConfig("test", fmt.Sprintf("  enable_remote_mcp = %t", remote))
	}
	testMcpConfiguration(t,
		resource.TestStep{
			Config: onlyRemote(false),
			Check:  checkMcpControls(section, "false", "true"),
		},
		resource.TestStep{
			Config: onlyRemote(true),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return writeMcpControls(true, false)
			})}},
			Check: checkMcpControls(section, "true", "false"),
		},
		resource.TestStep{
			Config: onlyRemote(true),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(address, plancheck.ResourceActionNoop),
			}},
			Check: resource.TestCheckResourceAttr(address, "enable_local_mcp", "false"),
		},
	)
}

// A change made in Octopus after the resource was written must show in the
// next plan, and the apply must rewrite it: the read reports what the
// instance holds.
func TestAccMcpConfigurationAdversarialOutOfBandChangeShown(t *testing.T) {
	parallelExclusive(t, "mcp_configuration")
	section := mcpConfigurationSection()
	config := mcpConfigurationConfig("test", "  enable_remote_mcp = false\n  enable_local_mcp  = false")
	testMcpConfiguration(t,
		resource.TestStep{
			Config: config,
			Check:  checkMcpControls(section, "false", "false"),
		},
		resource.TestStep{
			PreConfig:          func() { setMcpControls(t, false, true) },
			Config:             config,
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
		},
		resource.TestStep{
			Config: config,
			Check:  checkMcpControls(section, "false", "false"),
		},
	)
}

// A resource that names no control adopts what the server holds without
// changing it: the write sends the settings back as they are.
func TestAccMcpConfigurationAdversarialCreateWithNothingNamedKeepsServerValues(t *testing.T) {
	parallelExclusive(t, "mcp_configuration")
	section := mcpConfigurationSection()
	setMcpControls(t, false, true)
	address := "octopusdeploy_mcp_configuration.test"
	testMcpConfiguration(t,
		resource.TestStep{
			Config: mcpConfigurationConfig("test", ""),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "enable_remote_mcp", "false"),
				resource.TestCheckResourceAttr(address, "enable_local_mcp", "true"),
				checkMcpControls(section, "false", "true"),
			),
		},
	)
}

// The control the resource writes is the one Octopus enforces: with
// enable_local_mcp off, a request from the user agent the local MCP server
// sends is refused with a 403, and with it on the same request gets through.
func TestAccMcpConfigurationAdversarialLocalMcpServerBlockedWhenDisabled(t *testing.T) {
	parallelExclusive(t, "mcp_configuration")
	section := mcpConfigurationSection()
	setMcpControls(t, true, true)
	config := func(local bool) string {
		return mcpConfigurationConfig("test", fmt.Sprintf("  enable_local_mcp  = %t", local))
	}
	testMcpConfiguration(t,
		resource.TestStep{
			Config: config(false),
			Check: resource.ComposeTestCheckFunc(
				checkMcpControls(section, "true", "false"),
				probeLocalMcpRequest(403),
			),
		},
		resource.TestStep{
			Config: config(true),
			Check: resource.ComposeTestCheckFunc(
				checkMcpControls(section, "true", "true"),
				probeLocalMcpRequest(200),
			),
		},
	)
}
