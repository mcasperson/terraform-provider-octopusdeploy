package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Adversarial tests for octopusdeploy_ssh_connection_worker, measured against
// the local server (2027.0.13664) and in the decompiled SshEndpointMapper /
// SshEndpointValidator:
//
//   - Octopus trims the worker name, host and fingerprint before storing them,
//     so padded values apply and then show a permanent diff; the server's
//     host checks are only length, no "://" and no ":<digits>", so hosts with
//     a path, user name, fragment or port are stored verbatim. The provider
//     now refuses padded/blank names, hosts that are not a plain hostname or
//     IPv4 address, and padded, blank or over-50-character fingerprints.
//   - Octopus canonicalises the space, machine policy and worker pool IDs and
//     answers the space the worker lives in. The read now keeps a configured
//     spelling that names the same ID and stores the answered space when
//     none was configured, and space_id replaces the worker instead of
//     failing every apply with a 404.
//   - Removing proxy_id out of band left the old value in state forever;
//     the read now always writes the proxy Octopus holds.
func TestSSHConnectionWorkerSpaceIDRequiresReplace(t *testing.T) {
	s := schemas.SSHConnectionWorkerSchema{}.GetResourceSchema()
	sa, ok := s.Attributes["space_id"].(resourceSchema.StringAttribute)
	if !ok {
		t.Fatalf("space_id is %T, expected StringAttribute", s.Attributes["space_id"])
	}
	if len(sa.PlanModifiers) < 2 {
		t.Errorf("space_id has %d plan modifiers, expected UseStateForUnknown and RequiresReplace", len(sa.PlanModifiers))
	}
}

func TestAccSSHConnectionWorkerAdversarialRefusals(t *testing.T) {
	parallelExclusive(t, "worker_fixtures")
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	worker := func(name, host, fingerprint, platform, pools string) string {
		return fmt.Sprintf(`resource "octopusdeploy_ssh_connection_worker" "test" {
  name              = %q
  machine_policy_id = "MachinePolicies-1"
  worker_pool_ids   = [%s]
  account_id        = "Accounts-1"
  host              = %q
  port              = 22
  fingerprint       = %q
  dotnet_platform   = %q
}`, name, pools, host, fingerprint, platform)
	}
	valid := worker(name, "worker.example.com", "SHA256: abc", "linux-x64", `"WorkerPools-1"`)

	for testName, test := range map[string]struct{ config, want string }{
		"padded name":          {worker(" "+name+" ", "worker.example.com", "SHA256: abc", "linux-x64", `"WorkerPools-1"`), "Padded Worker Name"},
		"blank name":           {worker("   ", "worker.example.com", "SHA256: abc", "linux-x64", `"WorkerPools-1"`), "Blank Worker Name"},
		"name too long":        {worker(strings.Repeat("x", 201), "worker.example.com", "SHA256: abc", "linux-x64", `"WorkerPools-1"`), "Worker Name Too Long"},
		"reserved name":        {worker("all", "worker.example.com", "SHA256: abc", "linux-x64", `"WorkerPools-1"`), "Reserved Worker Name"},
		"host with path":       {worker(name, "worker.example.com/path", "SHA256: abc", "linux-x64", `"WorkerPools-1"`), "not a valid host"},
		"host with user":       {worker(name, "user@worker.example.com", "SHA256: abc", "linux-x64", `"WorkerPools-1"`), "not a valid host"},
		"host with port":       {worker(name, "worker.example.com:22", "SHA256: abc", "linux-x64", `"WorkerPools-1"`), "not a valid host"},
		"host with space":      {worker(name, "worker example.com", "SHA256: abc", "linux-x64", `"WorkerPools-1"`), "not a valid host"},
		"padded host":          {worker(name, " worker.example.com ", "SHA256: abc", "linux-x64", `"WorkerPools-1"`), "must not have leading or trailing whitespace"},
		"ipv6 host":            {worker(name, "::1", "SHA256: abc", "linux-x64", `"WorkerPools-1"`), "not a valid host"},
		"padded fingerprint":   {worker(name, "worker.example.com", " SHA256: abc ", "linux-x64", `"WorkerPools-1"`), "Invalid Fingerprint"},
		"blank fingerprint":    {worker(name, "worker.example.com", "   ", "linux-x64", `"WorkerPools-1"`), "Invalid Fingerprint"},
		"long fingerprint":     {worker(name, "worker.example.com", strings.Repeat("a", 51), "linux-x64", `"WorkerPools-1"`), "Fingerprint Too Long"},
		"blank pool id":        {worker(name, "worker.example.com", "SHA256: abc", "linux-x64", `""`), "Invalid Worker Pool ID"},
		"padded pool id":       {worker(name, "worker.example.com", "SHA256: abc", "linux-x64", `" WorkerPools-1 "`), "Invalid Worker Pool ID"},
		"unsupported platform": {worker(name, "worker.example.com", "SHA256: abc", "windows-x64", `"WorkerPools-1"`), "Invalid Attribute Value Match"},
	} {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      test.config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(test.want),
				}},
			})
		})
	}
	_ = valid
}

func TestAccSSHConnectionWorkerSpaceIDConvergesAndReplaces(t *testing.T) {
	parallelExclusive(t, "worker_fixtures")
	space := NewTestSpace(t)
	second := NewTestSpace(t)
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_ssh_connection_worker." + localName
	id := ""
	saveID := resource.TestCheckResourceAttrWith(addr, "id", func(value string) error {
		id = value
		return nil
	})

	fixtures := func(suffix string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_machine_policy" "%[1]s" {
  name     = "%[1]s policy"
  space_id = %[2]s
}
resource "octopusdeploy_static_worker_pool" "%[1]s" {
  name       = "%[1]s pool"
  space_id   = %[2]s
  sort_order = 42
}
resource "octopusdeploy_ssh_key_account" "%[1]s" {
  name             = "%[1]s account"
  space_id         = %[2]s
  private_key_file = "[private_key_file]"
  username         = "[username]"
}
`, localName+suffix, func() string {
			if suffix == "" {
				return fmt.Sprintf("%q", space.ID)
			}
			return fmt.Sprintf("%q", second.ID)
		}())
	}

	worker := func(spaceAttribute, suffix string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_ssh_connection_worker" "%[1]s" {
  name              = "%[1]s worker"%[2]s
  machine_policy_id = octopusdeploy_machine_policy.%[3]s.id
  worker_pool_ids   = [octopusdeploy_static_worker_pool.%[3]s.id]
  account_id        = octopusdeploy_ssh_key_account.%[3]s.id
  host              = "worker.example.com"
  port              = 22
  fingerprint       = "SHA256: abc"
  dotnet_platform   = "linux-x64"
}
`, localName, spaceAttribute, localName+suffix)
	}

	config := func(spaceID string) string {
		spaceAttribute := ""
		if spaceID != "" {
			spaceAttribute = fmt.Sprintf("\n  space_id = %q", spaceID)
		}
		return space.ProviderConfig() + fixtures("") + worker(spaceAttribute, "")
	}

	replacedConfig := space.ProviderConfig() + fixtures("") + fixtures("_second") +
		worker(fmt.Sprintf("\n  space_id = %q", second.ID), "_second")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy: func(s *terraform.State) error {
			if _, err := workers.GetByID(second.Client, second.ID, id); err == nil {
				return fmt.Errorf("worker %s still exists in %s", id, second.ID)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: config(""),
				Check: resource.ComposeTestCheckFunc(
					saveID,
					resource.TestCheckResourceAttr(addr, "space_id", space.ID),
				),
			},
			{
				Config: config(space.ID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: saveID,
			},
			{
				Config: replacedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					saveID,
					func(*terraform.State) error {
						moved, err := workers.GetByID(second.Client, second.ID, id)
						if err != nil {
							return fmt.Errorf("worker was not recreated in %s: %w", second.ID, err)
						}
						if moved.SpaceID != second.ID {
							return fmt.Errorf("worker lives in %s, want %s", moved.SpaceID, second.ID)
						}
						return nil
					},
				),
			},
		},
	})
}
