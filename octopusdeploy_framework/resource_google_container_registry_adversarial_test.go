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
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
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
	gcrFeedType = "octopusdeploy_google_container_registry"
	gcrURI      = "feed_uri = \"https://example.gcr.io\"\n"
	gcrUser     = "username = \"u\"\npassword = \"s3cr3tvalue\"\n"
	gcrOidc     = "oidc_authentication = {\n audience = \"//iam.googleapis.com/projects/example/locations/global/workloadIdentityPools/octopus/providers/octopus\"\n}\n"
)

func gcrFeedHCL(name, body string) string {
	return fmt.Sprintf("resource %q \"test\" {\n name = %q\n %s\n}\n", gcrFeedType, name, body)
}

// gcrFeedHolds checks what Octopus holds, because the state can't tell.
func gcrFeedHolds(t *testing.T, id *string, username string, hasPassword bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		document := feedDocument(t, *id, nil)
		password, _ := document["Password"].(map[string]any)
		if document["Username"] != username || password["HasValue"] != hasPassword {
			return fmt.Errorf("Octopus holds the username %q and the password %v", document["Username"], password)
		}
		return nil
	}
}

func addGcrFeed(t *testing.T, name, username string, password *core.SensitiveValue) string {
	t.Helper()
	feed := feeds.NewFeedResource(name, feeds.FeedTypeGoogleContainerRegistry)
	feed.FeedURI, feed.Username, feed.Password = "https://example.gcr.io", username, password
	feed.DownloadAttempts, feed.DownloadRetryBackoffSeconds = 5, 10
	created, err := newclient.Add[feeds.FeedResource](octoClient, googleContainerRegistryFeedTemplate, octoClient.GetSpaceID(), feed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
	return created.GetID()
}

func gcrImport(name, body, id string) resource.TestStep {
	return resource.TestStep{Config: gcrFeedHCL(name, body), ResourceName: gcrFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true}
}

// The client's typed conversion refused a feed whose credentials do not pair a username with a password, so every
// plan, import and destroy of one failed, and a create with an OIDC block and a password left the feed in Octopus
// without it being in the state.
func TestAccGcrFeedReadsCredentialsThatDoNotPair(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addGcrFeed(t, name, "", core.NewSensitiveValue("p"))
	feedTest(t, name,
		gcrImport(name, gcrURI+gcrUser, id),
		resource.TestStep{Config: gcrFeedHCL(name, gcrURI+gcrUser), Check: gcrFeedHolds(t, &id, "u", true)},
	)

	name = acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id = addGcrFeed(t, name, "u", nil)
	feedTest(t, name,
		gcrImport(name, gcrURI+gcrUser, id),
		resource.TestStep{Config: gcrFeedHCL(name, gcrURI+gcrUser), Check: gcrFeedHolds(t, &id, "u", true)},
	)
}

// The refresh failed when the password was removed in Octopus, so nothing could be planned, applied, destroyed or imported.
func TestAccGcrFeedRemovedPasswordIsPlannedAgain(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	config := gcrFeedHCL(name, gcrURI+gcrUser)
	remove := func() {
		feedDocument(t, id, func(document map[string]any) { document["Password"] = map[string]any{"HasValue": false} })
	}
	feedTest(t, name,
		resource.TestStep{Config: config, Check: feedStringID(gcrFeedType, &id)},
		resource.TestStep{PreConfig: remove, Config: config, ConfigPlanChecks: feedAction(gcrFeedType, plancheck.ResourceActionUpdate), Check: gcrFeedHolds(t, &id, "u", true)},
		// The destroy at the end of the test has to work without the password.
		resource.TestStep{Config: config, Check: func(*terraform.State) error { remove(); return nil }, ExpectNonEmptyPlan: true},
	)
}

// The plan of an imported feed has no password when the configuration ignores changes to it, and the update used the
// one Octopus holds with the new username or address.
func TestAccGcrFeedKeepsAPasswordItDoesNotKnow(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addGcrFeed(t, name, "u", core.NewSensitiveValue("p"))
	ignore := "lifecycle {\n ignore_changes = [password]\n}\n"
	refused := regexp.MustCompile(`password\s+that\s+the\s+plan\s+does\s+not\s+name`)
	moved := "resource \"terraform_data\" \"uri\" {\n input = \"https://other.example.org\"\n}\n"

	feedTest(t, name,
		gcrImport(name, gcrURI+gcrUser+ignore, id),
		resource.TestStep{Config: gcrFeedHCL(name+"2", gcrURI+gcrUser+ignore), Check: gcrFeedHolds(t, &id, "u", true)},
		// Octopus would send the password to another server, or use it for another user.
		resource.TestStep{Config: gcrFeedHCL(name, strings.Replace(gcrURI, "example.gcr.io", "other.example.org", 1)+gcrUser+ignore), ExpectError: refused},
		resource.TestStep{Config: gcrFeedHCL(name, gcrURI+gcrUser+"registry_path = \"other.example.org\"\n"+ignore), ExpectError: refused},
		resource.TestStep{Config: gcrFeedHCL(name, gcrURI+strings.Replace(gcrUser, `"u"`, `"other"`, 1)+ignore), ExpectError: refused},
		resource.TestStep{Config: moved + gcrFeedHCL(name, "feed_uri = terraform_data.uri.output\n"+gcrUser+ignore), ExpectError: refused},
		// This is the same server. The refused change above must not block a destroy, which is the last step of a test.
		resource.TestStep{Config: gcrFeedHCL(name, gcrURI+gcrUser+"registry_path = \"example.gcr.io\"\n"+ignore), Check: gcrFeedHolds(t, &id, "u", true)},
	)
}

// A destroy starts with a normal plan, so refusing the change while planning would block it.
func TestAccGcrFeedCanBeDestroyedWithARefusedChange(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addGcrFeed(t, name, "u", core.NewSensitiveValue("p"))
	config := gcrFeedHCL(name, "feed_uri = \"https://other.example.org\"\n"+gcrUser+"lifecycle {\n ignore_changes = [password]\n}\n")
	step := gcrImport(name, "", id)
	step.Config = config
	feedTest(t, name, step, resource.TestStep{Config: config, Destroy: true})
}

// A create stores the username as it is sent, and the old version of the provider sent the white space. The registry
// refuses such a username, and an update trims it, so a feed that holds one is corrected.
func TestAccGcrFeedTrimsTheUsername(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	config := gcrFeedHCL(name, gcrURI+strings.Replace(gcrUser, `"u"`, `" u "`, 1))
	feedTest(t, name, resource.TestStep{Config: config, Check: resource.ComposeTestCheckFunc(feedStringID(gcrFeedType, &id), gcrFeedHolds(t, &id, "u", true))})

	name = acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config = gcrFeedHCL(name, gcrURI+strings.Replace(gcrUser, `"u"`, `" u "`, 1))
	id = addGcrFeed(t, name, " u ", core.NewSensitiveValue("p"))
	feedTest(t, name,
		gcrImport(name, gcrURI+gcrUser, id),
		resource.TestStep{Config: config, ConfigPlanChecks: feedAction(gcrFeedType, plancheck.ResourceActionUpdate), Check: gcrFeedHolds(t, &id, "u", true)},
	)
}

// None of these changes appeared in a plan.
func TestAccGcrFeedShowsWhatChangedInOctopus(t *testing.T) {
	t.Parallel()
	for label, test := range map[string]struct {
		body   string
		change func(map[string]any)
	}{
		"white space of the registry": {gcrURI + `registry_path = "example.org"`, func(document map[string]any) { document["RegistryPath"] = " example.org" }},
		"the audience": {gcrURI + gcrOidc, func(document map[string]any) {
			document["OidcAuthentication"].(map[string]any)["Audience"] = "//iam.googleapis.com/projects/other"
		}},
	} {
		t.Run(label, func(t *testing.T) {
			name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
			var id string
			config := gcrFeedHCL(name, test.body)
			feedTest(t, name,
				resource.TestStep{Config: config, Check: feedStringID(gcrFeedType, &id)},
				resource.TestStep{PreConfig: func() { feedDocument(t, id, test.change) }, Config: config, ConfigPlanChecks: feedAction(gcrFeedType, plancheck.ResourceActionUpdate)},
			)
		})
	}
}

// Each of these was stored although it can't work, failed after the feed was created, or was only refused by the apply.
func TestAccGcrFeedRefusesWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var steps []resource.TestStep
	for body, message := range map[string]string{
		gcrURI + `username = "u"`:                                              `password\s+is\s+required`,
		gcrURI + `password = "s"`:                                              `username\s+is\s+required`,
		gcrURI + `password = "s3cr3tvalue"` + "\n" + gcrOidc:                   `not\s+combined`,
		gcrURI + `oidc_authentication = { audience = "2024-01-01T00:00:00Z" }`: `audience\s+looks\s+like\s+a\s+date`,
		gcrURI + `oidc_authentication = { audience = "//iam.googleapis.com/projects/example"
subject_keys = ["2024-01-01T00:00:00Z"] }`: `subject\s+key\s+looks\s+like\s+a\s+date`,
	} {
		steps = append(steps, resource.TestStep{Config: gcrFeedHCL(name, body), PlanOnly: true, ExpectError: regexp.MustCompile(message)})
	}
	// The password is only known during the apply.
	steps = append(steps,
		resource.TestStep{
			Config:      "resource \"terraform_data\" \"password\" {\n input = null\n}\n" + gcrFeedHCL(name, gcrURI+"username = \"u\"\npassword = terraform_data.password.output"),
			ExpectError: regexp.MustCompile(`password\s+is\s+required`),
		},
		resource.TestStep{Config: gcrFeedHCL(name, gcrURI+gcrUser)},
	)
	feedTest(t, name, steps...)
}

func TestGcrFeedCredentialDiagnostics(t *testing.T) {
	ctx := context.Background()
	schema := schemas.GoogleContainerRegistryFeedSchema{}.GetResourceSchema()
	oidcType := schema.Attributes["oidc_authentication"].GetType().(types.ObjectType)
	oidc := func(audience types.String, subjectKeys []attr.Value) types.Object {
		return types.ObjectValueMust(oidcType.AttrTypes, map[string]attr.Value{
			"audience":     audience,
			"subject_keys": types.ListValueMust(types.StringType, subjectKeys),
		})
	}
	null, unknown, value := types.StringNull(), types.StringUnknown(), types.StringValue("s3cr3tvalue")
	noOidc, unknownOidc := types.ObjectNull(oidcType.AttrTypes), types.ObjectUnknown(oidcType.AttrTypes)
	uri := "https://example.gcr.io"

	for label, test := range map[string]struct {
		uri                string
		username, password types.String
		oidc               types.Object
		errors, warnings   int
	}{
		"user":                          {uri, value, value, noOidc, 0, 0},
		"OIDC":                          {uri, null, null, oidc(value, []attr.Value{types.StringValue("feed")}), 0, 0},
		"OIDC and a password":           {uri, null, value, oidc(value, nil), 1, 0},
		"OIDC without an audience":      {uri, null, null, oidc(null, nil), 0, 1},
		"OIDC with an unknown audience": {uri, null, null, oidc(unknown, nil), 0, 0},
		"date audience":                 {uri, null, null, oidc(types.StringValue("2024-01-01T00:00:00Z"), nil), 1, 0},
		"date subject key":              {uri, null, null, oidc(value, []attr.Value{types.StringValue("2024-01-01T00:00:00Z")}), 1, 0},
		"invalid subject key":           {uri, null, null, oidc(value, []attr.Value{types.StringValue("target")}), 0, 1},
		"nothing":                       {uri, null, null, noOidc, 0, 1},
		"no password":                   {uri, value, null, noOidc, 1, 0},
		"no username":                   {uri, null, value, noOidc, 1, 0},
		"unknown username":              {uri, unknown, null, noOidc, 0, 0},
		"unknown password":              {uri, value, unknown, noOidc, 0, 0},
		"unknown password, no user":     {uri, null, unknown, noOidc, 0, 0},
		"unknown OIDC":                  {uri, null, null, unknownOidc, 0, 0},
		"URL with a path":               {"https://example.org/feed", value, value, noOidc, 0, 1},
		"URL with a version path":       {"https://example.org/v2", value, value, noOidc, 0, 1},
	} {
		t.Run(label, func(t *testing.T) {
			state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
			require.Empty(t, state.SetAttribute(ctx, path.Root("feed_uri"), test.uri))
			require.Empty(t, state.SetAttribute(ctx, path.Root("username"), test.username))
			require.Empty(t, state.SetAttribute(ctx, path.Root("password"), test.password))
			require.Empty(t, state.SetAttribute(ctx, path.Root("oidc_authentication"), test.oidc))

			var resp frameworkresource.ValidateConfigResponse
			(&googleContainerRegistryFeedTypeResource{}).ValidateConfig(ctx, frameworkresource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schema, Raw: state.Raw}}, &resp)
			require.Equal(t, [2]int{test.errors, test.warnings}, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, resp.Diagnostics)
		})
	}
}

func TestGcrFeedPasswordMove(t *testing.T) {
	base := func() *schemas.GoogleContainerRegistryFeedTypeResourceModel {
		return &schemas.GoogleContainerRegistryFeedTypeResourceModel{
			ResourceModel: schemas.ResourceModel{ID: types.StringValue("Feeds-1")},
			SpaceID:       types.StringValue("Spaces-1"),
			FeedUri:       types.StringValue("https://example.gcr.io"),
			Username:      types.StringValue("u"),
			Password:      types.StringNull(),
			RegistryPath:  types.StringNull(),
		}
	}

	plan, state := base(), base()
	require.Equal(t, "", googleContainerRegistryPasswordMove(plan, state))

	plan.Username = types.StringValue("other")
	require.Equal(t, "username", googleContainerRegistryPasswordMove(plan, state))
	plan.Username = types.StringValue("u")

	plan.FeedUri = types.StringValue("https://other.example.org")
	require.Equal(t, "feed_uri", googleContainerRegistryPasswordMove(plan, state))
	plan.FeedUri = types.StringValue("https://example.gcr.io")

	plan.RegistryPath = types.StringValue("example.org")
	require.Equal(t, "registry_path", googleContainerRegistryPasswordMove(plan, state))
	plan.RegistryPath = types.StringNull()

	// A port difference is the same server.
	plan.FeedUri = types.StringValue("https://example.gcr.io:443")
	require.Equal(t, "", googleContainerRegistryPasswordMove(plan, state))
	plan.FeedUri = types.StringValue("https://example.gcr.io")

	// The plan names the password, or the state does, or there is no username to move it with.
	plan.Password = types.StringValue("s3cr3tvalue")
	plan.Username = types.StringValue("other")
	require.Equal(t, "", googleContainerRegistryPasswordMove(plan, state))
	plan.Password = types.StringNull()

	state.Password = types.StringValue("p")
	require.Equal(t, "", googleContainerRegistryPasswordMove(plan, state))
	state.Password = types.StringNull()

	plan.Username = types.StringNull()
	require.Equal(t, "", googleContainerRegistryPasswordMove(plan, state))
	plan.Username = types.StringValue("u")

	// An unknown address is checked again by the update.
	plan.FeedUri = types.StringUnknown()
	plan.Username = types.StringValue("other")
	require.Equal(t, "username", googleContainerRegistryPasswordMove(plan, state))
	plan.Username = types.StringValue("u")
	require.Equal(t, "", googleContainerRegistryPasswordMove(plan, state))
}
