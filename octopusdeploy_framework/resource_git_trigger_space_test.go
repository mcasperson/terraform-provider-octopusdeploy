package octopusdeploy_framework

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/constants"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// Every kind of trigger is read from one route, and only a 404 means that the
// trigger is gone. Any other failure must be reported and leave the state alone.
func TestGitTriggerReadAddressesItsOwnSpaceAndReportsFailures(t *testing.T) {
	for _, test := range []struct {
		name      string
		status    int
		wantError bool
		wantState bool
	}{
		{"missing trigger", http.StatusNotFound, false, false},
		{"server failure", http.StatusInternalServerError, true, true},
		{"bad request", http.StatusBadRequest, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var requests []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if strings.Contains(r.URL.Path, "projecttriggers") {
					requests = append(requests, r.URL.Path)
					w.WriteHeader(test.status)
					_, _ = io.WriteString(w, `{"ErrorMessage":"the read failed"}`)
					return
				}
				_, _ = io.WriteString(w, constants.ApiReplyRoot)
			}))
			defer server.Close()

			apiURL, err := url.Parse(server.URL)
			require.NoError(t, err)
			octopusClient, err := client.NewClientForTool(server.Client(), apiURL, "API-TESTTESTTESTTEST0", "Spaces-1", "test")
			require.NoError(t, err)

			ctx := context.Background()
			schema := schemas.GitTriggerSchema{}.GetResourceSchema()
			state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
			require.False(t, state.Set(ctx, &schemas.GitTriggerResourceModel{
				Name:          types.StringValue("trigger"),
				SpaceId:       types.StringValue("Spaces-2"),
				Sources:       types.ListValueMust(types.ObjectType{AttrTypes: sourcesObjectType()}, []attr.Value{}),
				ResourceModel: schemas.ResourceModel{ID: types.StringValue("ProjectTriggers-1")},
			}).HasError())

			resp := &fwresource.ReadResponse{State: state}
			(&gitTriggerResource{Config: &Config{Client: octopusClient}}).Read(ctx, fwresource.ReadRequest{State: state}, resp)

			require.Equal(t, []string{"/api/Spaces-2/projecttriggers/ProjectTriggers-1"}, requests)
			require.Equal(t, test.wantError, resp.Diagnostics.HasError())
			require.Equal(t, test.wantState, !resp.State.Raw.IsNull())
		})
	}
}

// The provider stays on the default space while the trigger names another one.
func TestAccGitTriggerInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	resourceName := "octopusdeploy_git_trigger.test"
	first := gitTriggerSpaceTest{project: "first", description: `description = "the first description"`, slug: "run"}
	cleared := gitTriggerSpaceTest{project: "first", disabled: true, slug: "run"}
	moved := gitTriggerSpaceTest{project: "second", slug: "run"}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy: func(*terraform.State) error {
			remaining, err := triggers.GetAll(space.Client, space.ID)
			if err == nil && len(remaining) > 0 {
				return fmt.Errorf("%d triggers are left in space %s", len(remaining), space.ID)
			}
			return err
		},
		Steps: []resource.TestStep{
			// The test framework refreshes and plans after every step, which is
			// where a read in the wrong space loses the trigger.
			{
				Config: first.config(space),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "space_id", space.ID),
					testAccCheckGitTriggerInSpace(resourceName, space, func(trigger *triggers.ProjectTrigger) error {
						if trigger.Description != "the first description" {
							return fmt.Errorf("unexpected description %q", trigger.Description)
						}
						return nil
					}),
				),
			},
			{
				Config: cleared.config(space),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
				}},
				Check: testAccCheckGitTriggerInSpace(resourceName, space, func(trigger *triggers.ProjectTrigger) error {
					if trigger.Description != "" || !trigger.IsDisabled {
						return fmt.Errorf("the update did not reach Octopus: %q, disabled %t", trigger.Description, trigger.IsDisabled)
					}
					return nil
				}),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return space.ID + ":" + s.RootModule().Resources[resourceName].Primary.ID, nil
				},
			},
			{
				ResourceName:  resourceName,
				ImportState:   true,
				ImportStateId: space.ID + ":",
				ExpectError:   regexp.MustCompile("Incorrect Import Identifier"),
			},
			// Octopus refuses to move a trigger to another project.
			{
				Config: moved.config(space),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionReplace),
				}},
				Check: resource.TestCheckResourceAttrPair(resourceName, "project_id", "octopusdeploy_project.second", "id"),
			},
		},
	})
}

func TestAccGitTriggerReportsARefusedUpdate(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	resourceName := "octopusdeploy_git_trigger.test"
	valid := gitTriggerSpaceTest{project: "first", slug: "run"}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: valid.config(space)},
			{
				Config:      gitTriggerSpaceTest{project: "first", slug: "not-a-step"}.config(space),
				ExpectError: regexp.MustCompile(`(?s)unable to update Git Trigger.*not-a-step`),
			},
			// The refused value must not have reached the state.
			{
				Config: valid.config(space),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionNoop),
				}},
			},
		},
	})
}

// Octopus trims the name and the description, and a heredoc always ends in a
// line break.
func TestAccGitTriggerKeepsSurroundingWhiteSpaceAndRefusesUnusableValues(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	padded := gitTriggerSpaceTest{project: "first", slug: "run", name: "  padded  ", description: "description = <<-EOT\n    one\n    two\n  EOT"}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      gitTriggerSpaceTest{project: "first", slug: "run", includePaths: "[null]"}.config(space),
				ExpectError: regexp.MustCompile("Null List Element"),
			},
			{
				Config:      strings.Replace(padded.config(space), fmt.Sprintf("space_id = %q # trigger", space.ID), `space_id = ""`, 1),
				ExpectError: regexp.MustCompile("(?s)space_id.*string length must be at least 1"),
			},
			{
				Config: padded.config(space),
				Check: testAccCheckGitTriggerInSpace("octopusdeploy_git_trigger.test", space, func(trigger *triggers.ProjectTrigger) error {
					if trigger.Name != "padded" || trigger.Description != "one\ntwo" {
						return fmt.Errorf("unexpected name %q or description %q", trigger.Name, trigger.Description)
					}
					return nil
				}),
			},
		},
	})
}

func TestAccGitTriggerImportRefusesAnotherKindOfTrigger(t *testing.T) {
	t.Parallel()
	resourceID := testAccTriggerResourceID()
	config := testAccGitTriggerFixtures(resourceID) + testAccOtherTriggerKindsConfig(resourceID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config},
			{
				ResourceName: "octopusdeploy_git_trigger." + resourceID + "_first",
				ImportState:  true,
				ImportStateIdFunc: testAccGitTriggerImportStateIdFunc(
					"octopusdeploy_project_deployment_target_trigger." + resourceID + "_other_kind"),
				ExpectError: regexp.MustCompile("is not a Git trigger"),
			},
		},
	})
}

func testAccCheckGitTriggerInSpace(resourceName string, space *TestSpace, check func(*triggers.ProjectTrigger) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		trigger, err := triggers.GetById(space.Client, space.ID, s.RootModule().Resources[resourceName].Primary.ID)
		if err != nil {
			return err
		}
		return check(trigger)
	}
}

type gitTriggerSpaceTest struct {
	project      string
	name         string
	description  string
	disabled     bool
	slug         string
	includePaths string
	// stepDisabled and stepChannels shape the process step into something a
	// Git trigger stores but never fires on: Octopus checks a source only for
	// the existence of its step and git dependency when the trigger is written.
	stepDisabled bool
	stepChannels string
}

// config names the space on every resource and leaves the provider on its own.
func (c gitTriggerSpaceTest) config(space *TestSpace) string {
	if c.name == "" {
		c.name = "trigger"
	}
	if c.includePaths == "" {
		c.includePaths = "[]"
	}

	config := ""
	for _, project := range []string{"first", "second"} {
		otherChannel := ""
		if c.stepChannels != "" {
			otherChannel = fmt.Sprintf(`
resource "octopusdeploy_channel" "other_%[1]s" {
  space_id   = "%[2]s"
  name       = "Other"
  project_id = octopusdeploy_project.%[1]s.id
}
`, project, space.ID)
		}

		stepExtra := ""
		if c.stepDisabled {
			stepExtra += "\n  is_disabled = true"
		}
		if c.stepChannels != "" {
			stepExtra += fmt.Sprintf("\n  channels = %s", c.stepChannels)
		}

		config += fmt.Sprintf(`
resource "octopusdeploy_project" "%[1]s" {
  space_id         = "%[2]s"
  name             = "%[1]s"
  lifecycle_id     = "%[3]s"
  project_group_id = "%[4]s"
}

resource "octopusdeploy_channel" "%[1]s" {
  space_id   = "%[2]s"
  name       = "Git trigger"
  project_id = octopusdeploy_project.%[1]s.id
}
%[5]s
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
%[6]s

  git_dependencies = {
    my_lib = {
      repository_uri       = "https://github.com/octopus/demo.git"
      default_branch       = "main"
      git_credential_type  = "Anonymous"
      github_connection_id = ""
    }
  }

  execution_properties = {
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "PowerShell"
    "Octopus.Action.Script.ScriptBody"   = "Write-Host hello"
  }

  properties = {
    "Octopus.Action.TargetRoles" = "web"
  }
}
`, project, space.ID, space.LifecycleID, space.ProjectGroupID, otherChannel, stepExtra)
	}

	return config + fmt.Sprintf(`
resource "octopusdeploy_git_trigger" "test" {
  space_id = %[1]q # trigger
  name        = %[2]q
  %[3]s
  project_id  = octopusdeploy_project.%[4]s.id
  channel_id  = octopusdeploy_channel.%[4]s.id
  is_disabled = %[5]t

  sources = [{
    deployment_action_slug = %[6]q
    git_dependency_name    = "my_lib"
    include_file_paths     = %[7]s
    exclude_file_paths     = []
  }]

  depends_on = [octopusdeploy_process_step.first, octopusdeploy_process_step.second]
}
`, space.ID, c.name, c.description, c.project, c.disabled, c.slug, c.includePaths)
}
