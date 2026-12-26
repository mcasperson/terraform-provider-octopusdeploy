package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actiontemplates"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const communityAddress = "octopusdeploy_community_step_template.test"

type communityTemplate struct {
	Id                        string
	Name                      string
	Version                   int
	Properties                map[string]string
	Parameters                []any
	Packages                  []any
	Type                      string `json:",omitempty"`
	SpaceId                   string `json:",omitempty"`
	ActionType                string `json:",omitempty"`
	CommunityActionTemplateId string `json:",omitempty"`
}

// communityOctopus answers the requests for step templates from memory, and passes the others on to the server of the
// tests. The library of a real server cannot be changed through the API.
type communityOctopus struct {
	sync.Mutex
	real      http.Handler
	library   map[string]*communityTemplate
	installed map[string]*communityTemplate // by space and ID
	installs  []string
	lastID    int
	// beforeInstall runs after the provider has checked the entry
	beforeInstall func()
}

var (
	communityEntryPath     = regexp.MustCompile(`(?i)^/api/communityactiontemplates/([^/]+)$`)
	communityInstallPath   = regexp.MustCompile(`(?i)^/api/communityactiontemplates/([^/]+)/(installation|actiontemplate)(?:/([^/]+))?$`)
	communityInstalledPath = regexp.MustCompile(`(?i)^/api/(spaces-\d+)/actiontemplates(?:/([^/]+))?$`)
)

func (o *communityOctopus) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	entryMatch, installMatch, installedMatch := communityEntryPath.FindStringSubmatch(r.URL.Path), communityInstallPath.FindStringSubmatch(r.URL.Path), communityInstalledPath.FindStringSubmatch(r.URL.Path)
	if entryMatch == nil && installMatch == nil && installedMatch == nil {
		o.real.ServeHTTP(w, r)
		return
	}
	o.Lock()
	defer o.Unlock()
	answer := func(status int, body any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	refuse := func(status int, message string) {
		answer(status, map[string]any{"ErrorMessage": message, "Errors": []string{message}})
	}
	_, _ = io.Copy(io.Discard, r.Body)

	switch {
	case entryMatch != nil:
		if entry := o.library[strings.ToLower(entryMatch[1])]; entry != nil {
			answer(http.StatusOK, entry)
			return
		}
		refuse(http.StatusNotFound, "Resource is not found or it doesn't exist in the current space context.")
	case installMatch != nil:
		if r.Method == http.MethodPost && o.beforeInstall != nil {
			o.beforeInstall()
			o.beforeInstall = nil
		}
		entry, spaceID := o.library[strings.ToLower(installMatch[1])], installMatch[3]
		var current *communityTemplate
		for _, template := range o.installed {
			if strings.EqualFold(template.SpaceId, spaceID) && strings.EqualFold(template.CommunityActionTemplateId, installMatch[1]) {
				current = template
			}
		}
		switch {
		case r.Method == http.MethodGet && current != nil:
			answer(http.StatusOK, current)
		case r.Method == http.MethodGet:
			refuse(http.StatusNotFound, "Resource is not found or it doesn't exist in the current space context.")
		case entry == nil:
			refuse(http.StatusInternalServerError, "Object reference not set to an instance of an object.")
		case r.Method == http.MethodPost && current != nil:
			refuse(http.StatusBadRequest, fmt.Sprintf("'%s' is already installed.", entry.Name))
		default:
			if current == nil {
				o.lastID++
				current = &communityTemplate{Id: fmt.Sprintf("ActionTemplates-%d", 900000+o.lastID), SpaceId: "Spaces" + spaceID[len("Spaces"):], CommunityActionTemplateId: entry.Id}
				o.installed[strings.ToLower(spaceID+"/"+current.Id)] = current
			}
			o.installs = append(o.installs, r.Method+" "+spaceID)
			current.Name, current.Version, current.Properties, current.ActionType = entry.Name, entry.Version, entry.Properties, entry.Type
			answer(http.StatusCreated, current)
		}
	default:
		key := strings.ToLower(installedMatch[1] + "/" + installedMatch[2])
		if installedMatch[2] == "" {
			items := []*communityTemplate{}
			for _, template := range o.installed {
				if strings.EqualFold(template.SpaceId, installedMatch[1]) {
					items = append(items, template)
				}
			}
			answer(http.StatusOK, map[string]any{"Items": items, "TotalResults": len(items)})
			return
		}
		template := o.installed[key]
		if template == nil {
			refuse(http.StatusNotFound, "Resource is not found or it doesn't exist in the current space context.")
			return
		}
		if r.Method == http.MethodDelete {
			delete(o.installed, key)
		}
		answer(http.StatusOK, template)
	}
}

type communityTest struct {
	*communityOctopus
	t       *testing.T
	address string
	spaceID string
}

func newCommunityTest(t *testing.T) *communityTest {
	t.Helper()
	TestAccPreCheck(t)
	target, err := url.Parse(strings.TrimSuffix(os.Getenv("OCTOPUS_URL"), "/"))
	require.NoError(t, err)
	octopus := &communityOctopus{real: httputil.NewSingleHostReverseProxy(target), library: map[string]*communityTemplate{}, installed: map[string]*communityTemplate{}}
	server := httptest.NewServer(octopus)
	t.Cleanup(server.Close)
	test := &communityTest{communityOctopus: octopus, t: t, address: server.URL, spaceID: octoClient.GetSpaceID()}
	test.publish(1, 1, "echo one")
	test.publish(2, 7, "echo other")
	return test
}

// publish puts a version of an entry in the library.
func (c *communityTest) publish(id int, version int, script string) {
	c.Lock()
	defer c.Unlock()
	entry := fmt.Sprintf("CommunityActionTemplates-%d", id)
	c.library[strings.ToLower(entry)] = &communityTemplate{Id: entry, Name: fmt.Sprintf("Entry %d", id), Version: version, Type: "Octopus.Script",
		Properties: map[string]string{"Octopus.Action.Script.ScriptSource": "Inline", "Octopus.Action.Script.ScriptBody": script}}
}

func (c *communityTest) unpublish(id int) {
	c.Lock()
	defer c.Unlock()
	delete(c.library, fmt.Sprintf("communityactiontemplates-%d", id))
}

func (c *communityTest) hcl(resources string) string {
	return fmt.Sprintf("provider \"octopusdeploy\" {\n  address = %q\n  api_key = %q\n}\n%s", c.address, os.Getenv("OCTOPUS_APIKEY"), resources)
}

func (c *communityTest) named(name string, entry string, attributes ...string) string {
	return fmt.Sprintf("resource \"octopusdeploy_community_step_template\" %q {\n  community_action_template_id = %q\n  %s\n}\n", name, entry, strings.Join(attributes, "\n  "))
}

func (c *communityTest) template(entry string, attributes ...string) string {
	return c.hcl(c.named("test", entry, attributes...))
}

// holds fails unless exactly these entries are installed.
func (c *communityTest) holds(entries ...string) error {
	c.Lock()
	defer c.Unlock()
	held := []string{}
	for _, template := range c.installed {
		held = append(held, fmt.Sprintf("%s@%d", template.CommunityActionTemplateId, template.Version))
	}
	sort.Strings(held)
	if len(held) != len(entries) || strings.Join(held, ",") != strings.Join(entries, ",") {
		return fmt.Errorf("Octopus holds %v instead of %v", held, entries)
	}
	return nil
}

func (c *communityTest) checkHolds(entries ...string) resource.TestCheckFunc {
	return func(*terraform.State) error { return c.holds(entries...) }
}

// stillHolds is for the step after one that failed, because a failed step runs no checks.
func (c *communityTest) stillHolds(entries ...string) func() {
	return func() { require.NoError(c.t, c.holds(entries...)) }
}

func (c *communityTest) run(steps ...resource.TestStep) {
	c.t.Helper()
	resource.Test(c.t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
		CheckDestroy:             c.checkHolds(),
	})
}

func communityAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(communityAddress, action)}, checks...)}
}

func communityScript(script string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttr(communityAddress, "properties.Octopus.Action.Script.ScriptBody", script)
}

// A replacement uninstalled the step template and then failed to install the new one.
func TestAccCommunityStepTemplateIsNotReplacedByWhatCannotBeInstalled(t *testing.T) {
	c := newCommunityTest(t)
	good := "CommunityActionTemplates-1"
	c.run(
		resource.TestStep{Config: c.template(good), Check: c.checkHolds(good + "@1")},
		resource.TestStep{Config: c.template("CommunityActionTemplates-999"), ExpectError: regexp.MustCompile("no\\s+such\\s+entry")},
		resource.TestStep{PreConfig: c.stillHolds(good + "@1"), Config: c.template(good, `space_id = "Spaces-999999"`), ExpectError: regexp.MustCompile("space\\s+does\\s+not\\s+exist")},
		resource.TestStep{PreConfig: c.stillHolds(good + "@1"), Config: c.template("CommunityActionTemplates-2", "version = 6"), ExpectError: regexp.MustCompile("holds\\s+version\\s+7")},
		resource.TestStep{
			PreConfig:        c.stillHolds(good + "@1"),
			Config:           c.template(good),
			ConfigPlanChecks: communityAction(plancheck.ResourceActionNoop),
		},
		resource.TestStep{Config: c.template("CommunityActionTemplates-2"), ConfigPlanChecks: communityAction(plancheck.ResourceActionReplace), Check: c.checkHolds("CommunityActionTemplates-2@7")},
	)
}

// The IDs became part of an address. A blank space ID installed into the default space, and one with a path into another
// space, where Terraform did not find it again.
func TestAccCommunityStepTemplateRefusesOtherTextsAsIDs(t *testing.T) {
	c := newCommunityTest(t)
	refused := func(message string, config string) resource.TestStep {
		return resource.TestStep{Config: config, ExpectError: regexp.MustCompile(message)}
	}
	steps := []resource.TestStep{}
	for _, entry := range []string{"", " ", "04a74a00-967d-496a-a966-1acd17fededf", "CommunityActionTemplates-01", "CommunityActionTemplates-1 ", " CommunityActionTemplates-1", "CommunityActionTemplates-1/../CommunityActionTemplates-2", "CommunityActionTemplates-1?x=1", "ActionTemplates-1"} {
		steps = append(steps, refused("must\\s+be\\s+the\\s+ID\\s+of\\s+an\\s+entry", c.template(entry)))
	}
	for _, space := range []string{"", " ", "Default", "Spaces-1 ", "Spaces-1?x=1", "Spaces-2/../Spaces-1"} {
		steps = append(steps, refused("must\\s+be\\s+the\\s+ID\\s+of\\s+a\\s+space", c.template("CommunityActionTemplates-1", fmt.Sprintf("space_id = %q", space))))
	}
	// Terraform checks a value again when it is only known during the apply.
	steps = append(steps, refused("must\\s+be\\s+the\\s+ID\\s+of\\s+a\\s+space", c.hcl(`resource "terraform_data" "space" { input = " " }
resource "octopusdeploy_community_step_template" "test" {
  community_action_template_id = "CommunityActionTemplates-1"
  space_id                     = terraform_data.space.output
}`)))
	c.run(append(steps, resource.TestStep{Config: c.hcl(""), Check: func(*terraform.State) error {
		if len(c.installs) != 0 {
			return fmt.Errorf("Octopus was asked to install: %v", c.installs)
		}
		return nil
	}})...)
}

func TestAccCommunityStepTemplateIDsInAnotherCase(t *testing.T) {
	c := newCommunityTest(t)
	upper := []string{"CommunityActionTemplates-1", fmt.Sprintf("space_id = %q", c.spaceID)}
	c.run(
		resource.TestStep{Config: c.template("communityactiontemplates-1", fmt.Sprintf("space_id = %q", strings.ToLower(c.spaceID)))},
		resource.TestStep{Config: c.template(upper[0], upper[1]), ConfigPlanChecks: communityAction(plancheck.ResourceActionUpdate)},
		resource.TestStep{Config: c.template(upper[0], upper[1]), ConfigPlanChecks: communityAction(plancheck.ResourceActionNoop), Check: func(*terraform.State) error {
			if len(c.installs) != 1 {
				return fmt.Errorf("Octopus was asked to install: %v", c.installs)
			}
			return nil
		}},
	)
}

// The script comes from outside, so it must be possible to review it before it is installed.
func TestAccCommunityStepTemplateVersionShowsTheScriptInThePlan(t *testing.T) {
	c := newCommunityTest(t)
	entry := "CommunityActionTemplates-1"
	var id string
	c.run(
		resource.TestStep{Config: c.template(entry, "version = 1"),
			ConfigPlanChecks: communityAction(plancheck.ResourceActionCreate, plansCommunityScript("echo one")),
			Check: resource.ComposeTestCheckFunc(communityScript("echo one"), func(s *terraform.State) error {
				id = s.RootModule().Resources[communityAddress].Primary.ID
				return nil
			})},
		resource.TestStep{PreConfig: func() { c.publish(1, 2, "echo two") }, Config: c.template(entry, "version = 1"), ConfigPlanChecks: communityAction(plancheck.ResourceActionNoop)},
		resource.TestStep{Config: c.template(entry, "version = 3"), ExpectError: regexp.MustCompile("holds\\s+version\\s+2")},
		resource.TestStep{Config: c.template(entry, "version = 2"),
			ConfigPlanChecks: communityAction(plancheck.ResourceActionUpdate, plansCommunityScript("echo two")),
			Check: resource.ComposeTestCheckFunc(communityScript("echo two"), resource.TestCheckResourceAttrWith(communityAddress, "id", func(value string) error {
				if value != id {
					return fmt.Errorf("the upgrade replaced %s by %s", id, value)
				}
				return nil
			}))},
		// Without a version, the installed one stays.
		resource.TestStep{PreConfig: func() { c.publish(1, 3, "echo three") }, Config: c.template(entry), ConfigPlanChecks: communityAction(plancheck.ResourceActionNoop), Check: communityScript("echo two")},
	)
}

// plansCommunityScript checks that the plan shows this script.
type plansCommunityScript string

func (script plansCommunityScript) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	for _, change := range req.Plan.ResourceChanges {
		after, _ := change.Change.After.(map[string]any)
		properties, _ := after["properties"].(map[string]any)
		if change.Address == communityAddress && properties["Octopus.Action.Script.ScriptBody"] != string(script) {
			resp.Error = fmt.Errorf("the plan shows the properties %v", properties)
		}
	}
}

func TestAccCommunityStepTemplateLibraryChangesDuringTheApply(t *testing.T) {
	c := newCommunityTest(t)
	entry := "CommunityActionTemplates-1"
	c.run(
		resource.TestStep{Config: c.template(entry, "version = 1"),
			ConfigPlanChecks: communityAction(plancheck.ResourceActionCreate, betweenPlanAndApply(func() error {
				c.publish(1, 2, "echo two")
				return nil
			})),
			ExpectError: regexp.MustCompile("holds\\s+(another\\s+)?version")},
		resource.TestStep{
			PreConfig: func() {
				require.NoError(t, c.holds())
				c.Lock()
				defer c.Unlock()
				c.beforeInstall = func() {
					updated := *c.library[strings.ToLower(entry)]
					updated.Version, updated.Properties = 3, map[string]string{"Octopus.Action.Script.ScriptBody": "echo three"}
					c.library[strings.ToLower(entry)] = &updated
				}
			},
			Config:      c.template(entry, "version = 2"),
			ExpectError: regexp.MustCompile("installed\\s+version\\s+3\\s+instead\\s+of\\s+version\\s+2"),
		},
		resource.TestStep{PreConfig: c.stillHolds(), Config: c.template(entry), Check: c.checkHolds(entry + "@3")},
	)
}

// Somebody upgraded it in Octopus. That is no reason to refuse terraform destroy, which the end of the test runs.
func TestAccCommunityStepTemplateUpgradedPastTheVersion(t *testing.T) {
	c := newCommunityTest(t)
	entry := "CommunityActionTemplates-1"
	c.run(
		resource.TestStep{Config: c.template(entry, "version = 1")},
		resource.TestStep{
			PreConfig: func() {
				c.publish(1, 2, "echo two")
				for _, template := range c.installed {
					template.Version = 2
				}
			},
			Config: c.template(entry, "version = 1"), ExpectError: regexp.MustCompile("unable\\s+to\\s+upgrade"),
		},
		resource.TestStep{Config: c.template(entry, "version = 1"), PlanOnly: true, ExpectNonEmptyPlan: true},
	)
}

// Terraform does not order the create and the destroy of a renamed resource.
func TestAccCommunityStepTemplateRename(t *testing.T) {
	c := newCommunityTest(t)
	entry := "CommunityActionTemplates-1"
	c.run(
		resource.TestStep{Config: c.template(entry)},
		resource.TestStep{Config: c.hcl(c.named("renamed", entry)), Check: c.checkHolds(entry + "@1")},
		// Two resources for one entry can never work.
		resource.TestStep{Config: c.hcl(c.named("renamed", entry) + c.named("second", entry)), ExpectError: regexp.MustCompile("already\\s+installed\\s+in\\s+the\\s+space")},
		resource.TestStep{PreConfig: c.stillHolds(entry + "@1"), Config: c.hcl(c.named("renamed", entry)), PlanOnly: true},
	)
}

func TestAccCommunityStepTemplateImport(t *testing.T) {
	c := newCommunityTest(t)
	custom := "ActionTemplates-899999"
	c.installed[strings.ToLower(c.spaceID+"/"+custom)] = &communityTemplate{Id: custom, Name: "Custom", Version: 1, SpaceId: c.spaceID, ActionType: "Octopus.Script"}
	config := c.template("CommunityActionTemplates-1")
	importID := func(format string) resource.ImportStateIdFunc {
		return func(s *terraform.State) (string, error) {
			return fmt.Sprintf(format, c.spaceID, s.RootModule().Resources[communityAddress].Primary.ID), nil
		}
	}
	fixed := func(id string) resource.ImportStateIdFunc {
		return func(*terraform.State) (string, error) { return id, nil }
	}
	c.run(
		resource.TestStep{Config: config},
		resource.TestStep{ResourceName: communityAddress, ImportState: true, ImportStateVerify: true},
		resource.TestStep{ResourceName: communityAddress, ImportState: true, ImportStateVerify: true, ImportStateIdFunc: importID("%s:%s")},
		// The next apply replaced a custom step template, which deleted it.
		resource.TestStep{ResourceName: communityAddress, ImportState: true, ImportStateIdFunc: fixed(custom), ExpectError: regexp.MustCompile("custom\\s+step\\s+template")},
		resource.TestStep{ResourceName: communityAddress, ImportState: true, ImportStateIdFunc: fixed("CommunityActionTemplates-1"), ExpectError: regexp.MustCompile("Incorrect\\s+Import")},
		resource.TestStep{ResourceName: communityAddress, ImportState: true, ImportStateIdFunc: fixed(":ActionTemplates-1"), ExpectError: regexp.MustCompile("Incorrect\\s+Import")},
		resource.TestStep{PreConfig: func() { delete(c.installed, strings.ToLower(c.spaceID+"/"+custom)) }, Config: config, PlanOnly: true},
	)
}

func TestAccCommunityStepTemplateDeletedBeforeTheDestroy(t *testing.T) {
	c := newCommunityTest(t)
	c.run(
		resource.TestStep{Config: c.template("CommunityActionTemplates-1")},
		// The entry left the library, and the step template does not need it.
		resource.TestStep{PreConfig: func() { c.unpublish(1) }, Config: c.template("CommunityActionTemplates-1"), ConfigPlanChecks: communityAction(plancheck.ResourceActionNoop)},
		resource.TestStep{Config: c.hcl(""), ConfigPlanChecks: communityAction(plancheck.ResourceActionDestroy, betweenPlanAndApply(func() error {
			c.Lock()
			defer c.Unlock()
			c.installed = map[string]*communityTemplate{}
			return nil
		}))},
	)
}

// Against the library of the server: every value that the plan shows for a version has to be what Octopus installs.
func TestAccCommunityStepTemplateVersionFromTheRealLibrary(t *testing.T) {
	TestAccPreCheck(t)
	library, err := octoClient.CommunityActionTemplates.Get(actions.CommunityActionTemplatesQuery{Take: 100})
	require.NoError(t, err)
	if len(library.Items) == 0 {
		forceCommunityStepTemplateRefresh()
		library, err = octoClient.CommunityActionTemplates.Get(actions.CommunityActionTemplatesQuery{Take: 100})
		require.NoError(t, err)
	}
	space := NewTestSpace(t)
	config, count := "", 0
	for _, entry := range library.Items {
		// Octopus refuses to install an inline script that comes with a package
		if entry.Properties["Octopus.Action.Script.ScriptSource"].Value == "Inline" && len(entry.Packages) == 0 && count < 20 {
			config += fmt.Sprintf("resource \"octopusdeploy_community_step_template\" \"test%d\" {\n  space_id = %q\n  community_action_template_id = %q\n  version = %d\n}\n", count, space.ID, entry.GetID(), entry.Version)
			count++
		}
	}
	if count == 0 {
		t.Skip("The server could not download the community library")
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config, Check: resource.TestCheckResourceAttr("octopusdeploy_community_step_template.test0", "space_id", space.ID)},
			{Config: config, PlanOnly: true},
		},
		CheckDestroy: func(*terraform.State) error {
			left, err := actiontemplates.GetByQuery(octoClient, space.ID, actiontemplates.Query{Take: 1})
			if err == nil && len(left.Items) != 0 {
				err = fmt.Errorf("%s is still installed", left.Items[0].ID)
			}
			return err
		},
	})
}

// A step can name the version that the same apply creates. The plan failed because Octopus did not have it yet.
func TestAccProcessTemplatedStepNamesAVersionThatTheApplyCreates(t *testing.T) {
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(script string, version int) string {
		return fmt.Sprintf(`
data "octopusdeploy_lifecycles" "default" { partial_name = "Default Lifecycle" }
resource "octopusdeploy_project_group" "test" { name = %[1]q }
resource "octopusdeploy_project" "test" {
  name             = %[1]q
  lifecycle_id     = data.octopusdeploy_lifecycles.default.lifecycles[0].id
  project_group_id = octopusdeploy_project_group.test.id
}
resource "octopusdeploy_step_template" "test" {
  name            = %[1]q
  action_type     = "Octopus.Script"
  step_package_id = "Octopus.Script"
  packages        = []
  parameters      = []
  properties = {
    "Octopus.Action.Script.ScriptBody"   = %[2]q
    "Octopus.Action.Script.ScriptSource" = "Inline"
    "Octopus.Action.Script.Syntax"       = "Bash"
  }
}
resource "octopusdeploy_process" "test" { project_id = octopusdeploy_project.test.id }
resource "octopusdeploy_process_templated_step" "test" {
  process_id           = octopusdeploy_process.test.id
  name                 = "step"
  template_id          = octopusdeploy_step_template.test.id
  template_version     = %[3]d
  execution_properties = { "Octopus.Action.RunOnServer" = "True" }
}`, name, script, version)
	}
	const step = "octopusdeploy_process_templated_step.test"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config("echo one", 0)},
			{Config: config("echo two", 1), Check: resource.TestCheckResourceAttr(step, "template_properties.Octopus.Action.Script.ScriptBody", "echo two")},
			{Config: config("echo two", 9), ExpectError: regexp.MustCompile("(?i)version'?\\s*'?9")},
			{Config: config("echo two", 1), PlanOnly: true},
		},
	})
}
