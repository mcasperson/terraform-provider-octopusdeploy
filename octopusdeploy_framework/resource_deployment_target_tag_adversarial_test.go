package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	acc "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const targetTagAddress = "octopusdeploy_deployment_target_tag.test"

func targetTagHCL(resourceID, tag, extra string) string {
	return fmt.Sprintf("resource \"octopusdeploy_deployment_target_tag\" %q {\n tag = %q\n %s\n}\n", resourceID, tag, extra)
}

func targetTagTest(t *testing.T, steps ...acc.TestStep) {
	acc.Test(t, acc.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func targetTagAction(action plancheck.ResourceActionType) acc.ConfigPlanChecks {
	return acc.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(targetTagAddress, action)}}
}

// Octopus stores a tag that is not ASCII and then answers 500. The apply failed, the tag stayed, and every later apply
// failed because the tag existed.
func TestAccDeploymentTargetTagThatIsNotAscii(t *testing.T) {
	parallelExclusive(t, "deployment_target_tag")
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	for _, tag := range []string{name + " Straße", name + " 日本 😀", name + strings.Repeat("é", 190)} {
		config := targetTagHCL("test", tag, "")
		acc.Test(t, acc.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			CheckDestroy:             testAccCheckDeploymentTargetTagAbsent(tag),
			Steps: []acc.TestStep{
				{Config: config, Check: acc.TestCheckResourceAttr(targetTagAddress, "tag", tag)},
				{Config: config, ConfigPlanChecks: targetTagAction(plancheck.ResourceActionNoop)},
				{ResourceName: targetTagAddress, ImportState: true, ImportStateId: tag, ImportStateVerify: true},
			},
		})
	}
}

// Octopus accepts a space ID in any case. The apply ended in an inconsistent result, and left the tag behind.
func TestAccDeploymentTargetTagInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	tag := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	lower, exact := targetTagHCL("test", tag, fmt.Sprintf("space_id = %q", strings.ToLower(space.ID))), targetTagHCL("test", tag, fmt.Sprintf("space_id = %q", space.ID))
	targetTagTest(t,
		acc.TestStep{Config: lower},
		acc.TestStep{Config: lower, ConfigPlanChecks: targetTagAction(plancheck.ResourceActionNoop)},
		acc.TestStep{
			Config:           exact,
			ConfigPlanChecks: targetTagAction(plancheck.ResourceActionUpdate),
			Check:            acc.TestCheckResourceAttr(targetTagAddress, "space_id", space.ID),
		},
		acc.TestStep{Config: targetTagHCL("test", tag, ""), ConfigPlanChecks: targetTagAction(plancheck.ResourceActionNoop)},
		acc.TestStep{ResourceName: targetTagAddress, ImportState: true, ImportStateId: space.ID + ":" + tag, ImportStateVerify: true},
		acc.TestStep{
			Config:           targetTagHCL("test", tag, fmt.Sprintf("space_id = %q", octoClient.GetSpaceID())),
			ConfigPlanChecks: targetTagAction(plancheck.ResourceActionReplace),
			Check: func(*terraform.State) error {
				if _, err := getDeploymentTargetTag(octoClient, space.ID, tag); err == nil {
					return fmt.Errorf("the tag is still in the old space")
				}
				return nil
			},
		},
	)
}

// Terraform does not order the create and the destroy, so the create found the old tag.
func TestAccDeploymentTargetTagRenamedResource(t *testing.T) {
	parallelExclusive(t, "deployment_target_tag")
	tag := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var steps []acc.TestStep
	for i := range 4 {
		steps = append(steps, acc.TestStep{Config: targetTagHCL(fmt.Sprintf("test%d", i), tag, ""), Check: testAccCheckDeploymentTargetTagExists(fmt.Sprintf("octopusdeploy_deployment_target_tag.test%d", i))})
	}
	targetTagTest(t, steps...)
}

func TestAccDeploymentTargetTagDeletedBeforeTheDestroy(t *testing.T) {
	parallelExclusive(t, "deployment_target_tag")
	tag := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := targetTagHCL("test", tag, "")
	targetTagTest(t,
		acc.TestStep{Config: config},
		acc.TestStep{
			Config:  config,
			Destroy: true,
			ConfigPlanChecks: acc.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return deleteDeploymentTargetTag(octoClient, octoClient.GetSpaceID(), tag)
			})}},
		},
	)
}

// "." and ".." are the address of another collection. They were imported as an empty tag that could not be destroyed.
func TestAccDeploymentTargetTagImportRefusesWhatOctopusCannotAddress(t *testing.T) {
	parallelExclusive(t, "deployment_target_tag")
	config := targetTagHCL("test", acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), "")
	steps := []acc.TestStep{{Config: config}}
	for _, id := range []string{".", "..", "a/b", octoClient.GetSpaceID() + ":."} {
		steps = append(steps, acc.TestStep{Config: config, ResourceName: targetTagAddress, ImportState: true, ImportStateId: id, ExpectError: regexp.MustCompile("Incorrect Import Identifier")})
	}
	targetTagTest(t, steps...)
}

// The warning of the provider says this. When it fails, Octopus uses these tags again, and the warning has to go.
func TestAccOctopusDoesNotUseDeploymentTargetTags(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	path := "/api/" + space.ID
	session := octoClient.HttpSession()
	_, err := createDeploymentTargetTag(octoClient, space.ID, "carried")
	require.NoError(t, err)

	names, err := newclient.Get[[]string](session, path+"/machineroles/all")
	require.NoError(t, err)
	require.NotContains(t, *names, "carried", "a tag that no target has is not offered")

	environment, err := newclient.Post[struct{ ID string }](session, path+"/environments", map[string]any{"Name": "Test"})
	require.NoError(t, err)
	target, err := newclient.Post[struct{ ID string }](session, path+"/machines", map[string]any{
		"Name": "Test", "EnvironmentIds": []string{environment.ID}, "Roles": []string{"carried"}, "Endpoint": map[string]any{"CommunicationStyle": "None"},
	})
	require.NoError(t, err)

	tags, err := listDeploymentTargetTags(octoClient, space.ID, []string{target.ID})
	require.NoError(t, err)
	require.Empty(t, tags)
	require.NoError(t, deleteDeploymentTargetTag(octoClient, space.ID, "carried"), "Octopus deletes the tag although a target has it")
}

func TestDeploymentTargetTagProblem(t *testing.T) {
	for _, tag := range []string{"web", " web ", "a%2Fb", "a?b#c", `a\b`, "...", "a.", "a\tb", "Straße", strings.Repeat("é", 200), strings.Repeat("😀", 100)} {
		require.Empty(t, schemas.DeploymentTargetTagProblem(tag), "%q", tag)
	}
	for _, tag := range []string{"", " ", "\u00a0", ".", "..", "a/b", "web\n", "a\x00b", "a\x7f", strings.Repeat("x", 201), strings.Repeat("😀", 101)} {
		require.NotEmpty(t, schemas.DeploymentTargetTagProblem(tag), "%q", tag)
	}
}

func TestDeploymentTargetTagRefusesASpaceThatIsNotAnID(t *testing.T) {
	t.Parallel()
	for _, spaceID := range []string{"", " ", "Default", "Spaces-1/../Spaces-2"} {
		acc.UnitTest(t, acc.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: []acc.TestStep{{
			Config: targetTagHCL("test", "web", fmt.Sprintf("space_id = %q", spaceID)), PlanOnly: true, ExpectError: regexp.MustCompile("must be the ID of a\\s+space"),
		}}})
	}
}

// targetTagServer keeps tags like Octopus does, for what a test cannot time on a real server.
type targetTagServer struct {
	sync.Mutex
	tags map[string]string
	// beforeCreate runs when the create request arrives
	beforeCreate func(tags map[string]string)
}

func (s *targetTagServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	answer := func(status int, body any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	if !strings.Contains(r.URL.Path, "deploymenttargettags") {
		answer(http.StatusOK, map[string]any{"Id": "Spaces-1", "Links": map[string]string{}})
		return
	}
	if r.Method == http.MethodPost {
		var request deploymentTargetTagRequest
		_ = json.NewDecoder(r.Body).Decode(&request)
		if s.beforeCreate != nil {
			s.beforeCreate(s.tags)
		}
		if _, exists := s.tags[strings.ToLower(request.Tag)]; exists {
			answer(http.StatusBadRequest, map[string]any{"ErrorMessage": "Violation of PRIMARY KEY constraint 'PK_DeploymentTargetTag'."})
			return
		}
		s.tags[strings.ToLower(request.Tag)] = request.Tag
		answer(http.StatusCreated, deploymentTargetTag{Tag: request.Tag, SpaceID: "Spaces-1"})
		return
	}
	if tag, exists := s.tags[strings.ToLower(r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])]; exists {
		answer(http.StatusOK, deploymentTargetTag{Tag: tag, SpaceID: "Spaces-1"})
		return
	}
	answer(http.StatusNotFound, map[string]any{"ErrorMessage": "not found"})
}

func (s *targetTagServer) resource(t *testing.T) *deploymentTargetTagResource {
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	octopus, err := client.NewClient(nil, address, "API-FAKE", "Spaces-1")
	require.NoError(t, err)
	return &deploymentTargetTagResource{Config: &Config{Client: octopus}}
}

// Another run can register the tag after the provider has looked for it. The message was the one of the database.
func TestDeploymentTargetTagRegisteredAtTheSameTime(t *testing.T) {
	server := &targetTagServer{tags: map[string]string{}, beforeCreate: func(tags map[string]string) { tags["web"] = "WEB" }}
	_, err := server.resource(t).registerTag(context.Background(), "Spaces-1", "web")
	require.ErrorContains(t, err, "import it as Spaces-1:WEB")
	require.NotContains(t, err.Error(), "PRIMARY KEY")
}

// The acceptance test for a renamed resource also passes when the destroy happens to come first.
func TestDeploymentTargetTagWaitsForTheRemovalOfTheOldTag(t *testing.T) {
	t.Parallel()
	server := &targetTagServer{tags: map[string]string{"web": "web"}}
	tagResource := server.resource(t)
	time.AfterFunc(200*time.Millisecond, func() {
		server.Lock()
		defer server.Unlock()
		delete(server.tags, "web")
	})
	tag, err := tagResource.registerTag(context.Background(), "Spaces-1", "web")
	require.NoError(t, err)
	require.Equal(t, "web", tag.Tag)
}

func TestDeploymentTargetTagPlanWarnings(t *testing.T) {
	server := &targetTagServer{tags: map[string]string{"web": "web", "taken": "Taken"}}
	tagResource := server.resource(t)
	schema := schemas.DeploymentTargetTagSchema{}.GetResourceSchema()
	object := schema.Type().TerraformType(context.Background())
	value := func(tag any) tftypes.Value {
		if tag == nil {
			return tftypes.NewValue(object, nil)
		}
		return tftypes.NewValue(object, map[string]tftypes.Value{
			"id": tftypes.NewValue(tftypes.String, tag), "tag": tftypes.NewValue(tftypes.String, tag), "space_id": tftypes.NewValue(tftypes.String, "Spaces-1"),
		})
	}
	for name, test := range map[string]struct {
		state, plan any
		warnings    int
	}{
		"new":                    {nil, "new", 1},
		"unchanged":              {"web", "web", 1},
		"destroy":                {"web", nil, 0},
		"exists":                 {nil, "taken", 2},
		"replaced by existing":   {"web", "taken", 2},
		"only the case changes":  {"web", "WEB", 1},
		"known during the apply": {nil, tftypes.UnknownValue, 1},
	} {
		t.Run(name, func(t *testing.T) {
			request := resource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: schema, Raw: value(test.plan)},
				Plan:   tfsdk.Plan{Schema: schema, Raw: value(test.plan)},
				State:  tfsdk.State{Schema: schema, Raw: value(test.state)},
			}
			response := resource.ModifyPlanResponse{Plan: request.Plan}
			tagResource.ModifyPlan(context.Background(), request, &response)
			require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)
			require.Equal(t, test.warnings, response.Diagnostics.WarningsCount(), "%v", response.Diagnostics)
		})
	}
}

func TestDeploymentTargetTagImportID(t *testing.T) {
	for id, want := range map[string][2]string{
		"web":              {"", "web"},
		"Spaces-2:web":     {"Spaces-2", "web"},
		"spaces-2:a:b":     {"spaces-2", "a:b"},
		"team:web":         {"", "team:web"},
		"Spaces-2 old:web": {"", "Spaces-2 old:web"},
	} {
		match := deploymentTargetTagImportID.FindStringSubmatch(id)
		require.Equal(t, want, [2]string{match[1], match[2]}, id)
	}
	require.Equal(t, types.StringValue("spaces-2"), keepIDCase(types.StringValue("spaces-2"), "Spaces-2"))
}

// Older versions of the provider stored an empty tag for an import of ".", which blocked every destroy.
func TestReadForgetsAnEmptyDeploymentTargetTag(t *testing.T) {
	ctx := context.Background()
	schema := schemas.DeploymentTargetTagSchema{}.GetResourceSchema()
	empty := tftypes.NewValue(tftypes.String, "")
	state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), map[string]tftypes.Value{"id": empty, "tag": empty, "space_id": empty})}
	response := resource.ReadResponse{State: state}
	(&targetTagServer{tags: map[string]string{"": ""}}).resource(t).Read(ctx, resource.ReadRequest{State: state}, &response)
	require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)
	require.True(t, response.State.Raw.IsNull())
}
