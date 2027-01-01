package octopusdeploy_framework

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const onePixelPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

func projectIconAttribute(id, color string) string {
	return fmt.Sprintf("icon = {\n id = %q\n color = %q\n}\n", id, color)
}

// checkProjectIcon checks the state and what Octopus holds. An empty ID stands for a logo that is not an icon.
func checkProjectIcon(client *client.Client, id, color string) resource.TestCheckFunc {
	inState := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(projectSettingsPrefix, "icon.id", id),
		resource.TestCheckResourceAttr(projectSettingsPrefix, "icon.color", color),
	)
	if id == "" {
		inState = resource.TestCheckNoResourceAttr(projectSettingsPrefix, "icon.id")
	}
	return resource.ComposeTestCheckFunc(inState, checkHeldProjectIcon(client, id, color))
}

func checkHeldProjectIcon(client *client.Client, id, color string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		project, err := getProject(client, client.GetSpaceID(), state.RootModule().Resources[projectSettingsPrefix].Primary.ID)
		if err != nil {
			return err
		}
		held := projectIcon{}
		if project.Icon != nil {
			held = *project.Icon
		}
		if want := (projectIcon{ID: id, Color: color}); held != want {
			return fmt.Errorf("Octopus holds the icon %+v, want %+v", held, want)
		}
		return nil
	}
}

func projectNamed(name string) (*projects.Project, error) {
	found, err := projects.Get(octoClient, octoClient.GetSpaceID(), projects.ProjectsQuery{Name: name})
	if err != nil {
		return nil, err
	}
	if len(found.Items) != 1 {
		return nil, fmt.Errorf("found %d projects named %q", len(found.Items), name)
	}
	return found.Items[0], nil
}

// setIconInOctopus does what the portal does when somebody picks an icon there.
func setIconInOctopus(name, id, color string) error {
	project, err := projectNamed(name)
	if err != nil {
		return err
	}
	return writeProjectIcon(octoClient, project.SpaceID, project.ID, flattenProjectIcon(&projectIcon{ID: id, Color: color}), nil)
}

func uploadProjectLogo(name string) error {
	project, err := projectNamed(name)
	if err != nil {
		return err
	}
	image, err := base64.StdEncoding.DecodeString(onePixelPNG)
	if err != nil {
		return err
	}

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("file", "logo.png")
	if err != nil {
		return err
	}
	if _, err := file.Write(image); err != nil {
		return err
	}
	if err := form.Close(); err != nil {
		return err
	}

	address := fmt.Sprintf("%s/api/%s/projects/%s/logo", os.Getenv("OCTOPUS_URL"), project.SpaceID, project.ID)
	request, err := http.NewRequest(http.MethodPost, address, &body)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("X-Octopus-ApiKey", os.Getenv("OCTOPUS_APIKEY"))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		answer, _ := io.ReadAll(response.Body)
		return fmt.Errorf("uploading a logo answered %d: %s", response.StatusCode, answer)
	}
	return nil
}

func expectProjectAction(action plancheck.ResourceActionType, more ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(projectSettingsPrefix, action)}, more...)}
}

// Issue #117: the icon of a project could only be set in the portal.
func TestAccProjectIcon(t *testing.T) {
	t.Parallel()
	TestAccPreCheck(t)
	name := projectSettingsName()
	config := func(body string) string { return projectSettingsConfig(name, body) }

	runProjectSettingsTest(t,
		resource.TestStep{Config: config(projectIconAttribute("rocket", "#5E2EA2")), Check: checkProjectIcon(octoClient, "rocket", "#5E2EA2")},
		resource.TestStep{
			Config:           config(projectIconAttribute("rocket", "#5e2ea2")),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionUpdate),
			Check:            checkProjectIcon(octoClient, "rocket", "#5e2ea2"),
		},
		resource.TestStep{
			Config: config(projectIconAttribute("mountains", "#5e2ea2")),
			Check:  checkProjectIcon(octoClient, "mountains", "#5e2ea2"),
		},
		// An icon that was changed in Octopus is put back
		resource.TestStep{
			PreConfig:        func() { require.NoError(t, setIconInOctopus(name, "bolt", "#010203")) },
			Config:           config(projectIconAttribute("mountains", "#5e2ea2")),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionUpdate),
			Check:            checkProjectIcon(octoClient, "mountains", "#5e2ea2"),
		},
		// So is one that was replaced by an image
		resource.TestStep{
			PreConfig:        func() { require.NoError(t, uploadProjectLogo(name)) },
			Config:           config(projectIconAttribute("mountains", "#5e2ea2")),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionUpdate),
			Check:            checkProjectIcon(octoClient, "mountains", "#5e2ea2"),
		},
		resource.TestStep{
			ResourceName:      projectSettingsPrefix,
			ImportState:       true,
			ImportStateVerify: true,
		},
		// Leaving the icon out keeps it
		resource.TestStep{
			Config:           config(""),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionNoop),
			Check:            checkProjectIcon(octoClient, "mountains", "#5e2ea2"),
		},
	)
}

// Without an icon in the configuration, whatever logo the project has in Octopus must survive. This includes
// one that was chosen after the plan was made, when the plan still names the previous icon.
func TestAccProjectLogoThatIsNotConfiguredIsKept(t *testing.T) {
	t.Parallel()
	TestAccPreCheck(t)
	name := projectSettingsName()
	config := func(description string) string {
		return projectSettingsConfig(name, fmt.Sprintf("description = %q", description))
	}

	runProjectSettingsTest(t,
		resource.TestStep{Config: config("one"), Check: checkProjectIcon(octoClient, "rocket", "#1A77CA")},
		// With Required attributes in the icon, this plan was never empty
		resource.TestStep{Config: config("one"), ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionNoop)},
		resource.TestStep{
			PreConfig:        func() { require.NoError(t, setIconInOctopus(name, "bolt", "#010203")) },
			Config:           config("one"),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionNoop),
			Check:            checkProjectIcon(octoClient, "bolt", "#010203"),
		},
		resource.TestStep{
			Config: config("two"),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				return uploadProjectLogo(name)
			})),
			Check: checkHeldProjectIcon(octoClient, "", ""),
		},
		resource.TestStep{Config: config("three"), Check: checkProjectIcon(octoClient, "", "")},
		resource.TestStep{Config: config("three"), ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionNoop)},
	)
}

func TestAccProjectIconThatIsRefused(t *testing.T) {
	t.Parallel()
	TestAccPreCheck(t)
	name := projectSettingsName()
	config := func(body string) string { return projectSettingsConfig(name, body) }

	steps := []resource.TestStep{
		{Config: config(projectIconAttribute("no-such-icon", "#5E2EA2")), ExpectError: regexp.MustCompile(`icon with ID\s+'no-such-icon' does\s+not\s+exist`)},
		{
			// The project was created before its icon was refused, so it must have stayed in the state
			Config:           config(projectIconAttribute("rocket", "#5E2EA2")),
			ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionReplace),
			Check:            checkProjectIcon(octoClient, "rocket", "#5E2EA2"),
		},
	}
	for _, refused := range []struct{ body, message string }{
		{`icon = {}`, `Incomplete project icon`},
		{`icon = { id = "rocket" }`, `color is\s+not\s+set`},
		{`icon = { color = "#5E2EA2" }`, `id is\s+not\s+set`},
		{projectIconAttribute("", "#5E2EA2"), `at\s+least 1`},
		{projectIconAttribute("rocket", ""), `six\s+hexadecimal`},
		{projectIconAttribute("rocket", "#5E2"), `six\s+hexadecimal`},
		{projectIconAttribute("rocket", "#5E2EA2\n"), `six\s+hexadecimal`},
		{projectIconAttribute("Rocket", "#5E2EA2") + "description = \"changed\"", `icon with ID\s+'Rocket' does\s+not\s+exist`},
	} {
		steps = append(steps, resource.TestStep{Config: config(refused.body), ExpectError: regexp.MustCompile(refused.message)})
	}
	steps = append(steps, resource.TestStep{
		// Nothing else was changed by the refused update
		Config:           config(projectIconAttribute("rocket", "#5E2EA2")),
		ConfigPlanChecks: expectProjectAction(plancheck.ResourceActionNoop),
		Check:            checkProjectIcon(octoClient, "rocket", "#5E2EA2"),
	})
	runProjectSettingsTest(t, steps...)
}

func TestAccProjectIconThatIsKnownAfterApply(t *testing.T) {
	t.Parallel()
	TestAccPreCheck(t)
	name := projectSettingsName()
	config := func(input string) string {
		return fmt.Sprintf("resource \"terraform_data\" \"icon\" {\n  input = %s\n}\n", input) +
			projectSettingsConfig(name, "icon = terraform_data.icon.output.icon")
	}

	runProjectSettingsTest(t,
		resource.TestStep{Config: config(`{ icon = { id = "rocket", color = "#111111" } }`), Check: checkProjectIcon(octoClient, "rocket", "#111111")},
		resource.TestStep{Config: config(`{ icon = { id = "bolt", color = "#222222" } }`), Check: checkProjectIcon(octoClient, "bolt", "#222222")},
		resource.TestStep{Config: config(`{ icon = null }`), Check: checkProjectIcon(octoClient, "bolt", "#222222")},
	)
}

// The icon of a version controlled project stays in the database, so changing it must not write to the repository.
func TestAccProjectCaCIcon(t *testing.T) {
	t.Parallel()
	server := newLocalGitServer(t)
	TestAccPreCheck(t)
	name := projectSettingsName()
	server.createRepository(name)
	var commits string

	runProjectSettingsTest(t,
		resource.TestStep{
			Config: projectSettingsConfig(name, projectIconAttribute("rocket", "#5E2EA2")+server.block(name, "main")),
			Check: resource.ComposeTestCheckFunc(
				checkProjectIcon(octoClient, "rocket", "#5E2EA2"),
				func(*terraform.State) error {
					commits = server.commitCount(name, "main")
					return nil
				},
			),
		},
		resource.TestStep{
			Config: projectSettingsConfig(name, projectIconAttribute("bolt", "#010203")+server.block(name, "main")),
			Check: resource.ComposeTestCheckFunc(
				checkProjectIcon(octoClient, "bolt", "#010203"),
				func(*terraform.State) error {
					if now := server.commitCount(name, "main"); now != commits {
						return fmt.Errorf("the repository went from %s to %s commits", commits, now)
					}
					return nil
				},
			),
		},
	)
}

func TestAccProjectIconInAnotherSpace(t *testing.T) {
	t.Parallel()
	TestAccPreCheck(t)
	space := NewTestSpace(t)
	config := func(icon string) string {
		return fmt.Sprintf(`
			resource "octopusdeploy_project" "test" {
			  space_id         = %[1]q
			  name             = "icon"
			  lifecycle_id     = %[2]q
			  project_group_id = %[3]q
			  %[4]s
			}

			data "octopusdeploy_projects" "test" {
			  space_id = %[1]q
			  ids      = [octopusdeploy_project.test.id]
			  take     = 1
			}`, space.ID, space.LifecycleID, space.ProjectGroupID, icon)
	}
	check := func(id, color string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			checkProjectIcon(space.Client, id, color),
			resource.TestCheckResourceAttr("data.octopusdeploy_projects.test", "projects.0.icon.id", id),
			resource.TestCheckResourceAttr("data.octopusdeploy_projects.test", "projects.0.icon.color", color),
		)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config(projectIconAttribute("rocket", "#5E2EA2")), Check: check("rocket", "#5E2EA2")},
			{Config: config(projectIconAttribute("bolt", "#010203")), Check: check("bolt", "#010203")},
		},
	})
}

// Writing an icon deletes an uploaded logo and adds an audit entry, so it is only done when it changes something.
func TestWriteProjectIconOnlyWhenItChanges(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, r.Method+" "+r.URL.Path+" "+string(body))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	held := &projectIcon{ID: "rocket", Color: "#111111"}
	write := func(configured types.Object, held *projectIcon) {
		require.NoError(t, writeProjectIcon(newTestClient(t, server), "Spaces-2", "Projects-1", configured, held))
	}

	write(types.ObjectNull(getProjectIconAttrTypes()), held)
	write(types.ObjectUnknown(getProjectIconAttrTypes()), held)
	write(flattenProjectIcon(held), held)
	require.Empty(t, requests)

	write(flattenProjectIcon(held), nil)
	require.Len(t, requests, 1)
	require.Contains(t, requests[0], "POST /api/Spaces-2/projects/Projects-1/logo/icon")
	require.Contains(t, requests[0], `"IconId":"rocket"`)
	require.Contains(t, requests[0], `"IconColor":"#111111"`)
}

func TestProjectDocumentReadsTheProjectAndItsIcon(t *testing.T) {
	const project = `{"Id": "Projects-1", "Name": "p", "LifecycleId": "Lifecycles-1", "ProjectGroupId": "ProjectGroups-1"%s}`
	for answer, want := range map[string]*projectIcon{
		``:               nil,
		`, "Icon": null`: nil,
		`, "Icon": {"Id": "rocket", "Color": "#111111"}`: {ID: "rocket", Color: "#111111"},
	} {
		var document projectDocument
		require.NoError(t, json.Unmarshal([]byte(fmt.Sprintf(project, answer)), &document))
		require.Equal(t, "Projects-1", document.GetID())
		require.Equal(t, "p", document.Name)
		require.Equal(t, want, document.Icon)
	}
}
