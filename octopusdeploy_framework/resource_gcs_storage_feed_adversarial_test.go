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
	gcsFeedType = "octopusdeploy_gcs_storage_feed"
	gcsKeys     = "use_service_account_key = true\nservice_account_json_key = \"s3cr3tv4lue\"\n"
	gcsOidc     = "use_service_account_key = false\noidc_authentication = { audience = \"https://gcs.googleapis.com\" }\n"
)

func gcsFeedHCL(name, body string) string {
	return fmt.Sprintf("resource %q \"test\" {\n name = %q\n %s\n}\n", gcsFeedType, name, body)
}

// gcsFeedMode checks which credentials Octopus holds: "key", "oidc" or "machine" (Application Default Credentials).
func gcsFeedMode(t *testing.T, id *string, expected string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		document := feedDocument(t, *id, nil)
		key, _ := document["ServiceAccountJsonKey"].(map[string]any)
		mode := "machine"
		switch {
		case document["OidcAuthentication"] != nil:
			mode = "oidc"
		case document["UseServiceAccountKey"] == true && key["HasValue"] == true:
			mode = "key"
		}
		if mode != expected {
			return fmt.Errorf("Octopus uses the credentials %q, not %q: %v", mode, expected, document)
		}
		return nil
	}
}

func addGcsFeed(t *testing.T, feed *feeds.FeedResource) string {
	t.Helper()
	created, err := newclient.Add[feeds.FeedResource](octoClient, gcsStorageFeedTemplate, octoClient.GetSpaceID(), feed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
	return created.GetID()
}

// The key of a service account feed is write-only, so the plan of an imported feed holds none, and no update worked.
func TestAccGcsFeedKeepsAKeyItDoesNotKnow(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	feed := feeds.NewFeedResource(name, feeds.FeedTypeGcsStorage)
	feed.UseServiceAccountKey = true
	feed.ServiceAccountJsonKey = core.NewSensitiveValue("s3cr3tv4lue")
	feed.Project = "imported"
	feed.DownloadAttempts, feed.DownloadRetryBackoffSeconds = 5, 10
	id := addGcsFeed(t, feed)
	ignore := "lifecycle {\n ignore_changes = [service_account_json_key]\n}\n"

	feedTest(t, name,
		resource.TestStep{Config: gcsFeedHCL(name, gcsKeys+ignore), ResourceName: gcsFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true},
		// The key is missing from the plan of an imported feed, and the update must keep the one Octopus holds.
		resource.TestStep{Config: gcsFeedHCL(name+"2", gcsKeys+"project = \"renamed\"\n"+ignore), Check: gcsFeedMode(t, &id, "key")},
	)
}

// A feed that uses the credentials of the Octopus Server itself could not be read at all, and one of those also
// emptied the octopusdeploy_feeds data source for the whole space.
func TestAccGcsFeedImportsFeedWithoutCredentials(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	feed := feeds.NewFeedResource(name, feeds.FeedTypeGcsStorage)
	feed.Project = "machine"
	feed.DownloadAttempts, feed.DownloadRetryBackoffSeconds = 5, 10
	id := addGcsFeed(t, feed)
	feedTest(t, name,
		resource.TestStep{Config: gcsFeedHCL(name, gcsOidc), ResourceName: gcsFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true},
		resource.TestStep{Config: gcsFeedHCL(name, gcsOidc), ConfigPlanChecks: feedAction(gcsFeedType, plancheck.ResourceActionUpdate), Check: gcsFeedMode(t, &id, "oidc")},
	)
}

// Octopus stores the OIDC block of a feed that has a service account key, but a block removed there never appeared
// in a plan, because the state kept the configured one.
func TestAccGcsFeedRemovedOidcIsPlannedAgain(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	config := gcsFeedHCL(name, gcsKeys+strings.Replace(gcsOidc, "use_service_account_key = false\n", "", 1))
	feedTest(t, name,
		resource.TestStep{Config: config, Check: feedStringID(gcsFeedType, &id)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(d map[string]any) { d["OidcAuthentication"] = nil })
			},
			Config:           config,
			ConfigPlanChecks: feedAction(gcsFeedType, plancheck.ResourceActionUpdate),
			// The block is written again, so Octopus holds it next to the key.
			Check: gcsFeedMode(t, &id, "oidc"),
		},
		// A further plan is empty.
		resource.TestStep{Config: config, ConfigPlanChecks: feedAction(gcsFeedType, plancheck.ResourceActionNoop)},
	)
}

// Each of these was stored although it can't work, failed after the feed was created, or was only refused by the apply.
func TestAccGcsFeedRefusesWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var steps []resource.TestStep
	for body, message := range map[string]string{
		"use_service_account_key = true":                                   `service_account_json_key\s+is\s+required`,
		"use_service_account_key = true\nservice_account_json_key = \" \"": `service_account_json_key\s+is\s+required`,
		"use_service_account_key = false":                                  `oidc_authentication\s+is\s+required`,
		`use_service_account_key = false
oidc_authentication = { audience = "2024-01-01T00:00:00Z" }`: `looks\s+like\s+a\s+date`,
		`use_service_account_key = false
project = "2024-01-01T00:00:00Z"
oidc_authentication = { audience = "https://gcs.googleapis.com" }`: `looks\s+like\s+a\s+date`,
		`use_service_account_key = false
oidc_authentication = { audience = "https://gcs.googleapis.com"
subject_keys = ["2024-01-01T00:00:00Z"] }`: `subject\s+key\s+looks\s+like\s+a\s+date`,
	} {
		steps = append(steps, resource.TestStep{Config: gcsFeedHCL(name, body), PlanOnly: true, ExpectError: regexp.MustCompile(message)})
	}
	steps = append(steps, resource.TestStep{Config: gcsFeedHCL(name, gcsKeys)})
	feedTest(t, name, steps...)
}

// Each of these converges, but the feed can never download a package, or the key is never used. The acceptance
// framework cannot read a diagnostic, so the warnings themselves are checked in TestGcsFeedCredentialDiagnostics;
// here the configurations at least apply and converge.
func TestAccGcsFeedWarnsAboutWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	for label, body := range map[string]string{
		"no audience":           "use_service_account_key = false\noidc_authentication = { subject_keys = [] }\n",
		"invalid key":           "use_service_account_key = false\noidc_authentication = { audience = \"https://gcs.googleapis.com\"\nsubject_keys = [\"target\"] }\n",
		"unused key":            "service_account_json_key = \"s3cr3tv4lue\"\n" + gcsOidc,
		"stored but unused key": gcsKeys + `oidc_authentication = { audience = "https://gcs.googleapis.com" }`,
	} {
		t.Run(label, func(t *testing.T) {
			feedTest(t, name, resource.TestStep{Config: gcsFeedHCL(name, body)})
		})
	}
}

func TestGcsFeedCredentialDiagnostics(t *testing.T) {
	ctx := context.Background()
	schema := schemas.GcsStorageFeedSchema{}.GetResourceSchema()
	oidcType := schema.Attributes["oidc_authentication"].GetType().(types.ObjectType)
	oidc := func(audience string, subjectKeys []attr.Value) types.Object {
		return types.ObjectValueMust(oidcType.AttrTypes, map[string]attr.Value{
			"audience":     types.StringValue(audience),
			"subject_keys": types.ListValueMust(types.StringType, subjectKeys),
		})
	}
	goodOidc := oidc("https://gcs.googleapis.com", []attr.Value{types.StringValue("space")})
	noOidc, unknownOidc := types.ObjectNull(oidcType.AttrTypes), types.ObjectUnknown(oidcType.AttrTypes)
	null, unknown, value := types.StringNull(), types.StringUnknown(), types.StringValue("s3cr3tv4lue")
	useKey, noUse, unknownBool := types.BoolValue(true), types.BoolValue(false), types.BoolUnknown()

	for label, test := range map[string]struct {
		useServiceAccountKey types.Bool
		key                  types.String
		oidc                 types.Object
		errors, warnings     int
	}{
		"key":                         {useKey, value, noOidc, 0, 0},
		"OIDC":                        {noUse, null, goodOidc, 0, 0},
		"key and OIDC":                {useKey, value, goodOidc, 0, 1},
		"key without use":             {noUse, value, goodOidc, 0, 1},
		"nothing":                     {noUse, null, noOidc, 1, 0},
		"no key":                      {useKey, null, noOidc, 1, 0},
		"blank key":                   {useKey, types.StringValue(" "), noOidc, 1, 0},
		"no audience":                 {noUse, null, oidc("", nil), 0, 1},
		"date audience":               {noUse, null, oidc("2024-01-01T00:00:00Z", nil), 0, 0},
		"date subject key":            {noUse, null, oidc("a", []attr.Value{types.StringValue("2024-01-01T00:00:00Z")}), 1, 0},
		"invalid subject key":         {noUse, null, oidc("a", []attr.Value{types.StringValue("target")}), 0, 1},
		"unknown use":                 {unknownBool, value, noOidc, 0, 0},
		"unknown key":                 {useKey, unknown, noOidc, 0, 0},
		"unknown OIDC":                {noUse, null, unknownOidc, 0, 0},
		"unknown OIDC next to a key":  {useKey, value, unknownOidc, 0, 0},
		"unknown key next to nothing": {noUse, unknown, noOidc, 1, 0},
	} {
		t.Run(label, func(t *testing.T) {
			state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
			require.Empty(t, state.SetAttribute(ctx, path.Root("use_service_account_key"), test.useServiceAccountKey))
			require.Empty(t, state.SetAttribute(ctx, path.Root("service_account_json_key"), test.key))
			require.Empty(t, state.SetAttribute(ctx, path.Root("oidc_authentication"), test.oidc))

			var resp frameworkresource.ValidateConfigResponse
			(&gcsStorageFeedTypeResource{}).ValidateConfig(ctx, frameworkresource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schema, Raw: state.Raw}}, &resp)
			require.Equal(t, [2]int{test.errors, test.warnings}, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, resp.Diagnostics)
		})
	}
}

// Octopus reads a text that looks like a date and stores it in another form, so the plan never matches it again.
func TestGcsFeedRefusesDateLikeTexts(t *testing.T) {
	attributes := schemas.GcsStorageFeedSchema{}.GetResourceSchema().Attributes
	for _, name := range []string{"project"} {
		for _, value := range []string{"2024-01-01T00:00:00Z", "/Date(1704067200000)/", "https://gcs.googleapis.com", "2024-01-01", ""} {
			resp := validator.StringResponse{}
			for _, v := range attributes[name].(resourceSchema.StringAttribute).Validators {
				v.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(value)}, &resp)
			}
			expectError := strings.HasPrefix(value, "2024-01-01T") || strings.HasPrefix(value, "/Date(")
			require.Equal(t, btoi(expectError), resp.Diagnostics.ErrorsCount(), "%s %q", name, value)
		}
	}
	audience := attributes["oidc_authentication"].(resourceSchema.SingleNestedAttribute).Attributes["audience"].(resourceSchema.StringAttribute)
	for _, value := range []string{"2024-01-01T00:00:00Z", "https://gcs.googleapis.com", ""} {
		resp := validator.StringResponse{}
		for _, v := range audience.Validators {
			v.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(value)}, &resp)
		}
		require.Equal(t, btoi(value == "2024-01-01T00:00:00Z"), resp.Diagnostics.ErrorsCount(), value)
	}
}

func btoi(v bool) int {
	if v {
		return 1
	}
	return 0
}

// The plan of an imported feed holds no key, and the write must keep the one Octopus holds instead of failing.
func TestGcsFeedKeepsTheKeyItDoesNotKnow(t *testing.T) {
	feed, err := createGcsStorageResourceFromData(&schemas.GcsStorageFeedTypeResourceModel{
		Name: types.StringValue("n"), UseServiceAccountKey: types.BoolValue(true), ServiceAccountJsonKey: types.StringNull(),
	})
	require.NoError(t, err)
	require.NotNil(t, feed.ServiceAccountJsonKey)
	require.True(t, feed.ServiceAccountJsonKey.HasValue)
	require.Nil(t, feed.ServiceAccountJsonKey.NewValue)

	feed, err = createGcsStorageResourceFromData(&schemas.GcsStorageFeedTypeResourceModel{
		Name: types.StringValue("n"), UseServiceAccountKey: types.BoolValue(true), ServiceAccountJsonKey: types.StringValue("k"),
	})
	require.NoError(t, err)
	require.NotNil(t, feed.ServiceAccountJsonKey)
	require.True(t, feed.ServiceAccountJsonKey.HasValue)
	require.NotNil(t, feed.ServiceAccountJsonKey.NewValue)
	require.Equal(t, "k", *feed.ServiceAccountJsonKey.NewValue)

	_, err = createGcsStorageResourceFromData(&schemas.GcsStorageFeedTypeResourceModel{Name: types.StringValue(" ")})
	require.EqualError(t, err, "name is empty")
}

// A block that Octopus does not hold must leave the state, also on a feed that has a service account key.
func TestGcsFeedFlattenAnswersWhatOctopusHolds(t *testing.T) {
	data := &schemas.GcsStorageFeedTypeResourceModel{
		OidcAuthentication: &schemas.GoogleContainerRegistryOidcAuthenticationResourceModel{Audience: types.StringValue("a")},
	}
	feed := feeds.NewFeedResource("n", feeds.FeedTypeGcsStorage)
	feed.UseServiceAccountKey = true
	updateDataFromGcsStorageFeed(data, feed)
	require.Nil(t, data.OidcAuthentication)

	data = &schemas.GcsStorageFeedTypeResourceModel{}
	feed.OidcAuthentication = feeds.NewGoogleOidcAuthentication("https://gcs.googleapis.com", []string{"space"})
	updateDataFromGcsStorageFeed(data, feed)
	require.NotNil(t, data.OidcAuthentication)
	require.Equal(t, "https://gcs.googleapis.com", data.OidcAuthentication.Audience.ValueString())
}
