package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const (
	dockerFeedType   = "octopusdeploy_docker_container_registry"
	dockerFeedURI    = "feed_uri = \"https://registry.example.org\"\n"
	dockerFeedUser   = "username = \"u\"\npassword = \"s3cr3tvalue\"\n"
	dockerFeedIgnore = "lifecycle {\n ignore_changes = [password]\n}\n"
)

func dockerFeedHCL(name, body string) string {
	return fmt.Sprintf("resource %q \"test\" {\n name = %q\n %s\n}\n", dockerFeedType, name, body)
}

// dockerFeedHolds checks what Octopus holds, because the state can't tell.
func dockerFeedHolds(t *testing.T, id *string, username string, hasPassword bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		document := feedDocument(t, *id, nil)
		password, _ := document["Password"].(map[string]any)
		held, _ := document["Username"].(string)
		if held != username || password["HasValue"] != hasPassword {
			return fmt.Errorf("Octopus holds the username %q and the password %v", held, password)
		}
		return nil
	}
}

func addDockerFeed(t *testing.T, name, username string, password *core.SensitiveValue) string {
	t.Helper()
	feed := feeds.NewFeedResource(name, feeds.FeedTypeDocker)
	feed.FeedURI, feed.Username, feed.Password = "https://registry.example.org", username, password
	feed.DownloadAttempts, feed.DownloadRetryBackoffSeconds = 5, 10
	created, err := newclient.Add[feeds.FeedResource](octoClient, azureContainerRegistryFeedTemplate, octoClient.GetSpaceID(), feed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
	return created.GetID()
}

func dockerFeedImport(name, body, id string) resource.TestStep {
	return resource.TestStep{Config: dockerFeedHCL(name, body), ResourceName: dockerFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true}
}

// The plan had no changes, so the feed stayed without a password.
func TestAccDockerFeedRemovedPasswordIsPlannedAgain(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	config := dockerFeedHCL(name, dockerFeedURI+dockerFeedUser)
	feedTest(t, name,
		resource.TestStep{Config: config, Check: feedStringID(dockerFeedType, &id)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["Password"] = map[string]any{"HasValue": false} })
			},
			Config: config, ConfigPlanChecks: feedAction(dockerFeedType, plancheck.ResourceActionUpdate), Check: dockerFeedHolds(t, &id, "u", true),
		},
		// Removing the credentials from the configuration still removes them in Octopus.
		resource.TestStep{Config: dockerFeedHCL(name, dockerFeedURI), Check: dockerFeedHolds(t, &id, "", false)},
	)
}

// The first change after an import removed the password in Octopus, and the plan did not show that.
func TestAccDockerFeedKeepsAPasswordItDoesNotKnow(t *testing.T) {
	t.Parallel()
	refused := regexp.MustCompile(`password\s+that\s+the\s+plan\s+does\s+not\s+name`)
	moved := "resource \"terraform_data\" \"uri\" {\n input = \"https://other.example.org\"\n}\n"
	for label, credentials := range map[string]string{
		"ignored":   dockerFeedUser + dockerFeedIgnore,
		"not named": "username = \"u\"\n",
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
			id := addDockerFeed(t, name, "u", core.NewSensitiveValue("p"))
			feedTest(t, name,
				dockerFeedImport(name, dockerFeedURI+credentials, id),
				resource.TestStep{Config: dockerFeedHCL(name+"2", dockerFeedURI+credentials), Check: dockerFeedHolds(t, &id, "u", true)},
				// Octopus would send the password to another server, or use it for another user.
				resource.TestStep{Config: dockerFeedHCL(name, "feed_uri = \"https://other.example.org\"\n"+credentials), ExpectError: refused},
				resource.TestStep{Config: dockerFeedHCL(name, dockerFeedURI+"registry_path = \"other.example.org\"\n"+credentials), ExpectError: refused},
				resource.TestStep{Config: dockerFeedHCL(name, dockerFeedURI+strings.Replace(credentials, `"u"`, `"other"`, 1)), ExpectError: refused},
				resource.TestStep{Config: moved + dockerFeedHCL(name, "feed_uri = terraform_data.uri.output\n"+credentials), ExpectError: refused},
				// This is the same server.
				resource.TestStep{Config: dockerFeedHCL(name, dockerFeedURI+"registry_path = \"registry.example.org\"\n"+credentials), Check: dockerFeedHolds(t, &id, "u", true)},
				// A password in the configuration makes the change possible.
				resource.TestStep{Config: dockerFeedHCL(name, "feed_uri = \"https://other.example.org\"\n"+dockerFeedUser), Check: dockerFeedHolds(t, &id, "u", true)},
			)
		})
	}
}

// There is no password to protect, so the feed can move.
func TestAccDockerFeedWithoutAPasswordCanMove(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	feedTest(t, name,
		resource.TestStep{Config: dockerFeedHCL(name, dockerFeedURI+`username = "u"`), Check: feedStringID(dockerFeedType, &id)},
		resource.TestStep{Config: dockerFeedHCL(name, "feed_uri = \"https://other.example.org\"\nusername = \"other\""), Check: dockerFeedHolds(t, &id, "other", false)},
	)
}

// A destroy starts with a normal plan, so refusing the change while planning would block it.
func TestAccDockerFeedCanBeDestroyedWithARefusedChange(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addDockerFeed(t, name, "u", core.NewSensitiveValue("p"))
	step := dockerFeedImport(name, "feed_uri = \"https://other.example.org\"\n"+dockerFeedUser+dockerFeedIgnore, id)
	feedTest(t, name, step, resource.TestStep{Config: step.Config, Destroy: true})
}

// Octopus stores the white space, and the registry refuses that username. Feeds the old version created are corrected.
func TestAccDockerFeedTrimsTheUsername(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	config := dockerFeedHCL(name, dockerFeedURI+strings.Replace(dockerFeedUser, `"u"`, `" u "`, 1))
	pad := func(username string) func() {
		return func() {
			feedDocument(t, id, func(document map[string]any) { document["Username"] = username })
		}
	}
	corrected := func(username string) resource.TestStep {
		return resource.TestStep{PreConfig: pad(username), Config: config, ConfigPlanChecks: feedAction(dockerFeedType, plancheck.ResourceActionUpdate), Check: dockerFeedHolds(t, &id, "u", true)}
	}
	feedTest(t, name,
		resource.TestStep{Config: config, Check: resource.ComposeTestCheckFunc(feedStringID(dockerFeedType, &id), dockerFeedHolds(t, &id, "u", true))},
		corrected(" u "),
		corrected("u  "),
	)
}

// Octopus uses the white space, and the plan did not show it.
func TestAccDockerFeedShowsWhiteSpaceAddedInOctopus(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	config := dockerFeedHCL(name, dockerFeedURI+`registry_path = "example.org"`)
	feedTest(t, name,
		resource.TestStep{Config: config, Check: feedStringID(dockerFeedType, &id)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["RegistryPath"] = " example.org" })
			},
			Config: config, ConfigPlanChecks: feedAction(dockerFeedType, plancheck.ResourceActionUpdate),
		},
	)
}

// Each of these was stored although it can't work, or failed after the feed was created.
func TestAccDockerFeedRefusesWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var steps []resource.TestStep
	for body, message := range map[string]string{
		"feed_uri = \"/etc/passwd\"":                                            `Invalid\s+URL`,
		dockerFeedURI + `package_acquisition_location_options=["Server"]`:       `Invalid\s+package\s+acquisition\s+locations`,
		dockerFeedURI + "username = \" \"\npassword = \" \"":                    `must\s+not\s+be\s+blank`,
		dockerFeedURI + `registry_path = " "`:                                   `must\s+not\s+be\s+only\s+white\s+space`,
		dockerFeedURI + "username = \"u\"\npassword = \"2024-01-01T00:00:00Z\"": `looks\s+like\s+a\s+date`,
	} {
		steps = append(steps, resource.TestStep{Config: dockerFeedHCL(name, body), PlanOnly: true, ExpectError: regexp.MustCompile(message)})
	}
	feedTest(t, name, append(steps,
		// The password is only known during the apply.
		resource.TestStep{
			Config:      "resource \"terraform_data\" \"password\" {\n input = \"2024-01-01T00:00:00Z\"\n}\n" + dockerFeedHCL(name, dockerFeedURI+"username = \"u\"\npassword = terraform_data.password.output"),
			ExpectError: regexp.MustCompile(`looks\s+like\s+a\s+date`),
		},
		resource.TestStep{Config: dockerFeedHCL(name, dockerFeedURI+dockerFeedUser)},
	)...)
}

func TestDockerFeedCombinations(t *testing.T) {
	ctx := context.Background()
	schema := schemas.DockerContainerRegistryFeedSchema{}.GetResourceSchema()
	null, unknown, value := types.StringNull(), types.StringUnknown(), types.StringValue("s3cr3tvalue")
	uri := func(address string) types.String { return types.StringValue(address) }
	host := uri("https://registry.example.org")
	v1, v2, registry := types.StringValue("v1"), types.StringValue("v2"), types.StringValue("registry.example.org")

	for label, test := range map[string]struct {
		uri, username, password, registry, version types.String
		warnings                                   int
	}{
		"anonymous":                        {host, null, null, null, null, 0},
		"user":                             {host, value, value, null, null, 0},
		"no password":                      {host, value, null, null, null, 1},
		"no username":                      {host, null, value, null, null, 1},
		"unknown username":                 {host, unknown, null, null, null, 0},
		"unknown password":                 {host, value, unknown, null, null, 0},
		"slash":                            {uri("https://registry.example.org/"), null, null, null, null, 0},
		"version":                          {uri("https://registry.example.org/v2/"), null, null, null, null, 1},
		"version and a registry":           {uri("https://registry.example.org/v2"), null, null, registry, null, 0},
		"version, registry and API":        {uri("https://registry.example.org/v2"), null, null, registry, v2, 0},
		"another version":                  {uri("https://registry.example.org/v2"), null, null, registry, v1, 1},
		"path":                             {uri("https://example.org/artifactory/api/docker/a"), null, null, null, null, 1},
		"path and a registry":              {uri("https://example.org/artifactory/api/docker/a"), null, null, registry, null, 0},
		"path and an empty registry":       {uri("https://example.org/artifactory/api/docker/a"), null, null, types.StringValue(""), null, 1},
		"path and an unknown registry":     {uri("https://example.org/artifactory/api/docker/a"), null, null, unknown, null, 0},
		"Docker Hub ignores the path":      {uri("https://index.docker.io/v1/"), null, null, null, v2, 0},
		"an address with an error already": {uri("/etc/passwd"), null, null, null, null, 0},
		"unknown address":                  {unknown, null, null, null, null, 0},
	} {
		t.Run(label, func(t *testing.T) {
			state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
			for name, attribute := range map[string]types.String{
				"feed_uri": test.uri, "username": test.username, "password": test.password, "registry_path": test.registry, "api_version": test.version,
			} {
				require.Empty(t, state.SetAttribute(ctx, path.Root(name), attribute))
			}
			var resp frameworkresource.ValidateConfigResponse
			(&dockerContainerRegistryFeedTypeResource{}).ValidateConfig(ctx, frameworkresource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schema, Raw: state.Raw}}, &resp)
			require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			require.Equal(t, test.warnings, resp.Diagnostics.WarningsCount(), resp.Diagnostics)
		})
	}
}

func TestDockerFeedValues(t *testing.T) {
	attributes := schemas.DockerContainerRegistryFeedSchema{}.GetResourceSchema().Attributes
	for _, test := range []struct {
		attribute, value string
		errors, warnings int
	}{
		{"feed_uri", "https://registry.example.org", 0, 0},
		{"feed_uri", " HTTP://localhost:5000/v2/ ", 0, 0},
		{"feed_uri", "", 1, 0},
		{"feed_uri", "registry.example.org", 1, 0},
		{"feed_uri", "javascript:alert(1)", 1, 0},
		{"feed_uri", "https://a:s3cr3tvalue@example.org", 1, 0},
		{"feed_uri", "https://example.org?a=b", 1, 0},
		{"api_version", "", 0, 0},
		{"api_version", "v2", 0, 0},
		{"api_version", "V2", 0, 1},
		{"api_version", " ", 1, 0},
		{"registry_path", "", 0, 0},
		{"registry_path", " ", 1, 0},
		{"registry_path", "2024-01-01T00:00:00Z", 1, 0},
		{"registry_path", "registry.example.org:5000/team", 0, 0},
		{"registry_path", "REGISTRY.example.org/team", 0, 0},
		{"registry_path", "registry.example.org/Team", 0, 1},
		{"registry_path", "library/hello-world", 0, 1},
		{"registry_path", "https://registry.example.org", 0, 1},
		{"registry_path", "registry.example.org/", 0, 1},
		{"registry_path", "httpd.example.org", 0, 1},
		{"registry_path", "https://httpd.example.org", 0, 0},
		{"username", "$oauthtoken", 0, 0},
		{"username", "robot$project+name", 0, 0},
		{"username", " u ", 0, 0},
		{"username", " ", 1, 0},
		{"username", "a s3cr3tvalue", 0, 1},
		{"username", "a:s3cr3tvalue", 0, 1},
		{"username", "a&s3cr3tvalue", 0, 1},
		{"username", "üs3cr3tvalue", 0, 1},
		{"username", "2024-01-01T00:00:00Z", 1, 1},
		{"password", "a b*c&d", 0, 0},
		{"password", " ", 1, 0},
		{"password", "s3cr3tvalue\n", 0, 1},
		{"password", "a  s3cr3tvalue", 0, 1},
		{"password", "a\ts3cr3tvalue", 0, 1},
		{"password", "üs3cr3tvalue", 0, 1},
		{"password", "2024-01-01T00:00:00Z", 1, 0},
	} {
		resp := validator.StringResponse{}
		request := validator.StringRequest{Path: path.Root(test.attribute), ConfigValue: types.StringValue(test.value)}
		for _, v := range attributes[test.attribute].(resourceSchema.StringAttribute).Validators {
			v.ValidateString(context.Background(), request, &resp)
		}
		require.Equal(t, [2]int{test.errors, test.warnings}, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, "%s %q: %v", test.attribute, test.value, resp.Diagnostics)
		for _, diagnostic := range resp.Diagnostics {
			require.NotContains(t, diagnostic.Detail(), "s3cr3tvalue")
			if test.attribute == "password" && test.value == "2024-01-01T00:00:00Z" {
				require.NotContains(t, diagnostic.Detail(), test.value)
			}
		}
	}
}

func TestDockerFeedPasswordMove(t *testing.T) {
	null, unknown := types.StringNull(), types.StringUnknown()
	type model = schemas.DockerContainerRegistryFeedTypeResourceModel
	state := model{FeedUri: types.StringValue("https://a.example.org/x"), RegistryPath: types.StringValue("pull.example.org"), Username: types.StringValue("u"), Password: null}

	for label, test := range map[string]struct {
		change func(plan, state *model)
		moved  string
	}{
		"nothing":          {func(plan, _ *model) {}, ""},
		"another path":     {func(plan, _ *model) { plan.FeedUri = types.StringValue("https://A.example.org/y") }, ""},
		"another server":   {func(plan, _ *model) { plan.FeedUri = types.StringValue("https://b.example.org/x") }, "feed_uri"},
		"no encryption":    {func(plan, _ *model) { plan.FeedUri = types.StringValue("http://a.example.org/x") }, "feed_uri"},
		"another registry": {func(plan, _ *model) { plan.RegistryPath = types.StringValue("b.example.org") }, "registry_path"},
		"no registry":      {func(plan, _ *model) { plan.RegistryPath = null }, "registry_path"},
		"another user":     {func(plan, _ *model) { plan.Username = types.StringValue("v") }, "username"},
		"white space":      {func(plan, _ *model) { plan.Username = types.StringValue(" u ") }, ""},
		"no user":          {func(plan, _ *model) { plan.Username, plan.FeedUri = null, types.StringValue("https://b.example.org") }, ""},
		"unknown address":  {func(plan, _ *model) { plan.FeedUri = unknown }, ""},
		"password in plan": {func(plan, _ *model) {
			plan.Password, plan.FeedUri = types.StringValue("p"), types.StringValue("https://b.example.org")
		}, ""},
		"password in state": {func(plan, state *model) {
			state.Password, plan.FeedUri = types.StringValue("p"), types.StringValue("https://b.example.org")
		}, ""},
	} {
		plan, state := state, state
		test.change(&plan, &state)
		require.Equal(t, test.moved, dockerContainerRegistryPasswordMove(&plan, &state), label)
	}
}
