package octopusdeploy_framework

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/teams"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/userroles"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/users"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/variables"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const variableTestResource = "octopusdeploy_variable.test"

// Octopus reports whether the calling user can edit a variable, so a caller that can only view it must
// not get a different plan (issue #303).
func TestAccVariableIsEditableDoesNotDependOnTheCaller(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	viewer := space.ProviderConfig()
	viewer = strings.Replace(viewer, "{", fmt.Sprintf("{\n\tapi_key = %q", newVariableViewerAPIKey(t, space)), 1)

	steps := []resource.TestStep{}
	for _, attribute := range []string{"", "is_editable = true", "is_editable = false"} {
		config := variableTestOwner(space, "first") + variableTestConfig(space, "test", "first", "Example", `value = "x"`+"\n"+attribute)
		steps = append(steps,
			// The framework also plans after each step, with the key of that step.
			resource.TestStep{Config: space.ProviderConfig() + config},
			resource.TestStep{
				Config: viewer + config,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				}},
				Check: func(s *terraform.State) error {
					want := fmt.Sprint(attribute != "is_editable = false")
					return resource.TestCheckResourceAttr(variableTestResource, "is_editable", want)(s)
				},
			},
		)
	}
	// Leave a configuration the final destroy can use.
	steps = append(steps, resource.TestStep{
		Config: space.ProviderConfig() + variableTestOwner(space, "first") + variableTestConfig(space, "test", "first", "Example", `value = "y"`),
		Check:  resource.TestCheckResourceAttr(variableTestResource, "value", "y"),
	})

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// The provider stays on the default space, so the import has to name the space of the variable.
func TestAccVariableImportReadsEveryAttribute(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	bodies := map[string]string{
		"plain":    `value = "x"`,
		"no_value": ``,
		"scoped":   `value = "x"` + "\nscope { roles = [\"db\", \"web\"] }",
		"prompted": "value = \"b\"\nprompt {\nlabel = \"l\"\nis_required = true\n}",
		"select":   "value = \"b\"\nprompt {\ndisplay_settings {\ncontrol_type = \"Select\"\nselect_option {\nvalue = \"b\"\ndisplay_name = \"B\"\n}\n}\n}",
	}

	config := variableTestOwner(space, "first")
	for name, body := range bodies {
		config += variableTestConfig(space, name, "first", name, body)
	}
	config += fmt.Sprintf(`
resource "octopusdeploy_variable" "sensitive" {
  owner_id        = octopusdeploy_library_variable_set.first.id
  space_id        = %q
  name            = "sensitive"
  type            = "Sensitive"
  is_sensitive    = true
  sensitive_value = "secret"
}`, space.ID)

	importID := func(resourceName string) resource.ImportStateIdFunc {
		return func(s *terraform.State) (string, error) {
			attributes := s.RootModule().Resources[resourceName].Primary.Attributes
			return space.ID + ":" + attributes["owner_id"] + ":" + attributes["id"], nil
		}
	}

	steps := []resource.TestStep{{Config: config}}
	for name := range bodies {
		steps = append(steps, resource.TestStep{
			ResourceName:      "octopusdeploy_variable." + name,
			ImportState:       true,
			ImportStateVerify: true,
			ImportStateIdFunc: importID("octopusdeploy_variable." + name),
		})
	}
	steps = append(steps,
		resource.TestStep{
			ResourceName:            "octopusdeploy_variable.sensitive",
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{"sensitive_value"},
			ImportStateIdFunc:       importID("octopusdeploy_variable.sensitive"),
		},
		resource.TestStep{
			ResourceName:  "octopusdeploy_variable.plain",
			ImportState:   true,
			ImportStateId: "LibraryVariableSets-1:",
			ExpectError:   regexp.MustCompile("unexpected import identifier"),
		},
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// A new variable used to take the ID of a sibling whose scope covers its own, and a padded name used to
// leave a variable in Octopus that Terraform did not know about.
func TestAccVariableCreateFindsItsOwnID(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	wide := variableTestOwner(space, "first") + variableTestConfig(space, "wide", "first", "Example", "value = \"x\"\nscope { roles = [\"web\", \"db\"] }")
	narrow := variableTestConfig(space, "test", "first", "Example", "value = \"x\"\nscope { roles = [\"web\"] }")
	padded := variableTestConfig(space, "padded", "first", "  padded  ", `value = "x"`)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: wide},
			{
				Config: wide + narrow + padded,
				Check: func(s *terraform.State) error {
					ids := map[string]bool{}
					for _, name := range []string{"wide", "test", "padded"} {
						ids[s.RootModule().Resources["octopusdeploy_variable."+name].Primary.ID] = true
					}
					if len(ids) != 3 {
						return fmt.Errorf("expected three different variable IDs, got %v", ids)
					}
					return nil
				},
			},
			{
				Config: wide,
				Check:  testAccCheckVariableCount(space, 1),
			},
		},
	})
}

func TestAccVariableMovesToAnotherOwner(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	owners := variableTestOwner(space, "first") + variableTestOwner(space, "second")
	first := owners + variableTestConfig(space, "test", "first", "Example", `value = "x"`)
	second := owners + variableTestConfig(space, "test", "second", "Example", `value = "x"`)

	expect := func(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(variableTestResource, action)}}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: first},
			{
				Config:           second,
				ConfigPlanChecks: expect(plancheck.ResourceActionReplace),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(variableTestResource, "owner_id", "octopusdeploy_library_variable_set.second", "id"),
					testAccCheckVariableCount(space, 1),
				),
			},
			// The deprecated attribute names the same owner, so nothing moves.
			{
				Config:           strings.Replace(second, "owner_id", "project_id", 1),
				ConfigPlanChecks: expect(plancheck.ResourceActionUpdate),
			},
		},
	})
}

// Octopus keeps scopes as sets and drops empty values. The framework plans after every step, which is
// where a value that Octopus answers differently shows up.
func TestAccVariableKeepsTheConfiguredShape(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := func(body string) string {
		return variableTestOwner(space, "first") + variableTestConfig(space, "test", "first", "Example", "value = \"x\"\n"+body)
	}
	prompt := config(`prompt { label = "l" }`)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config(`scope { environments = [] }`)},
			{Config: config(`scope { roles = ["web", "web", "db"] }`)},
			{Config: config("scope {\nroles = [\"web\"]\nenvironments = []\n}")},
			{Config: config(`scope {}`)},
			// This crashed the provider.
			{Config: config("prompt {\ndisplay_settings { control_type = \"Select\" }\n}")},
			{Config: prompt},
			// So did a prompt that was removed in Octopus.
			{
				PreConfig: func() {
					set := testVariableSets(t, space)[0]
					set.Variables[0].Prompt = nil
					if _, err := variables.Update(space.Client, space.ID, set.OwnerID, set); err != nil {
						t.Fatal(err)
					}
				},
				Config: prompt,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(variableTestResource, plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr(variableTestResource, "prompt.0.label", "l"),
			},
		},
	})
}

func TestAccVariableRefusesValuesThatNeverReachOctopus(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := func(body string) string {
		return variableTestOwner(space, "first") + variableTestConfig(space, "test", "first", "Example", body)
	}
	sensitive := func(config string) string { return strings.Replace(config, `"String"`, `"Sensitive"`, 1) }

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      sensitive(config("is_sensitive = true\nvalue = \"x\"")),
				ExpectError: regexp.MustCompile("takes its value from\\s+sensitive_value"),
			},
			{
				Config:      config("prompt {\ndisplay_settings {\ncontrol_type = \"Checkbox\"\nselect_option {\nvalue = \"a\"\ndisplay_name = \"A\"\n}\n}\n}"),
				ExpectError: regexp.MustCompile("select_option can only be used"),
			},
			// A type that is not known while planning is checked during the apply.
			{
				Config: "resource \"terraform_data\" \"type\" { input = \"Sensitive\" }\n" +
					strings.Replace(config("is_sensitive = true\nsensitive_value = \"x\""), `"String"`, "terraform_data.type.output", 1),
				Check: resource.TestCheckResourceAttr(variableTestResource, "type", "Sensitive"),
			},
		},
	})
}

// Octopus refuses these at the apply, with no plan-time warning: a prompted variable scoped to
// anything but environment, process or channel; a WorkerPool variable scoped to a role or a
// machine; a select option whose value or display name breaks the "value|display" line format;
// a blank scope member (silently dropped by Octopus); a tenant tag without a tag set; a name
// that is blank or over 200 characters once trimmed; and switching to Sensitive without a value.
func TestAccVariableRefusesServerSideScopeAndPromptRules(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := func(body string) string {
		return variableTestOwner(space, "first") + variableTestConfig(space, "test", "first", "Example", body)
	}
	steps := []resource.TestStep{
		{Config: config("value = \"x\"\nprompt { label = \"l\" }\nscope { roles = [\"web\"] }"), ExpectError: regexp.MustCompile("Prompted variables cannot be scoped")},
		{Config: config("value = \"x\"\nprompt { label = \"l\" }\nscope { tenant_tags = [\"Region/APAC\"] }"), ExpectError: regexp.MustCompile("Prompted variables cannot be scoped")},
		{Config: config("value = \"x\"\nscope { environments = [\"\"] }"), ExpectError: regexp.MustCompile("must not be blank")},
		{Config: config("value = \"x\"\nscope { environments = [\"  \"] }"), ExpectError: regexp.MustCompile("must not be blank")},
		{Config: config("value = \"x\"\nscope { tenant_tags = [\"notatag\"] }"), ExpectError: regexp.MustCompile("TagSetName/TagName")},
		{Config: config("value = \"x\"\nprompt {\n  display_settings {\n    control_type = \"Select\"\n    select_option {\n      value = \"a|b\"\n      display_name = \"A\"\n    }\n  }\n}"), ExpectError: regexp.MustCompile("select_option value")},
		{Config: config("value = \"x\"\nprompt {\n  display_settings {\n    control_type = \"Select\"\n    select_option {\n      value = \"a\"\n      display_name = \"A\\nB\"\n    }\n  }\n}"), ExpectError: regexp.MustCompile("select_option display_name")},
		{Config: strings.Replace(config("value = \"x\""), `"Example"`, fmt.Sprintf("%q", strings.Repeat("X", 201)), 1), ExpectError: regexp.MustCompile("200 characters")},
		{Config: strings.Replace(config("value = \"x\""), `"Example"`, `"   "`, 1), ExpectError: regexp.MustCompile("must not be blank")},
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func TestAccVariableRefusesWorkerPoolScopesAndSensitiveWithoutValue(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	workerPool := variableTestOwner(space, "first") + fmt.Sprintf(`
resource "octopusdeploy_variable" "test" {
  owner_id = octopusdeploy_library_variable_set.first.id
  space_id = %q
  name     = "Example"
  type     = "WorkerPool"
  value    = "WorkerPools-1"
  scope { roles = ["web"] }
}
`, space.ID)
	plain := variableTestOwner(space, "first") + variableTestConfig(space, "test", "first", "Example", `value = "x"`)
	sensitive := variableTestOwner(space, "first") + fmt.Sprintf(`
resource "octopusdeploy_variable" "test" {
  owner_id     = octopusdeploy_library_variable_set.first.id
  space_id     = %q
  name         = "Example"
  type         = "Sensitive"
  is_sensitive = true
}
`, space.ID)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: workerPool, ExpectError: regexp.MustCompile("WorkerPool")},
			{Config: plain},
			{Config: sensitive, ExpectError: regexp.MustCompile("sensitive_value")},
			{Config: plain},
		},
	})
}

// Octopus finds a tenant tag in any case and answers its own spelling, which gave a change on every plan.
func TestAccVariableTenantTagInAnotherCase(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	config := func(tags string) string {
		return space.ProviderConfig() + fmt.Sprintf(`
resource "octopusdeploy_tag_set" "region" {
  name     = "Region"
  space_id = %q
}

resource "octopusdeploy_tag" "region" {
  count            = 2
  name             = ["APAC", "EMEA"][count.index]
  color            = "#333333"
  tag_set_id       = octopusdeploy_tag_set.region.id
  tag_set_space_id = %q
}
`, space.ID, space.ID) + variableTestOwner(space, "first") +
			variableTestConfig(space, "test", "first", "Example", "value = \"x\"\ndepends_on = [octopusdeploy_tag.region]\nscope { tenant_tags = "+tags+" }")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		// The framework also plans after each step, and expects no changes.
		Steps: []resource.TestStep{
			{
				Config: config(`["region/emea", "REGION/apac"]`),
				Check:  resource.TestCheckResourceAttr(variableTestResource, "scope.0.tenant_tags.0", "region/emea"),
			},
			{
				Config: config(`["region/apac"]`),
				Check: func(*terraform.State) error {
					sets, err := allVariableSets(space)
					if err != nil {
						return err
					}
					if tags := sets[0].Variables[0].Scope.TenantTags; len(tags) != 1 || tags[0] != "Region/APAC" {
						return fmt.Errorf("expected the variable to keep one tag, got %v", tags)
					}
					return nil
				},
			},
		},
	})
}

// A read that fails says nothing about the variable. It must be an error, and the variable must stay in
// the state. A variable that is gone must not fail the destroy either.
func TestAccVariableReadFailureIsReported(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	target, err := url.Parse(os.Getenv("OCTOPUS_URL"))
	require.NoError(t, err)

	var failing atomic.Bool
	forward := httputil.NewSingleHostReverseProxy(target)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failing.Load() && strings.Contains(r.URL.Path, "/variables/") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"ErrorMessage": "injected failure"}`))
			return
		}
		forward.ServeHTTP(w, r)
	}))
	defer proxy.Close()

	config := fmt.Sprintf("provider \"octopusdeploy\" {\naddress = %q\nspace_id = %q\n}\n", proxy.URL, space.ID) +
		variableTestOwner(space, "first") + variableTestConfig(space, "test", "first", "Example", `value = "x"`)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config},
			{
				PreConfig:   func() { failing.Store(true) },
				Config:      config,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile("injected failure"),
			},
			{
				PreConfig: func() { failing.Store(false) },
				Config:    config,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				}},
			},
		},
	})
}

func TestFindCreatedVariable(t *testing.T) {
	variable := func(id, name string, roles ...string) *variables.Variable {
		v := variables.NewVariable(name)
		v.ID = id
		v.Scope.Roles = roles
		return v
	}
	existing := map[string]bool{"old": true}
	wanted := variable("", " A ", "web")

	found, err := findCreatedVariable(existing, []*variables.Variable{variable("old", "A", "web", "db"), variable("new", "A", "web")}, wanted)
	require.NoError(t, err)
	require.Equal(t, "new", found.GetID())

	// Another client added two variables at the same time.
	found, err = findCreatedVariable(existing, []*variables.Variable{variable("other", "B", "web"), variable("wide", "A", "web", "db"), variable("new", "A", "web")}, wanted)
	require.NoError(t, err)
	require.Equal(t, "new", found.GetID())

	_, err = findCreatedVariable(existing, []*variables.Variable{variable("old", "A", "web")}, wanted)
	require.Error(t, err)
}

func variableTestOwner(space *TestSpace, label string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_library_variable_set" %q {
  name     = %q
  space_id = %q
}
`, label, label, space.ID)
}

func variableTestConfig(space *TestSpace, label, owner, name, body string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_variable" %q {
  owner_id = octopusdeploy_library_variable_set.%s.id
  space_id = %q
  name     = %q
  type     = "String"
  %s
}
`, label, owner, space.ID, name, body)
}

func testVariableSets(t *testing.T, space *TestSpace) []variables.VariableSet {
	t.Helper()
	sets, err := allVariableSets(space)
	require.NoError(t, err)
	return sets
}

func allVariableSets(space *TestSpace) ([]variables.VariableSet, error) {
	owners, err := space.Client.LibraryVariableSets.GetAll()
	if err != nil {
		return nil, err
	}

	sets := make([]variables.VariableSet, 0, len(owners))
	for _, owner := range owners {
		set, err := variables.GetAll(space.Client, space.ID, owner.GetID())
		if err != nil {
			return nil, err
		}
		sets = append(sets, set)
	}
	return sets, nil
}

func testAccCheckVariableCount(space *TestSpace, want int) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		sets, err := allVariableSets(space)
		if err != nil {
			return err
		}
		count := 0
		for _, set := range sets {
			count += len(set.Variables)
		}
		if count != want {
			return fmt.Errorf("expected %d variables in Octopus, got %d", want, count)
		}
		return nil
	}
}

// newVariableViewerAPIKey returns the key of a service account that can view the space and edit nothing.
func newVariableViewerAPIKey(t *testing.T, space *TestSpace) string {
	t.Helper()
	name := "TF-viewer-" + acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)

	user := users.NewUser(name, name)
	user.IsService = true
	user, err := octoClient.Users.Add(user)
	require.NoError(t, err)
	t.Cleanup(func() {
		if err := octoClient.Users.DeleteByID(user.GetID()); err != nil {
			t.Logf("failed to delete user %s: %s", user.GetID(), err)
		}
	})

	team := teams.NewTeam(name)
	team.MemberUserIDs = []string{user.GetID()}
	team.SpaceID = space.ID
	team, err = space.Client.Teams.Add(team)
	require.NoError(t, err)

	role := userroles.NewScopedUserRole("userroles-spaceviewer")
	role.TeamID = team.GetID()
	role.SpaceID = space.ID
	_, err = space.Client.ScopedUserRoles.Add(role)
	require.NoError(t, err)

	key, err := octoClient.APIKeys.Create(users.NewAPIKey("variable acceptance test", user.GetID()))
	require.NoError(t, err)
	return key.APIKey
}
