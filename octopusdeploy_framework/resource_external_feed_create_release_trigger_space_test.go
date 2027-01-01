package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	feedTriggerResourceName   = "octopusdeploy_external_feed_create_release_trigger.test"
	feedTriggerPrimaryPackage = `
  primary_package {
    deployment_action_slug = "run"
  }`
)

func feedTriggerPackage(reference string) string {
	return fmt.Sprintf(`
  package {
    deployment_action_slug = "run"
    package_reference      = %q
  }`, reference)
}

// The provider stays on the default space while the trigger names another one.
func TestAccExternalFeedCreateReleaseTriggerInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	created := feedTriggerSpaceTest{project: "first", packages: feedTriggerPrimaryPackage + feedTriggerPackage("console.two")}
	updated := feedTriggerSpaceTest{project: "first", name: "renamed", disabled: true, packages: feedTriggerPackage("console.three")}
	moved := feedTriggerSpaceTest{project: "second", packages: feedTriggerPrimaryPackage}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoTriggersLeft(space),
		Steps: []resource.TestStep{
			// The test framework refreshes and plans after every step, which is
			// where a read in the wrong space fails.
			{
				Config: created.config(space),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(feedTriggerResourceName, "space_id", space.ID),
					testAccCheckFeedTrigger(space, "trigger", false, ":run", "console.two:run"),
				),
			},
			{
				Config: updated.config(space),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(feedTriggerResourceName, plancheck.ResourceActionUpdate),
				}},
				Check: testAccCheckFeedTrigger(space, "renamed", true, "console.three:run"),
			},
			{
				ResourceName:      feedTriggerResourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return space.ID + ":" + s.RootModule().Resources[feedTriggerResourceName].Primary.ID, nil
				},
			},
			{
				ResourceName:  feedTriggerResourceName,
				ImportState:   true,
				ImportStateId: space.ID + ":",
				ExpectError:   regexp.MustCompile("incorrect import identifier"),
			},
			// Octopus refuses to move a trigger to another project.
			{
				Config: moved.config(space),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(feedTriggerResourceName, plancheck.ResourceActionReplace),
				}},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(feedTriggerResourceName, "project_id", "octopusdeploy_project.second", "id"),
					testAccCheckFeedTrigger(space, "trigger", false, ":run"),
				),
			},
			// Deleted behind Terraform's back: plan a new one instead of failing.
			{
				PreConfig: func() {
					remaining, err := triggers.GetAll(space.Client, space.ID)
					if err != nil || len(remaining) != 1 {
						t.Fatalf("expected one trigger, got %d: %v", len(remaining), err)
					}
					if err := triggers.DeleteById(space.Client, space.ID, remaining[0].GetID()); err != nil {
						t.Fatal(err)
					}
				},
				Config: moved.config(space),
				Check:  testAccCheckFeedTrigger(space, "trigger", false, ":run"),
			},
		},
	})
}

// Leaving space_id out uses the space of the provider, and must reach an empty plan.
func TestAccExternalFeedCreateReleaseTriggerWithoutSpaceID(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	omitted := feedTriggerSpaceTest{project: "first", omitSpace: true, packages: feedTriggerPrimaryPackage}
	named := feedTriggerSpaceTest{project: "first", packages: feedTriggerPrimaryPackage}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoTriggersLeft(space),
		Steps: []resource.TestStep{
			{
				Config: providerSpaceConfig(space.ID) + omitted.config(space),
				Check:  resource.TestCheckResourceAttr(feedTriggerResourceName, "space_id", space.ID),
			},
			{
				Config: providerSpaceConfig(space.ID) + named.config(space),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(feedTriggerResourceName, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}

func TestAccExternalFeedCreateReleaseTriggerRefusesUnusableValues(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	padded := feedTriggerSpaceTest{project: "first", name: "  padded  ", packages: feedTriggerPrimaryPackage}
	refused := func(name, packages, message string) resource.TestStep {
		return resource.TestStep{
			Config:      feedTriggerSpaceTest{project: "first", name: name, packages: packages}.config(space),
			ExpectError: regexp.MustCompile(message),
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoTriggersLeft(space),
		Steps: []resource.TestStep{
			// Octopus trims the name.
			{Config: padded.config(space), Check: testAccCheckFeedTrigger(space, "padded", false, ":run")},
			refused(" ", feedTriggerPrimaryPackage, `expected "name" to not be an empty string`),
			refused("trigger", feedTriggerPackage(""), `expected "package_reference" to not be an empty`),
			refused("trigger", "\n  primary_package {\n    deployment_action_slug = \"\"\n  }", `expected\s+"deployment_action_slug"\s+to\s+not\s+be\s+an\s+empty`),
			// Octopus keeps one of two equal packages.
			refused("trigger", feedTriggerPrimaryPackage+feedTriggerPrimaryPackage, `primary_package lists the step "run" more than once`),
			refused("trigger", feedTriggerPackage("console.two")+feedTriggerPackage("Console.Two"), `more\s+than\s+once`),
			// A refused update must not reach the state.
			refused("trigger", feedTriggerPackage("nope"), `(?s)package\s+reference\s+'nope'`),
			{
				Config: padded.config(space),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(feedTriggerResourceName, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}

func TestAccExternalFeedCreateReleaseTriggerImportRefusesAnotherKindOfTrigger(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := providerSpaceConfig(space.ID) + feedTriggerSpaceTest{project: "first", packages: feedTriggerPrimaryPackage}.config(space) + `
resource "octopusdeploy_project_deployment_target_trigger" "other" {
  name             = "deployment target"
  project_id       = octopusdeploy_project.first.id
  event_categories = ["MachineUnhealthy"]
  roles            = ["web"]
}
`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoTriggersLeft(space),
		Steps: []resource.TestStep{
			{Config: config},
			{
				ResourceName: feedTriggerResourceName,
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return space.ID + ":" + s.RootModule().Resources["octopusdeploy_project_deployment_target_trigger.other"].Primary.ID, nil
				},
				ExpectError: regexp.MustCompile("is not an external feed trigger"),
			},
		},
	})
}

func testAccCheckNoTriggersLeft(space *TestSpace) resource.TestCheckFunc {
	return func(*terraform.State) error {
		remaining, err := triggers.GetAll(space.Client, space.ID)
		if err == nil && len(remaining) > 0 {
			return fmt.Errorf("%d triggers are left in space %s", len(remaining), space.ID)
		}
		return err
	}
}

// testAccCheckFeedTrigger compares the trigger Octopus holds. Each package is
// written as "<package reference>:<step slug>".
func testAccCheckFeedTrigger(space *TestSpace, name string, disabled bool, packages ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		trigger, err := triggers.GetById(space.Client, space.ID, s.RootModule().Resources[feedTriggerResourceName].Primary.ID)
		if err != nil {
			return err
		}
		if trigger.Name != name || trigger.IsDisabled != disabled {
			return fmt.Errorf("unexpected name %q or disabled %t", trigger.Name, trigger.IsDisabled)
		}

		held := map[string]bool{}
		for _, item := range trigger.Filter.(*filters.FeedTriggerFilter).Packages {
			held[item.PackageReference+":"+item.DeploymentActionSlug] = true
		}
		if len(held) != len(packages) {
			return fmt.Errorf("expected the packages %v, got %v", packages, held)
		}
		for _, item := range packages {
			if !held[item] {
				return fmt.Errorf("expected the packages %v, got %v", packages, held)
			}
		}
		return nil
	}
}

type feedTriggerSpaceTest struct {
	project   string
	name      string
	disabled  bool
	omitSpace bool
	packages  string
}

// config names the space on every resource and leaves the provider on its own.
func (c feedTriggerSpaceTest) config(space *TestSpace) string {
	if c.name == "" {
		c.name = "trigger"
	}
	spaceID := fmt.Sprintf("space_id    = %q", space.ID)
	if c.omitSpace {
		spaceID = ""
	}

	config := fmt.Sprintf(`
data "octopusdeploy_feeds" "built_in" {
  space_id     = %q
  feed_type    = "BuiltIn"
  partial_name = ""
  skip         = 0
  take         = 1
}
`, space.ID)
	for _, project := range []string{"first", "second"} {
		config += fmt.Sprintf(`
resource "octopusdeploy_project" "%[1]s" {
  space_id         = "%[2]s"
  name             = "%[1]s"
  lifecycle_id     = "%[3]s"
  project_group_id = "%[4]s"
}

resource "octopusdeploy_channel" "%[1]s" {
  space_id   = "%[2]s"
  name       = "Feed trigger"
  project_id = octopusdeploy_project.%[1]s.id
}

resource "octopusdeploy_process" "%[1]s" {
  space_id   = "%[2]s"
  project_id = octopusdeploy_project.%[1]s.id
}

resource "octopusdeploy_process_step" "%[1]s" {
  space_id   = "%[2]s"
  process_id = octopusdeploy_process.%[1]s.id
  name       = "Run"
  slug       = "run"
  type       = "Octopus.Script"

  execution_properties = {
    "Octopus.Action.Script.ScriptSource"   = "Package"
    "Octopus.Action.Script.ScriptFileName" = "entry.ps1"
  }

  properties = {
    "Octopus.Action.TargetRoles" = "web"
  }

  primary_package = {
    package_id           = "console.one"
    feed_id              = data.octopusdeploy_feeds.built_in.feeds[0].id
    acquisition_location = "Server"
  }

  packages = {
    for name in ["console.two", "console.three"] : name => {
      package_id           = name
      feed_id              = data.octopusdeploy_feeds.built_in.feeds[0].id
      acquisition_location = "Server"
      properties           = { "Extract" = "True" }
    }
  }
}
`, project, space.ID, space.LifecycleID, space.ProjectGroupID)
	}

	return config + fmt.Sprintf(`
resource "octopusdeploy_external_feed_create_release_trigger" "test" {
  %[1]s
  name        = %[2]q
  project_id  = octopusdeploy_project.%[3]s.id
  channel_id  = octopusdeploy_channel.%[3]s.id
  is_disabled = %[4]t
%[5]s

  depends_on = [octopusdeploy_process_step.first, octopusdeploy_process_step.second]
}
`, spaceID, c.name, c.project, c.disabled, c.packages)
}
