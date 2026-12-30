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

// TestAccServerNodeAdversarialRefusals covers values Octopus stores as an
// Int32 or rejects, which must be refused while planning instead of at apply.
func TestAccServerNodeAdversarialRefusals(t *testing.T) {
	if octoClient == nil {
		t.Skip("no Octopus client to find the server node with")
	}
	nodes, err := listServerNodes(octoClient, nil, "")
	if err != nil || len(nodes) == 0 {
		t.Fatalf("unable to list server nodes: %v", err)
	}
	name := nodes[0].Name
	cases := []struct {
		name    string
		config  string
		pattern string
	}{
		{"max above Int32", fmt.Sprintf("resource \"octopusdeploy_server_node\" \"test\" {\n  name = %q\n  max_concurrent_tasks = 2147483648\n}", name), `2147483648`},
		{"negative max", fmt.Sprintf("resource \"octopusdeploy_server_node\" \"test\" {\n  name = %q\n  max_concurrent_tasks = -1\n}", name), `between 0 and 2147483647`},
		{"blank name", `resource "octopusdeploy_server_node" "test" { name = "   " }`, `must not be blank`},
		{"empty name", `resource "octopusdeploy_server_node" "test" { name = "" }`, `must not be blank`},
		{"blank data source id", `data "octopusdeploy_server_nodes" "test" { ids = [""] }`, `must not be blank`},
		{"blank data source partial_name", `data "octopusdeploy_server_nodes" "test" { partial_name = "  " }`, `must not be blank`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{
					{Config: c.config, ExpectError: regexp.MustCompile(regexp.QuoteMeta(c.pattern))},
				},
			})
		})
	}
}

// TestAccServerNodeAdversarialImportByLowercaseID imports by a lower-case ID
// and by a lower-case name; Octopus GET is case-insensitive, so both must work.
func TestAccServerNodeAdversarialImportByLowercaseID(t *testing.T) {
	if octoClient == nil {
		t.Skip("no Octopus client to find the server node with")
	}
	nodes, err := listServerNodes(octoClient, nil, "")
	if err != nil || len(nodes) == 0 {
		t.Fatalf("unable to list server nodes: %v", err)
	}
	original := nodes[0]
	config := fmt.Sprintf(`
resource "octopusdeploy_server_node" "test" {
  name                   = %q
  max_concurrent_tasks   = %d
  is_in_maintenance_mode = %t
}
`, original.Name, original.MaxConcurrentTasks, original.IsInMaintenanceMode)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy: func(*terraform.State) error {
			node, err := getServerNode(octoClient, original.ID)
			if err != nil {
				return err
			}
			if node.MaxConcurrentTasks != original.MaxConcurrentTasks || node.IsInMaintenanceMode != original.IsInMaintenanceMode {
				return fmt.Errorf("destroy changed node %s to %d %t", original.ID, node.MaxConcurrentTasks, node.IsInMaintenanceMode)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{Config: config},
			{
				ResourceName:      "octopusdeploy_server_node.test",
				ImportState:       true,
				ImportStateId:     strings.ToLower(original.ID),
				ImportStateVerify: true,
			},
			{
				ResourceName:      "octopusdeploy_server_node.test",
				ImportState:       true,
				ImportStateId:     strings.ToLower(original.Name),
				ImportStateVerify: true,
			},
			{Config: config},
		},
	})
}

// TestAccServerNodeAdversarialOmittedAttributesPreserved checks that
// omitting max_concurrent_tasks / is_in_maintenance_mode on create and on
// update keeps the values Octopus already holds instead of resetting them.
func TestAccServerNodeAdversarialOmittedAttributesPreserved(t *testing.T) {
	if octoClient == nil {
		t.Skip("no Octopus client to find the server node with")
	}
	nodes, err := listServerNodes(octoClient, nil, "")
	if err != nil || len(nodes) == 0 {
		t.Fatalf("unable to list server nodes: %v", err)
	}
	original := nodes[0]
	changedTasks := original.MaxConcurrentTasks + 1
	restore := fmt.Sprintf(`
resource "octopusdeploy_server_node" "test" {
  name                   = %q
  max_concurrent_tasks   = %d
  is_in_maintenance_mode = %t
}
`, original.Name, original.MaxConcurrentTasks, original.IsInMaintenanceMode)

	check := func(tasks int64, drain bool) resource.TestCheckFunc {
		return func(*terraform.State) error {
			node, err := getServerNode(octoClient, original.ID)
			if err != nil {
				return err
			}
			if node.MaxConcurrentTasks != tasks || node.IsInMaintenanceMode != drain {
				return fmt.Errorf("expected %d %t, got %d %t", tasks, drain, node.MaxConcurrentTasks, node.IsInMaintenanceMode)
			}
			return nil
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             check(original.MaxConcurrentTasks, original.IsInMaintenanceMode),
		Steps: []resource.TestStep{
			{
				// Name only: both settings must be kept as Octopus holds them.
				Config: fmt.Sprintf(`resource "octopusdeploy_server_node" "test" { name = %q }`, original.Name),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_server_node.test", "max_concurrent_tasks", strconv.FormatInt(original.MaxConcurrentTasks, 10)),
					resource.TestCheckResourceAttr("octopusdeploy_server_node.test", "is_in_maintenance_mode", strconv.FormatBool(original.IsInMaintenanceMode)),
					check(original.MaxConcurrentTasks, original.IsInMaintenanceMode),
				),
			},
			{
				// Drain only: the task cap must be kept.
				Config: fmt.Sprintf(`
resource "octopusdeploy_server_node" "test" {
  name                   = %q
  is_in_maintenance_mode = true
}
`, original.Name),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_server_node.test", "max_concurrent_tasks", strconv.FormatInt(original.MaxConcurrentTasks, 10)),
					check(original.MaxConcurrentTasks, true),
				),
			},
			{
				// Task cap only: the drain state must be kept.
				Config: fmt.Sprintf(`
resource "octopusdeploy_server_node" "test" {
  name                 = %q
  max_concurrent_tasks = %d
}
`, original.Name, changedTasks),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_server_node.test", "is_in_maintenance_mode", "true"),
					check(changedTasks, true),
				),
			},
			{Config: restore, Check: check(original.MaxConcurrentTasks, original.IsInMaintenanceMode)},
		},
	})
}
