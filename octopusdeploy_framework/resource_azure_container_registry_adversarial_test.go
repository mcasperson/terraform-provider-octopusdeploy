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
	acrFeedType = "octopusdeploy_azure_container_registry"
	acrURI      = "feed_uri = \"https://example.azurecr.io\"\n"
	acrUser     = "username = \"u\"\npassword = \"s3cr3tvalue\"\n"
	acrOidc     = "oidc_authentication = {\n client_id = \"11111111-1111-1111-1111-111111111111\"\n tenant_id = \"22222222-2222-2222-2222-222222222222\"\n}\n"
)

func acrFeedHCL(name, body string) string {
	return fmt.Sprintf("resource %q \"test\" {\n name = %q\n %s\n}\n", acrFeedType, name, body)
}

// acrFeedHolds checks what Octopus holds, because the state can't tell.
func acrFeedHolds(t *testing.T, id *string, username string, hasPassword bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		document := feedDocument(t, *id, nil)
		password, _ := document["Password"].(map[string]any)
		if document["Username"] != username || password["HasValue"] != hasPassword {
			return fmt.Errorf("Octopus holds the username %q and the password %v", document["Username"], password)
		}
		return nil
	}
}

func addAcrFeed(t *testing.T, name, username string, password *core.SensitiveValue) string {
	t.Helper()
	feed := feeds.NewFeedResource(name, feeds.FeedTypeAzureContainerRegistry)
	feed.FeedURI, feed.Username, feed.Password = "https://example.azurecr.io", username, password
	feed.DownloadAttempts, feed.DownloadRetryBackoffSeconds = 5, 10
	created, err := newclient.Add[feeds.FeedResource](octoClient, azureContainerRegistryFeedTemplate, octoClient.GetSpaceID(), feed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
	return created.GetID()
}

func acrImport(name, body, id string) resource.TestStep {
	return resource.TestStep{Config: acrFeedHCL(name, body), ResourceName: acrFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true}
}

// The refresh failed when the password was removed in Octopus, so nothing could be planned, applied, destroyed or imported.
func TestAccAcrFeedRemovedPasswordIsPlannedAgain(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	config := acrFeedHCL(name, acrURI+acrUser)
	remove := func() {
		feedDocument(t, id, func(document map[string]any) { document["Password"] = map[string]any{"HasValue": false} })
	}
	feedTest(t, name,
		resource.TestStep{Config: config, Check: feedStringID(acrFeedType, &id)},
		resource.TestStep{PreConfig: remove, Config: config, ConfigPlanChecks: feedAction(acrFeedType, plancheck.ResourceActionUpdate), Check: acrFeedHolds(t, &id, "u", true)},
		// The destroy at the end of the test has to work without the password.
		resource.TestStep{Config: config, Check: func(*terraform.State) error { remove(); return nil }, ExpectNonEmptyPlan: true},
	)

	name = acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id = addAcrFeed(t, name, "u", nil)
	feedTest(t, name,
		acrImport(name, acrURI+acrUser, id),
		resource.TestStep{Config: acrFeedHCL(name, acrURI+acrUser), Check: acrFeedHolds(t, &id, "u", true)},
	)
}

// The plan of an imported feed has no password when the configuration ignores changes to it, and no update worked.
func TestAccAcrFeedKeepsAPasswordItDoesNotKnow(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addAcrFeed(t, name, "u", core.NewSensitiveValue("p"))
	ignore := "lifecycle {\n ignore_changes = [password]\n}\n"
	refused := regexp.MustCompile(`password\s+that\s+the\s+plan\s+does\s+not\s+name`)
	moved := "resource \"terraform_data\" \"uri\" {\n input = \"https://other.example.org\"\n}\n"

	feedTest(t, name,
		acrImport(name, acrURI+acrUser+ignore, id),
		resource.TestStep{Config: acrFeedHCL(name+"2", acrURI+acrUser+ignore), Check: acrFeedHolds(t, &id, "u", true)},
		// Octopus would send the password to another server, or use it for another user.
		resource.TestStep{Config: acrFeedHCL(name, strings.Replace(acrURI, "example.azurecr.io", "other.example.org", 1)+acrUser+ignore), ExpectError: refused},
		resource.TestStep{Config: acrFeedHCL(name, acrURI+acrUser+"registry_path = \"other.example.org\"\n"+ignore), ExpectError: refused},
		resource.TestStep{Config: acrFeedHCL(name, acrURI+strings.Replace(acrUser, `"u"`, `"other"`, 1)+ignore), ExpectError: refused},
		resource.TestStep{Config: moved + acrFeedHCL(name, "feed_uri = terraform_data.uri.output\n"+acrUser+ignore), ExpectError: refused},
		// This is the same server. The refused change above must not block a destroy, which is the last step of a test.
		resource.TestStep{Config: acrFeedHCL(name, acrURI+acrUser+"registry_path = \"example.azurecr.io\"\n"+ignore), Check: acrFeedHolds(t, &id, "u", true)},
	)
}

// A destroy starts with a normal plan, so refusing the change while planning would block it.
func TestAccAcrFeedCanBeDestroyedWithARefusedChange(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addAcrFeed(t, name, "u", core.NewSensitiveValue("p"))
	config := acrFeedHCL(name, "feed_uri = \"https://other.example.org\"\n"+acrUser+"lifecycle {\n ignore_changes = [password]\n}\n")
	step := acrImport(name, "", id)
	step.Config = config
	feedTest(t, name, step, resource.TestStep{Config: config, Destroy: true})
}

// A create stored the white space, and the registry refuses that username. Feeds the old version created are corrected.
func TestAccAcrFeedTrimsTheUsername(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	config := acrFeedHCL(name, acrURI+strings.Replace(acrUser, `"u"`, `" u "`, 1))
	feedTest(t, name, resource.TestStep{Config: config, Check: resource.ComposeTestCheckFunc(feedStringID(acrFeedType, &id), func(s *terraform.State) error { return acrFeedHolds(t, &id, "u", true)(s) })})

	name = acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config = acrFeedHCL(name, acrURI+strings.Replace(acrUser, `"u"`, `" u "`, 1))
	id = addAcrFeed(t, name, " u ", core.NewSensitiveValue("p"))
	feedTest(t, name,
		acrImport(name, acrURI+acrUser, id),
		resource.TestStep{Config: config, ConfigPlanChecks: feedAction(acrFeedType, plancheck.ResourceActionUpdate), Check: acrFeedHolds(t, &id, "u", true)},
	)
}

// Octopus stored a password that it never uses.
func TestAccAcrFeedDoesNotStoreAnUnusedPassword(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	feedTest(t, name, resource.TestStep{
		Config: acrFeedHCL(name, acrURI+acrOidc+`password = "p"`),
		Check:  resource.ComposeTestCheckFunc(feedStringID(acrFeedType, &id), func(s *terraform.State) error { return acrFeedHolds(t, &id, "", false)(s) }),
	})
}

// None of these changes appeared in a plan.
func TestAccAcrFeedShowsWhatChangedInOctopus(t *testing.T) {
	t.Parallel()
	oidc := func(key, value string) func(map[string]any) {
		return func(document map[string]any) { document["OidcAuthentication"].(map[string]any)[key] = value }
	}
	set := func(key, value string) func(map[string]any) {
		return func(document map[string]any) { document[key] = value }
	}
	for label, test := range map[string]struct {
		body   string
		change func(map[string]any)
	}{
		"unnamed client":              {acrURI + "oidc_authentication = {}", oidc("ClientId", "other")},
		"unnamed tenant":              {acrURI + "oidc_authentication = {}", oidc("TenantId", "other")},
		"unnamed unusable version":    {acrURI + acrOidc, set("ApiVersion", "nonsense")},
		"white space of the version":  {acrURI + acrOidc + `api_version = "v2"`, set("ApiVersion", "v2 ")},
		"white space of the registry": {acrURI + acrOidc + `registry_path = "example.org"`, set("RegistryPath", " example.org")},
	} {
		t.Run(label, func(t *testing.T) {
			name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
			var id string
			config := acrFeedHCL(name, test.body)
			feedTest(t, name,
				resource.TestStep{Config: config, Check: feedStringID(acrFeedType, &id)},
				resource.TestStep{PreConfig: func() { feedDocument(t, id, test.change) }, Config: config, ConfigPlanChecks: feedAction(acrFeedType, plancheck.ResourceActionUpdate)},
			)
		})
	}
}

// Each of these was stored although it can't work, failed after the feed was created, or was only refused by the apply.
func TestAccAcrFeedRefusesWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var steps []resource.TestStep
	for body, message := range map[string]string{
		acrURI + `username = "u"`:                                `password\s+is\s+required`,
		acrURI + `password = "s"`:                                `username\s+is\s+required`,
		acrURI + "username = \"u\"\npassword = \" \"":            `must\s+not\s+be\s+blank`,
		acrURI + "username = \" \"\npassword = \"s\"":            `must\s+not\s+be\s+blank`,
		acrURI + "oidc_authentication = { subject_keys=[null] }": `must\s+not\s+contain\s+null`,
		"feed_uri = \"/etc/passwd\"\n" + acrUser:                 `Invalid\s+URL`,
	} {
		steps = append(steps, resource.TestStep{Config: acrFeedHCL(name, body), PlanOnly: true, ExpectError: regexp.MustCompile(message)})
	}
	// The password is only known during the apply.
	steps = append(steps,
		resource.TestStep{
			Config:      "resource \"terraform_data\" \"password\" {\n input = null\n}\n" + acrFeedHCL(name, acrURI+"username = \"u\"\npassword = terraform_data.password.output"),
			ExpectError: regexp.MustCompile(`password\s+is\s+required`),
		},
		resource.TestStep{Config: acrFeedHCL(name, acrURI+acrUser)},
	)
	feedTest(t, name, steps...)
}

func TestAcrFeedCredentialDiagnostics(t *testing.T) {
	ctx := context.Background()
	schema := schemas.AzureContainerRegistryFeedSchema{}.GetResourceSchema()
	oidcType := schema.Attributes["oidc_authentication"].GetType().(types.ObjectType)
	oidc := func(client, tenant types.String) types.Object {
		return types.ObjectValueMust(oidcType.AttrTypes, map[string]attr.Value{
			"client_id": client, "tenant_id": tenant, "audience": types.StringNull(), "subject_keys": types.ListNull(types.StringType),
		})
	}
	null, unknown, value := types.StringNull(), types.StringUnknown(), types.StringValue("s3cr3tvalue")
	noOidc, unknownOidc := types.ObjectNull(oidcType.AttrTypes), types.ObjectUnknown(oidcType.AttrTypes)
	uri := "https://example.azurecr.io"

	for label, test := range map[string]struct {
		uri                string
		username, password types.String
		oidc               types.Object
		errors, warnings   int
	}{
		"user":                       {uri, value, value, noOidc, 0, 0},
		"user and a slash":           {uri + "/", value, value, noOidc, 0, 0},
		"OIDC":                       {uri, null, null, oidc(value, value), 0, 0},
		"OIDC and a slash":           {uri + "/", null, null, oidc(value, value), 0, 1},
		"OIDC and a path":            {uri + "/v2", null, null, oidc(value, value), 0, 1},
		"OIDC without a tenant":      {uri, null, null, oidc(value, null), 0, 1},
		"OIDC with a blank client":   {uri, null, null, oidc(types.StringValue(" "), value), 0, 1},
		"OIDC with an unknown":       {uri, null, null, oidc(unknown, value), 0, 0},
		"OIDC and a password":        {uri, null, value, oidc(value, value), 0, 1},
		"nothing":                    {uri, null, null, noOidc, 0, 1},
		"no password":                {uri, value, null, noOidc, 1, 0},
		"no username":                {uri, null, value, noOidc, 1, 0},
		"unknown username":           {uri, unknown, null, noOidc, 0, 0},
		"unknown password":           {uri, value, unknown, noOidc, 0, 0},
		"unknown password, no user":  {uri, null, unknown, noOidc, 0, 0},
		"unknown OIDC":               {uri, null, null, unknownOidc, 0, 0},
		"unknown OIDC with password": {uri, null, value, unknownOidc, 0, 0},
	} {
		t.Run(label, func(t *testing.T) {
			state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
			require.Empty(t, state.SetAttribute(ctx, path.Root("feed_uri"), test.uri))
			require.Empty(t, state.SetAttribute(ctx, path.Root("username"), test.username))
			require.Empty(t, state.SetAttribute(ctx, path.Root("password"), test.password))
			require.Empty(t, state.SetAttribute(ctx, path.Root("oidc_authentication"), test.oidc))

			var resp frameworkresource.ValidateConfigResponse
			(&azureContainerRegistryFeedTypeResource{}).ValidateConfig(ctx, frameworkresource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schema, Raw: state.Raw}}, &resp)
			require.Equal(t, [2]int{test.errors, test.warnings}, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, resp.Diagnostics)
		})
	}
}

func TestAcrFeedValues(t *testing.T) {
	attributes := schemas.AzureContainerRegistryFeedSchema{}.GetResourceSchema().Attributes
	oidc := attributes["oidc_authentication"].(resourceSchema.SingleNestedAttribute).Attributes
	guid := "11111111-1111-1111-1111-11111111111A"
	for _, test := range []struct {
		attribute        resourceSchema.Attribute
		value            string
		errors, warnings int
	}{
		{attributes["feed_uri"], "https://example.azurecr.io", 0, 0},
		{attributes["feed_uri"], " HTTP://localhost:5000/v2/ ", 0, 0},
		{attributes["feed_uri"], "", 1, 0},
		{attributes["feed_uri"], "example.azurecr.io", 1, 0},
		{attributes["feed_uri"], "file:///etc/passwd", 1, 0},
		{attributes["feed_uri"], "javascript:alert(1)", 1, 0},
		{attributes["feed_uri"], "https://a:s3cr3tvalue@example.org", 1, 0},
		{attributes["feed_uri"], "https://example.org?a=b", 1, 0},
		{attributes["feed_uri"], "https://example.org#", 1, 0},
		{attributes["api_version"], "v1", 0, 0},
		{attributes["api_version"], "v2", 0, 0},
		{attributes["api_version"], "", 0, 0},
		{attributes["api_version"], "V2", 0, 1},
		{attributes["api_version"], "v2 ", 0, 1},
		{attributes["registry_path"], "", 0, 0},
		{attributes["registry_path"], "example.azurecr.io", 0, 0},
		{attributes["registry_path"], "example.azurecr.io/team", 0, 0},
		{attributes["registry_path"], "registry:5000", 0, 0},
		{attributes["registry_path"], "localhost/team", 0, 0},
		{attributes["registry_path"], "team/example-image", 0, 1},
		{attributes["registry_path"], "https://example.azurecr.io", 0, 1},
		{attributes["registry_path"], "example.azurecr.io/", 0, 1},
		{attributes["registry_path"], " example.azurecr.io", 0, 1},
		{oidc["client_id"], guid, 0, 0},
		{oidc["client_id"], "app", 0, 1},
		{oidc["tenant_id"], guid, 0, 0},
		{oidc["tenant_id"], "example.onmicrosoft.com", 0, 0},
		{oidc["tenant_id"], "../other", 0, 1},
	} {
		resp := validator.StringResponse{}
		for _, v := range test.attribute.(resourceSchema.StringAttribute).Validators {
			v.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(test.value)}, &resp)
		}
		require.Equal(t, [2]int{test.errors, test.warnings}, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, "%s: %v", test.value, resp.Diagnostics)
		for _, diagnostic := range resp.Diagnostics {
			require.NotContains(t, diagnostic.Detail(), "s3cr3tvalue")
		}
	}
}
