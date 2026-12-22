package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestAccServerNode adopts the node the tests run against, changes its task
// cap and drains it, then puts both back as they were.
func TestAccServerNode(t *testing.T) {
	if octoClient == nil {
		t.Skip("no Octopus client to find the server node with")
	}
	nodes, err := listServerNodes(octoClient, nil, "")
	if err != nil || len(nodes) == 0 {
		t.Fatalf("unable to list server nodes: %v", err)
	}
	original := nodes[0]
	changedTasks := original.MaxConcurrentTasks + 1

	config := func(tasks int64, drain bool) string {
		return fmt.Sprintf(`
resource "octopusdeploy_server_node" "test" {
  name                   = %q
  max_concurrent_tasks   = %d
  is_in_maintenance_mode = %t
}

data "octopusdeploy_server_nodes" "test" {
  ids        = [octopusdeploy_server_node.test.id]
  depends_on = [octopusdeploy_server_node.test]
}

data "octopusdeploy_server_nodes" "partial" {
  partial_name = %q
  depends_on   = [octopusdeploy_server_node.test]
}
`, original.Name, tasks, drain, strings.ToLower(original.Name[1:]))
	}

	checkAPI := func(tasks int64, drain bool) resource.TestCheckFunc {
		return func(*terraform.State) error {
			node, err := getServerNode(octoClient, original.ID)
			if err != nil {
				return err
			}
			if node.MaxConcurrentTasks != tasks || node.IsInMaintenanceMode != drain {
				return fmt.Errorf("expected node %s to have MaxConcurrentTasks=%d IsInMaintenanceMode=%t, got %d %t",
					original.ID, tasks, drain, node.MaxConcurrentTasks, node.IsInMaintenanceMode)
			}
			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             checkAPI(original.MaxConcurrentTasks, original.IsInMaintenanceMode),
		Steps: []resource.TestStep{
			{
				Config: config(changedTasks, true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_server_node.test", "id", original.ID),
					resource.TestCheckResourceAttr("octopusdeploy_server_node.test", "max_concurrent_tasks", strconv.FormatInt(changedTasks, 10)),
					resource.TestCheckResourceAttr("octopusdeploy_server_node.test", "is_in_maintenance_mode", "true"),
					resource.TestCheckResourceAttr("data.octopusdeploy_server_nodes.test", "server_nodes.#", "1"),
					resource.TestCheckResourceAttr("data.octopusdeploy_server_nodes.test", "server_nodes.0.name", original.Name),
					resource.TestCheckResourceAttr("data.octopusdeploy_server_nodes.test", "server_nodes.0.max_concurrent_tasks", strconv.FormatInt(changedTasks, 10)),
					resource.TestCheckResourceAttr("data.octopusdeploy_server_nodes.test", "server_nodes.0.is_in_maintenance_mode", "true"),
					resource.TestCheckTypeSetElemNestedAttrs("data.octopusdeploy_server_nodes.partial", "server_nodes.*", map[string]string{"id": original.ID}),
					checkAPI(changedTasks, true),
				),
			},
			{
				ResourceName:      "octopusdeploy_server_node.test",
				ImportState:       true,
				ImportStateId:     original.Name,
				ImportStateVerify: true,
			},
			{
				Config: config(original.MaxConcurrentTasks, original.IsInMaintenanceMode),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_server_node.test", "max_concurrent_tasks", strconv.FormatInt(original.MaxConcurrentTasks, 10)),
					checkAPI(original.MaxConcurrentTasks, original.IsInMaintenanceMode),
				),
			},
		},
	})
}

func TestAccServerNodeMissingNode(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "octopusdeploy_server_node" "test" {
  name = "no-such-node"
}
`,
				ExpectError: regexp.MustCompile(`no Octopus Server node named "no-such-node" is registered`),
			},
		},
	})
}
