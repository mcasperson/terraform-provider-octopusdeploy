package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/environments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/environments/v2/parentenvironments"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const parentEnvironmentAddress = "octopusdeploy_parent_environment.test"

func parentEnvironmentTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// parentEnvironmentConfig builds a resource block for the test space. The space id is always named
// because the attribute is required.
func parentEnvironmentConfig(spaceID, name string, attributes ...string) string {
	all := append([]string{
		fmt.Sprintf("space_id = %q", spaceID),
		fmt.Sprintf("name = %q", name),
	}, attributes...)
	return fmt.Sprintf("resource \"octopusdeploy_parent_environment\" \"test\" {\n  %s\n}", strings.Join(all, "\n  "))
}

func saveParentEnvironmentID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(parentEnvironmentAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

// Octopus trims the name, description and slug as it stores it and answers the trimmed value, refuses
// a name of more than 50 characters, validates the name as a path segment, refuses a slug that holds
// anything but lower-case letters, numbers and dashes, stores a slug of more than 210 characters with a
// database truncation error, and refuses a deprovisioning rule outside its bounds or a negative sort
// order. None of those configurations could ever reach an empty plan, and a slug over the column width
// fails with a database 500 rather than a refusal, so the provider refuses them while planning.
func TestAccParentEnvironmentRefusesValuesWhilePlanning(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	// space_id is required; the value is irrelevant to plan-time validation, and these steps never
	// apply, so the default space stands in.
	refused := func(expected, config string) resource.TestStep {
		return resource.TestStep{
			Config:      config,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile("(?s)" + expected),
		}
	}
	withSpace := func(attributes ...string) string {
		return parentEnvironmentConfig("Spaces-1", name, attributes...)
	}

	parentEnvironmentTest(t,
		// name
		refused(`Invalid\s+Parent\s+Environment\s+Name.*starts\s+or\s+ends\s+with\s+white\s+space`, parentEnvironmentConfig("Spaces-1", " padded ")),
		refused(`Invalid\s+Parent\s+Environment\s+Name`, parentEnvironmentConfig("Spaces-1", "   ")),
		refused(`more\s+than\s+50`, parentEnvironmentConfig("Spaces-1", strings.Repeat("a", 51))),
		refused(`more\s+than\s+50`, parentEnvironmentConfig("Spaces-1", strings.Repeat("🌏", 26))),
		refused(`Invalid\s+Parent\s+Environment\s+Name`, parentEnvironmentConfig("Spaces-1", "prod/env")),
		refused(`Invalid\s+Parent\s+Environment\s+Name`, parentEnvironmentConfig("Spaces-1", "prod{env}")),
		refused(`Invalid\s+Parent\s+Environment\s+Name`, parentEnvironmentConfig("Spaces-1", `prod\env`)),
		refused(`Invalid\s+Parent\s+Environment\s+Name`, parentEnvironmentConfig("Spaces-1", "..")),
		// description
		refused(`Invalid\s+Parent\s+Environment\s+Description.*starts\s+or\s+ends\s+with\s+white\s+space`, withSpace(`description = " text "`)),
		refused(`more\s+than\s+10240`, withSpace(fmt.Sprintf("description = %q", strings.Repeat("a", 10241)))),
		// slug
		refused(`Invalid\s+Parent\s+Environment\s+Slug`, withSpace(`slug = "Prod"`)),
		refused(`Invalid\s+Parent\s+Environment\s+Slug`, withSpace(`slug = "prod_env"`)),
		refused(`Invalid\s+Parent\s+Environment\s+Slug`, withSpace(`slug = "-prod"`)),
		refused(`Invalid\s+Parent\s+Environment\s+Slug`, withSpace(`slug = "prod--env"`)),
		refused(`Invalid\s+Parent\s+Environment\s+Slug`, withSpace(fmt.Sprintf("slug = %q", strings.Repeat("a", 211)))),
		// automatic deprovisioning rule bounds
		refused(`days\s+value\s+must\s+be\s+at\s+least\s+0`, withSpace("automatic_deprovisioning_rule = { days = -1, hours = 0 }")),
		refused(`hours\s+value\s+must\s+be\s+between\s+0\s+and\s+23`, withSpace("automatic_deprovisioning_rule = { days = 1, hours = 24 }")),
		refused(`hours\s+value\s+must\s+be\s+between\s+0\s+and\s+23`, withSpace("automatic_deprovisioning_rule = { days = 1, hours = -1 }")),
		// sort order
		refused(`sort_order\s+value\s+must\s+be\s+at\s+least\s+0`, withSpace(`sort_order = -1`)),
	)
}

// A configured sort order never reaches the created entity: Octopus ignores the value sent on create
// and assigns a new parent environment the highest number across parent and static environments, so the
// apply ended with "Provider produced inconsistent result after apply". The provider now writes the
// configured value with a follow-up update, and the resource converges.
func TestAccParentEnvironmentSortOrderOnCreateIsWritten(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	// 100 is far above the number of parent and static environments a fresh space holds, so the
	// configured value is guaranteed to differ from the one Octopus assigns and the follow-up write
	// is exercised.
	config := space.ProviderConfig() + parentEnvironmentConfig(space.ID, name, `sort_order = 100`)

	parentEnvironmentTest(t,
		resource.TestStep{
			Config: config,
			Check: resource.ComposeTestCheckFunc(
				saveParentEnvironmentID(&id),
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "sort_order", "100"),
				func(*terraform.State) error {
					created, err := parentenvironments.GetByID(space.Client, space.ID, id)
					if err != nil {
						return err
					}
					if created.SortOrder != 100 {
						return fmt.Errorf("Octopus holds sort order %d, want 100", created.SortOrder)
					}
					return nil
				},
			),
		},
		// Converged: the configured sort order is what the next plan holds.
		resource.TestStep{
			Config:           config,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		},
	)
}

// A parent environment created with every attribute converges, and an in-place description change
// converges too.
func TestAccParentEnvironmentConverges(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	full := space.ProviderConfig() + parentEnvironmentConfig(space.ID, name,
		`description = "a parent environment"`,
		`slug = "parent-env-slug"`,
		`use_guided_failure = true`,
		"automatic_deprovisioning_rule = { days = 3, hours = 6 }",
		`sort_order = 42`,
	)
	updated := space.ProviderConfig() + parentEnvironmentConfig(space.ID, name,
		`description = "changed"`,
		`slug = "parent-env-slug"`,
		`use_guided_failure = true`,
		"automatic_deprovisioning_rule = { days = 3, hours = 6 }",
		`sort_order = 42`,
	)

	parentEnvironmentTest(t,
		resource.TestStep{
			Config: full,
			Check: resource.ComposeTestCheckFunc(
				saveParentEnvironmentID(&id),
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "name", name),
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "description", "a parent environment"),
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "slug", "parent-env-slug"),
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "use_guided_failure", "true"),
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "automatic_deprovisioning_rule.days", "3"),
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "automatic_deprovisioning_rule.hours", "6"),
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "sort_order", "42"),
			),
		},
		resource.TestStep{
			Config:           full,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		},
		resource.TestStep{
			Config:           updated,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(parentEnvironmentAddress, plancheck.ResourceActionUpdate)}},
			Check: resource.ComposeTestCheckFunc(
				saveParentEnvironmentID(&id),
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "description", "changed"),
			),
		},
		resource.TestStep{
			Config:           updated,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		},
	)
}

// Octopus cannot move a parent environment to another space: an update that named a new one read the
// parent environment from the new space and failed with a 404, so every apply failed. space_id now
// replaces the parent environment when the space changes beyond its case, and a space ID that differs
// only in case is kept as written.
func TestAccParentEnvironmentSpaceIDCaseIsKeptAndSpaceChangeReplaces(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	second := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	lowerSpace := strings.ToLower(space.ID)
	require.NotEqual(t, space.ID, lowerSpace, "the space ID has upper-case letters to keep")
	id := ""

	config := func(spaceID string) string {
		return space.ProviderConfig() + parentEnvironmentConfig(spaceID, name)
	}

	parentEnvironmentTest(t,
		resource.TestStep{
			Config: config(space.ID),
			Check: resource.ComposeTestCheckFunc(
				saveParentEnvironmentID(&id),
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "space_id", space.ID),
			),
		},
		// A space ID that differs only in case is kept as written and updates in place rather than
		// replacing, because Octopus space IDs are case-insensitive.
		resource.TestStep{
			Config:           config(lowerSpace),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(parentEnvironmentAddress, plancheck.ResourceActionUpdate)}},
			Check: resource.ComposeTestCheckFunc(
				saveParentEnvironmentID(&id),
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "space_id", lowerSpace),
			),
		},
		// The configured spelling converged: a further plan is empty.
		resource.TestStep{
			Config:           config(lowerSpace),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		},
		// A space beyond the case replaces the parent environment rather than failing with a 404.
		// The replacement is created in the new space under a new ID, and the original is deleted
		// from the space it was in.
		resource.TestStep{
			Config:           second.ProviderConfig() + parentEnvironmentConfig(second.ID, name),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(parentEnvironmentAddress, plancheck.ResourceActionReplace)}},
			Check: func(state *terraform.State) error {
				rs, ok := state.RootModule().Resources[parentEnvironmentAddress]
				if !ok {
					return fmt.Errorf("resource %s is not in the state after the replace", parentEnvironmentAddress)
				}
				newID := rs.Primary.ID
				moved, err := parentenvironments.GetByID(second.Client, second.ID, newID)
				if err != nil {
					return fmt.Errorf("parent environment was not recreated in %s: %w", second.ID, err)
				}
				if moved.SpaceID != second.ID {
					return fmt.Errorf("parent environment lives in %s, want %s", moved.SpaceID, second.ID)
				}
				// The replace deleted the original from the first space instead of leaving it behind.
				if _, err := parentenvironments.GetByID(space.Client, space.ID, id); !errors.IsNotFound(err) {
					return fmt.Errorf("expected the original parent environment to be gone from %s, got %v", space.ID, err)
				}
				return nil
			},
		},
	)
}

// Octopus answers a 404 for a parent environment that is already gone; the delete now treats a missing
// parent environment as deleted so an out-of-band deletion does not block `terraform destroy`.
func TestAccParentEnvironmentDeletedBeforeTheDestroy(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	withParentEnvironment := space.ProviderConfig() + parentEnvironmentConfig(space.ID, name)
	withoutParentEnvironment := space.ProviderConfig()

	parentEnvironmentTest(t,
		resource.TestStep{
			Config: withParentEnvironment,
			Check:  saveParentEnvironmentID(&id),
		},
		resource.TestStep{
			Config: withoutParentEnvironment,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(parentEnvironmentAddress, plancheck.ResourceActionDestroy),
				betweenPlanAndApply(func() error {
					return parentenvironments.DeleteByID(space.Client, space.ID, id)
				}),
			}},
			Check: func(*terraform.State) error {
				if _, err := parentenvironments.GetByID(space.Client, space.ID, id); !errors.IsNotFound(err) {
					return fmt.Errorf("expected the parent environment to be gone, got %v", err)
				}
				return nil
			},
		},
	)
}

// Import reads every attribute. Both the plain ID (imported into the space the provider is configured
// with) and the `<space-id>:<id>` pair are accepted.
func TestAccParentEnvironmentImport(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := ""

	config := space.ProviderConfig() + parentEnvironmentConfig(space.ID, name,
		`description = "an imported parent environment"`,
		`slug = "import-slug"`,
		"automatic_deprovisioning_rule = { days = 2, hours = 0 }",
	)

	parentEnvironmentTest(t,
		resource.TestStep{
			Config: config,
			Check:  saveParentEnvironmentID(&id),
		},
		resource.TestStep{
			// A plain ID imports into the space the provider is configured with.
			ResourceName:      parentEnvironmentAddress,
			ImportState:       true,
			ImportStateVerify: true,
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				return s.RootModule().Resources[parentEnvironmentAddress].Primary.ID, nil
			},
		},
		resource.TestStep{
			// A `<space-id>:<id>` pair imports a parent environment from any space.
			ResourceName:      parentEnvironmentAddress,
			ImportState:       true,
			ImportStateVerify: true,
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				return space.ID + ":" + s.RootModule().Resources[parentEnvironmentAddress].Primary.ID, nil
			},
		},
	)
}

// Octopus resets the automatic deprovisioning rule to its default of 7 days and 0 hours when an update
// leaves it out. The provider plans the removal as unknown, accepts the default the API answers, and
// converges.
func TestAccParentEnvironmentRuleRemovedResetsToDefault(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	withRule := space.ProviderConfig() + parentEnvironmentConfig(space.ID, name, "automatic_deprovisioning_rule = { days = 3, hours = 6 }")
	withoutRule := space.ProviderConfig() + parentEnvironmentConfig(space.ID, name)

	parentEnvironmentTest(t,
		resource.TestStep{
			Config: withRule,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "automatic_deprovisioning_rule.days", "3"),
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "automatic_deprovisioning_rule.hours", "6"),
			),
		},
		resource.TestStep{
			Config: withoutRule,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "automatic_deprovisioning_rule.days", "7"),
				resource.TestCheckResourceAttr(parentEnvironmentAddress, "automatic_deprovisioning_rule.hours", "0"),
			),
		},
	)
}

// Environment names are unique within a space across every kind of environment, ignoring case, so a
// parent environment whose name a static environment already holds is refused. The provider surfaces the
// refusal and leaves nothing half-created.
func TestAccParentEnvironmentNameCollidesWithAStaticEnvironment(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	// A static environment with the same name, created out of band.
	static := environments.NewEnvironment(name)
	static.SpaceID = space.ID
	_, err := environments.Add(space.Client, static)
	require.NoError(t, err)

	config := space.ProviderConfig() + parentEnvironmentConfig(space.ID, name)

	parentEnvironmentTest(t,
		resource.TestStep{
			Config:      config,
			ExpectError: regexp.MustCompile(`(?s)already exists in this space`),
		},
	)
}
