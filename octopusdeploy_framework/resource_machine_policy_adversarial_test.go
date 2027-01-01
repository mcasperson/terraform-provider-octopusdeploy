package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machinepolicies"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Adversarial tests for octopusdeploy_machine_policy, measured on the local
// source build of Octopus (2027.1.1061) and read from MachinePolicyValidator,
// MachinePolicyCommandHandler.SanitizeCronExpression, CronExpressionParser and
// the Quantities retention rules of MachinePackageCacheRetentionPolicy:
//
//   - Octopus refuses a blank name, the name "all" in any case and a name of
//     more than 200 characters only when the policy is stored, which leaves the
//     resource behind after a failed create. The provider now refuses all three
//     while planning, along with the connection setting ranges Octopus enforces
//     (a connect timeout of at least 10 seconds, a retry time limit and a
//     polling request queue timeout of at most 30 minutes, a retry count
//     greater than 1 that fits an Int32, and a retry sleep interval of at
//     least 1), the 10240 character description cap, and the health check
//     interval and timezone bounds.
//   - A Quantities package cache retention policy without units, or with a
//     package count of zero or a version count of zero or less, is answered
//     with "Specified argument was out of the range of valid values" or a
//     message about a positive integer, and the create fails. The shapes Octopus
//     cannot store are now refused while planning.
//   - Octopus trims the description as it stores it, so a padded description
//     planned an update forever; the configured spelling is now kept when only
//     white space differs.
//   - go-octopusdeploy omits an empty Description and Octopus keeps the stored
//     description when the field is absent, so `description = ""` could never
//     converge; the update now forces the field onto the wire.
//   - Octopus re-spells a cron expression as it stores it (month and day-of-week
//     names in three letters, white space collapsed), so a configuration naming
//     "JAN" or "mon" planned an update forever; the configured spelling is kept
//     when only the spelling differs.
//   - The provider used to force the health check interval to zero whenever a
//     cron expression was set, storing an interval the configuration does not
//     hold while the 24 hour default planned a change on every plan. Octopus
//     stores the cron expression and the interval independently and schedules
//     from the cron expression, so both are now sent as configured.
//   - Deleting a policy that is already gone answered a 404 and blocked
//     `terraform destroy`; the delete now treats a missing policy as deleted.
//   - Octopus answers space IDs in its own spelling and looks them up
//     case-insensitively, so a configuration spelling the space ID in another
//     case replaced the policy on every apply; the difference is suppressed.
//   - delete_machines_elapsed_timespan had no default, so a cleanup policy that
//     omitted it stored the zero value; it now defaults to one hour, the value
//     Octopus uses for a policy it creates.

func TestAccMachinePolicyAdversarialRefusals(t *testing.T) {
	t.Parallel()
	policy := func(body string) string {
		return "resource \"octopusdeploy_machine_policy\" \"test\" {\n" + body + "\n}"
	}

	longName := strings.Repeat("x", 201)
	longDescription := strings.Repeat("d", 10241)

	for testName, test := range map[string]struct{ config, want string }{
		"reserved name": {
			policy("name = \"all\""),
			`expected name to not be any of`,
		},
		"reserved name in upper case": {
			policy("name = \"ALL\""),
			`expected name to not be any of`,
		},
		"blank name": {
			policy("name = \"   \""),
			`expected "name" to not be an empty string or whitespace`,
		},
		"name too long": {
			policy(fmt.Sprintf("name = %q", longName)),
			`expected length of name to be in the range \(1 - 200\)`,
		},
		"description too long": {
			policy(fmt.Sprintf("name = \"ok\"\n  description = %q", longDescription)),
			`expected length of description to be in the range \(0 - 10240\)`,
		},
		"connect timeout below the minimum": {
			policy("name = \"ok\"\n  connection_connect_timeout = 9999999999"),
			`expected connection_connect_timeout to be in the range`,
		},
		"retry count limit of one": {
			policy("name = \"ok\"\n  connection_retry_count_limit = 1"),
			`expected connection_retry_count_limit to be in the range \(2 - 2147483647\)`,
		},
		"retry count limit above int32": {
			policy("name = \"ok\"\n  connection_retry_count_limit = 2147483648"),
			`expected connection_retry_count_limit to be in the range \(2 - 2147483647\)`,
		},
		"retry sleep interval of zero": {
			policy("name = \"ok\"\n  connection_retry_sleep_interval = 0"),
			`expected connection_retry_sleep_interval to be in the range`,
		},
		"retry time limit above 30 minutes": {
			policy("name = \"ok\"\n  connection_retry_time_limit = 1860000000000"),
			`expected connection_retry_time_limit to be in the range \(10000000000 - 1800000000000\)`,
		},
		"polling timeout below the minimum": {
			policy("name = \"ok\"\n  polling_request_queue_timeout = 5000000000"),
			`expected polling_request_queue_timeout to be in the range`,
		},
		"negative health check interval": {
			policy(`name = "ok"

  machine_health_check_policy {
    health_check_interval = -1
    bash_health_check_policy {}
    powershell_health_check_policy {}
  }`),
			`expected health_check_interval to be at least \(0\)`,
		},
		"empty health check cron timezone": {
			policy(`name = "ok"

  machine_health_check_policy {
    health_check_cron_timezone = ""
    bash_health_check_policy {}
    powershell_health_check_policy {}
  }`),
			`expected "health_check_cron_timezone" to not be an empty string`,
		},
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
}

// A Quantities retention policy in a shape Octopus cannot store is refused while
// planning, instead of failing the create and leaving the resource behind.
func TestAccMachinePolicyQuantitiesRetentionRefusals(t *testing.T) {
	t.Parallel()
	retention := func(body string) string {
		return "resource \"octopusdeploy_machine_policy\" \"test\" {\n  name = \"ok\"\n\n  machine_package_cache_retention_policy {\n" + body + "\n  }\n}"
	}

	for testName, test := range map[string]struct{ config, want string }{
		"missing package unit": {
			retention(`    strategy = "Quantities"
    quantity_of_packages_to_keep = 10
    quantity_of_versions_to_keep = 5
    version_unit = "Items"`),
			`package_unit is required when strategy is Quantities`,
		},
		"missing version unit": {
			retention(`    strategy = "Quantities"
    quantity_of_packages_to_keep = 10
    package_unit = "Items"`),
			`version_unit is required when strategy is Quantities`,
		},
		"zero packages to keep": {
			retention(`    strategy = "Quantities"
    quantity_of_packages_to_keep = 0
    package_unit = "Items"
    quantity_of_versions_to_keep = 5
    version_unit = "Items"`),
			`quantity_of_packages_to_keep must be a positive integer or -1 to keep all packages`,
		},
		"zero versions to keep": {
			retention(`    strategy = "Quantities"
    quantity_of_packages_to_keep = 10
    package_unit = "Items"
    quantity_of_versions_to_keep = 0
    version_unit = "Items"`),
			`quantity_of_versions_to_keep must be a positive integer`,
		},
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
}

// A valid Quantities retention policy applies, stores every value Octopus
// answers back, and converges.
func TestAccMachinePolicyQuantitiesRetentionApplies(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_machine_policy." + localName
	space := NewTestSpace(t)

	config := providerSpaceConfig(space.ID) + fmt.Sprintf(`resource "octopusdeploy_machine_policy" "%[1]s" {
  name     = "%[1]s"
  space_id = "%[2]s"

  machine_package_cache_retention_policy {
    strategy                     = "Quantities"
    quantity_of_packages_to_keep = 10
    package_unit                 = "Items"
    quantity_of_versions_to_keep = 5
    version_unit                 = "Items"
  }
}`, localName, space.ID)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccMachinePolicyCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccMachinePolicyExists(addr),
					testAccMachinePolicyAPI(addr, func(policy *machinepolicies.MachinePolicy) error {
						retention := policy.MachinePackageCacheRetentionPolicy
						if retention == nil {
							return fmt.Errorf("the policy has no package cache retention policy")
						}
						if retention.Strategy != "Quantities" {
							return fmt.Errorf("expected strategy Quantities, got %s", retention.Strategy)
						}
						if retention.QuantityOfPackagesToKeep != 10 || retention.PackageUnit != "Items" {
							return fmt.Errorf("unexpected package retention: %+v", retention)
						}
						if retention.QuantityOfVersionsToKeep != 5 || retention.VersionUnit != "Items" {
							return fmt.Errorf("unexpected version retention: %+v", retention)
						}
						return nil
					}),
				),
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// `description = ""` clears the description Octopus holds. The client library
// omits an empty description and Octopus keeps the stored one when the field is
// absent, so this only converges because the update forces the field onto the
// wire. A padded description is trimmed by Octopus, and the configured spelling
// is kept when only white space differs.
func TestAccMachinePolicyDescriptionConverges(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_machine_policy." + localName
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	space := NewTestSpace(t)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccMachinePolicyCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: providerSpaceConfig(space.ID) + fmt.Sprintf(`resource "octopusdeploy_machine_policy" "%[1]s" {
  name        = "%[1]s"
  description = "%[2]s"
  space_id    = "%[3]s"
}`, localName, description, space.ID),
				Check: testAccMachinePolicyAPI(addr, func(policy *machinepolicies.MachinePolicy) error {
					if policy.Description != description {
						return fmt.Errorf("expected description %q, got %q", description, policy.Description)
					}
					return nil
				}),
			},
			{
				// A padded description is stored trimmed; the state keeps the
				// configured spelling so the plan stays empty.
				Config: providerSpaceConfig(space.ID) + fmt.Sprintf(`resource "octopusdeploy_machine_policy" "%[1]s" {
  name        = "%[1]s"
  description = "  %[2]s  "
  space_id    = "%[3]s"
}`, localName, description, space.ID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "description", "  "+description+"  "),
					testAccMachinePolicyAPI(addr, func(policy *machinepolicies.MachinePolicy) error {
						if policy.Description != description {
							return fmt.Errorf("expected Octopus to store the trimmed description %q, got %q", description, policy.Description)
						}
						return nil
					}),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				Config: providerSpaceConfig(space.ID) + fmt.Sprintf(`resource "octopusdeploy_machine_policy" "%[1]s" {
  name        = "%[1]s"
  description = ""
  space_id    = "%[2]s"
}`, localName, space.ID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "description", ""),
					testAccMachinePolicyAPI(addr, func(policy *machinepolicies.MachinePolicy) error {
						if policy.Description != "" {
							return fmt.Errorf("expected an empty description, got %q", policy.Description)
						}
						return nil
					}),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// Octopus re-spells the cron expression as it stores it, so a configuration
// naming the month and the day of the week in another case, or padding the
// expression, keeps the configured spelling in the state and plans empty.
func TestAccMachinePolicyCronSpellingIsKeptAsConfigured(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_machine_policy." + localName
	space := NewTestSpace(t)

	configuredCron := "0  0 0  1 JAN mon *"
	canonicalCron := "0 0 0 1 Jan Mon *"

	config := providerSpaceConfig(space.ID) + fmt.Sprintf(`resource "octopusdeploy_machine_policy" "%[1]s" {
  name     = "%[1]s"
  space_id = "%[2]s"

  machine_health_check_policy {
    health_check_cron          = "%[3]s"
    health_check_cron_timezone = "UTC"
    bash_health_check_policy {}
    powershell_health_check_policy {}
  }
}`, localName, space.ID, configuredCron)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccMachinePolicyCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccMachinePolicyExists(addr),
					// The state keeps the configured spelling …
					resource.TestCheckTypeSetElemNestedAttrs(addr, "machine_health_check_policy.*", map[string]string{
						"health_check_cron": configuredCron,
					}),
					// … while Octopus holds its own canonical form.
					testAccMachinePolicyAPI(addr, func(policy *machinepolicies.MachinePolicy) error {
						if policy.MachineHealthCheckPolicy == nil {
							return fmt.Errorf("the policy has no health check policy")
						}
						if got := policy.MachineHealthCheckPolicy.HealthCheckCron; got != canonicalCron {
							return fmt.Errorf("expected Octopus to store %q, got %q", canonicalCron, got)
						}
						return nil
					}),
				),
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// The cron expression and the interval are stored independently and the cron
// expression decides the schedule, so both are sent as configured: an explicit
// interval survives an apply that also names a cron expression, and dropping
// the interval back to its 24 hour default converges instead of planning a
// change forever.
func TestAccMachinePolicyCronAndIntervalBothStored(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_machine_policy." + localName
	space := NewTestSpace(t)

	cron := "0 0 0 * * *"

	withInterval := providerSpaceConfig(space.ID) + fmt.Sprintf(`resource "octopusdeploy_machine_policy" "%[1]s" {
  name     = "%[1]s"
  space_id = "%[2]s"

  machine_health_check_policy {
    health_check_cron     = "%[3]s"
    health_check_interval = 21600000000000
    bash_health_check_policy {}
    powershell_health_check_policy {}
  }
}`, localName, space.ID, cron)

	defaultInterval := providerSpaceConfig(space.ID) + fmt.Sprintf(`resource "octopusdeploy_machine_policy" "%[1]s" {
  name     = "%[1]s"
  space_id = "%[2]s"

  machine_health_check_policy {
    health_check_cron = "%[3]s"
    bash_health_check_policy {}
    powershell_health_check_policy {}
  }
}`, localName, space.ID, cron)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccMachinePolicyCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: withInterval,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(addr, "machine_health_check_policy.*", map[string]string{
						"health_check_interval": "21600000000000",
					}),
					testAccMachinePolicyAPI(addr, func(policy *machinepolicies.MachinePolicy) error {
						healthCheck := policy.MachineHealthCheckPolicy
						if healthCheck == nil {
							return fmt.Errorf("the policy has no health check policy")
						}
						if healthCheck.HealthCheckCron != cron {
							return fmt.Errorf("expected cron %q, got %q", cron, healthCheck.HealthCheckCron)
						}
						if healthCheck.HealthCheckInterval != 6*time.Hour {
							return fmt.Errorf("expected a 6 hour interval, got %s", healthCheck.HealthCheckInterval)
						}
						return nil
					}),
				),
			},
			{
				Config: withInterval,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				Config: defaultInterval,
				Check: testAccMachinePolicyAPI(addr, func(policy *machinepolicies.MachinePolicy) error {
					healthCheck := policy.MachineHealthCheckPolicy
					if healthCheck == nil {
						return fmt.Errorf("the policy has no health check policy")
					}
					if healthCheck.HealthCheckInterval != 24*time.Hour {
						return fmt.Errorf("expected the 24 hour default interval, got %s", healthCheck.HealthCheckInterval)
					}
					return nil
				}),
			},
			{
				Config: defaultInterval,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// A policy deleted out of band between the plan and the apply must not block
// `terraform destroy` with a 404.
func TestAccMachinePolicyDeletedBeforeTheDestroy(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_machine_policy." + localName
	space := NewTestSpace(t)

	withPolicy := providerSpaceConfig(space.ID) + fmt.Sprintf(`resource "octopusdeploy_machine_policy" "%[1]s" {
  name     = "%[1]s"
  space_id = "%[2]s"
}`, localName, space.ID)

	withoutPolicy := providerSpaceConfig(space.ID)

	id := ""
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccMachinePolicyCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: withPolicy,
				Check: resource.TestCheckResourceAttrWith(addr, "id", func(value string) error {
					id = value
					return nil
				}),
			},
			{
				Config: withoutPolicy,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionDestroy),
						betweenPlanAndApply(func() error {
							return machinepolicies.DeleteByID(octoClient, space.ID, id)
						}),
					},
				},
			},
		},
	})
}

// Octopus answers space IDs in its own spelling and looks them up
// case-insensitively, so naming the same space in another case must not replace
// the policy.
func TestAccMachinePolicySpaceIDCaseIsNotSignificant(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_machine_policy." + localName
	space := NewTestSpace(t)

	config := func(spaceID string) string {
		return providerSpaceConfig(space.ID) + fmt.Sprintf(`resource "octopusdeploy_machine_policy" "%[1]s" {
  name     = "%[1]s"
  space_id = "%[2]s"
}`, localName, spaceID)
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccMachinePolicyCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config(space.ID),
				Check: resource.ComposeTestCheckFunc(
					testAccMachinePolicyExists(addr),
					resource.TestCheckResourceAttr(addr, "space_id", space.ID),
				),
			},
			{
				Config: config(strings.ToUpper(space.ID)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: testAccMachinePolicyExists(addr),
			},
		},
	})
}

// A cleanup policy that omits delete_machines_elapsed_timespan stores one hour,
// the value Octopus uses for a policy it creates, instead of the zero value the
// attribute planned before it had a default.
func TestAccMachinePolicyCleanupPolicyIntervalDefaults(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_machine_policy." + localName
	space := NewTestSpace(t)

	config := providerSpaceConfig(space.ID) + fmt.Sprintf(`resource "octopusdeploy_machine_policy" "%[1]s" {
  name     = "%[1]s"
  space_id = "%[2]s"

  machine_cleanup_policy {
    delete_machines_behavior = "DeleteUnavailableMachines"
  }
}`, localName, space.ID)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccMachinePolicyCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(addr, "machine_cleanup_policy.*", map[string]string{
						"delete_machines_elapsed_timespan": "3600000000000",
					}),
					testAccMachinePolicyAPI(addr, func(policy *machinepolicies.MachinePolicy) error {
						cleanup := policy.MachineCleanupPolicy
						if cleanup == nil {
							return fmt.Errorf("the policy has no cleanup policy")
						}
						if cleanup.DeleteMachinesElapsedTimeSpan != time.Hour {
							return fmt.Errorf("expected a one hour elapsed timespan, got %s", cleanup.DeleteMachinesElapsedTimeSpan)
						}
						return nil
					}),
				),
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// testAccMachinePolicyAPI runs a check against the policy Octopus holds.
func testAccMachinePolicyAPI(prefix string, check func(*machinepolicies.MachinePolicy) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources[prefix]
		if rs == nil {
			return fmt.Errorf("resource %s not found in the state", prefix)
		}

		policy, err := machinepolicies.GetByID(octoClient, rs.Primary.Attributes["space_id"], rs.Primary.ID)
		if err != nil {
			return err
		}

		return check(policy)
	}
}
