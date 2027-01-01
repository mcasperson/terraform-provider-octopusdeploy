package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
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

const mavenFeedType = "octopusdeploy_maven_feed"

func mavenFeedConfig(name, body string) string {
	return fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"https://repo.example.org/maven2\"\n %s\n}\n", mavenFeedType, name, body)
}

func addMavenFeed(t *testing.T, name, username, password string) string {
	t.Helper()
	feed, err := feeds.NewMavenFeed(name)
	require.NoError(t, err)
	feed.FeedURI = "https://repo.example.org/maven2"
	feed.Username = username
	if password != "" {
		feed.Password = core.NewSensitiveValue(password)
	}
	created, err := feeds.Add(octoClient, feed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
	return created.GetID()
}

func mavenFeedHoldsPassword(t *testing.T, id string, expected bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		password, _ := feedDocument(t, id, nil)["Password"].(map[string]any)
		if password["HasValue"] != expected {
			return fmt.Errorf("Octopus holds a password: %v", feedDocument(t, id, nil)["Password"])
		}
		return nil
	}
}

// Octopus clears the password of a Maven feed on any update that names no new one, so an update of an imported
// feed - whose password Terraform cannot read - removed the credentials the feed authenticates with.
func TestAccMavenFeedKeepsAPasswordItDoesNotKnow(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addMavenFeed(t, name, "imported-user", "imported-secret")
	body := "username = \"imported-user\""
	feedTest(t, name,
		resource.TestStep{Config: mavenFeedConfig(name, body), ResourceName: mavenFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true},
		// The password is missing from the plan of an imported feed, and the update must keep the one Octopus holds.
		resource.TestStep{Config: mavenFeedConfig(name+"2", body), Check: mavenFeedHoldsPassword(t, id, true)},
		// A password named by the configuration is still written.
		resource.TestStep{Config: mavenFeedConfig(name+"3", body+"\npassword = \"from-config\""), Check: mavenFeedHoldsPassword(t, id, true)},
		// A password removed from the configuration is cleared, as everywhere else.
		resource.TestStep{Config: mavenFeedConfig(name+"4", body), Check: mavenFeedHoldsPassword(t, id, false)},
	)
}

// A password removed in Octopus was invisible: the state kept the configured one, so no plan showed the feed
// reaching the repository anonymously.
func TestAccMavenFeedRemovedPasswordIsPlannedAgain(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	body := "username = \"a\"\npassword = \"b\""
	feedTest(t, name,
		resource.TestStep{Config: mavenFeedConfig(name, body), Check: feedStringID(mavenFeedType, &id)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["Password"] = map[string]any{"HasValue": false} })
			},
			Config:           mavenFeedConfig(name, body),
			ConfigPlanChecks: feedAction(mavenFeedType, plancheck.ResourceActionUpdate),
			// The check reads the ID when it runs: mavenFeedHoldsPassword captures it by value at the moment it is
			// called, and this step is built before the first step has stored the ID.
			Check: func(*terraform.State) error { return mavenFeedHoldsPassword(t, id, true)(nil) },
		},
		resource.TestStep{Config: mavenFeedConfig(name, body), ConfigPlanChecks: feedAction(mavenFeedType, plancheck.ResourceActionNoop)},
	)
}

// Each of these was stored although the feed can never work, or ended the apply with an inconsistent result.
func TestAccMavenFeedRefusesWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(resourceName, body string) string {
		return fmt.Sprintf("resource %q \"test\" {\n name = %q\n %s\n}\n", mavenFeedType, resourceName, body)
	}
	steps := []resource.TestStep{
		// Octopus ignores what is sent for the acquisition locations and always answers ["Server", "ExecutionTarget"].
		{Config: config(name, "feed_uri = \"https://repo.example.org/maven2\"\npackage_acquisition_location_options = [\"Server\"]"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		{Config: config(name, "feed_uri = \"https://repo.example.org/maven2\"\npackage_acquisition_location_options = [\"ExecutionTarget\"]"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		{Config: config(name, "feed_uri = \"https://repo.example.org/maven2\"\npackage_acquisition_location_options = [\"NotAcquired\", \"ExecutionTarget\", \"Server\"]"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		// The server answers the fixed list in its own order, so another order ends the apply with an inconsistent result.
		{Config: config(name, "feed_uri = \"https://repo.example.org/maven2\"\npackage_acquisition_location_options = [\"ExecutionTarget\", \"Server\"]"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		// The server refuses a name of more than 44 characters and one that is not a valid path segment.
		{Config: config(strings.Repeat("a", 45), "feed_uri = \"https://repo.example.org/maven2\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`at\s+most\s+44`)},
		{Config: config("a/b", "feed_uri = \"https://repo.example.org/maven2\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`invalid\s+characters`)},
		{Config: config("..", "feed_uri = \"https://repo.example.org/maven2\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`resolves\s+to\s+the\s+current\s+or\s+parent\s+directory`)},
		{Config: config(" . ", "feed_uri = \"https://repo.example.org/maven2\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`resolves\s+to\s+the\s+current\s+or\s+parent\s+directory`)},
		{Config: config("a{b}", "feed_uri = \"https://repo.example.org/maven2\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`invalid\s+characters`)},
		// The server refuses a relative address and one that is empty; the plan refuses it first.
		{Config: config(name, "feed_uri = \"not a uri\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(name, "feed_uri = \"\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		// Octopus appends the path of an artifact to the address, so a query or a fragment swallows it.
		{Config: config(name, "feed_uri = \"https://repo.example.org/maven2?x=1\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`query\s+or\s+a\s+fragment`)},
		{Config: config(name, "feed_uri = \"https://repo.example.org/maven2#frag\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`query\s+or\s+a\s+fragment`)},
		// A valid configuration still applies, so a refusal above is not the last word.
		{Config: config(name, "feed_uri = \"https://repo.example.org/maven2\"\nusername = \"a\"\n")},
	}
	feedTest(t, name, steps...)
}

// Each of these applies and converges, but the feed can never download a package, or authenticates in a shape a
// Maven repository refuses, or ignores the credentials. The acceptance framework cannot read a diagnostic, so the
// warnings themselves are checked in TestMavenFeedCredentialDiagnostics and TestMavenFeedURIValidator; here the
// configurations at least converge.
func TestAccMavenFeedWarnsAboutWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	for label, config := range map[string]string{
		"file uri":           fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"file:///srv/repo\"\n}\n", mavenFeedType, name),
		"ftp uri":            fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"ftp://repo.example.org/maven2\"\n}\n", mavenFeedType, name),
		"javascript uri":     fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"javascript:alert(1)\"\n}\n", mavenFeedType, name),
		"userinfo uri":       fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"https://user:pass@repo.example.org/maven2\"\n}\n", mavenFeedType, name),
		"user no password":   mavenFeedConfig(name, "username = \"a\"\n"),
		"non-ascii password": mavenFeedConfig(name, "username = \"a\"\npassword = \"pässwörd\"\n"),
		"password no user":   mavenFeedConfig(name, "password = \"b\"\n"),
	} {
		t.Run(label, func(t *testing.T) {
			feedTest(t, name, resource.TestStep{Config: config}, resource.TestStep{Config: config, ConfigPlanChecks: feedAction(mavenFeedType, plancheck.ResourceActionNoop)})
		})
	}
}

// The address and the username are stored as Octopus trims or keeps them, the configured spelling is kept, and a
// change made in Octopus is planned.
func TestAccMavenFeedKeepsTheConfiguredSpelling(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	padded := fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \" https://repo.example.org/maven2 \"\n username = \"  user  \"\n download_retry_backoff_seconds = 0\n download_attempts = 1\n}\n", mavenFeedType, name)
	feedTest(t, name,
		resource.TestStep{Config: padded, Check: feedStringID(mavenFeedType, &id)},
		// The configured spellings are kept, so the plan is empty.
		resource.TestStep{Config: padded, ConfigPlanChecks: feedAction(mavenFeedType, plancheck.ResourceActionNoop)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["FeedUri"] = "https://repo.example.org/other" })
			},
			Config:           padded,
			ConfigPlanChecks: feedAction(mavenFeedType, plancheck.ResourceActionUpdate),
			Check: func(*terraform.State) error {
				// Octopus trims the address as it stores it; the state keeps the configured spelling.
				if value := feedDocument(t, id, nil)["FeedUri"]; value != "https://repo.example.org/maven2" {
					return fmt.Errorf("Octopus holds %v", value)
				}
				return nil
			},
		},
		resource.TestStep{Config: padded, ConfigPlanChecks: feedAction(mavenFeedType, plancheck.ResourceActionNoop)},
	)
}

func TestMavenFeedCredentialDiagnostics(t *testing.T) {
	ctx := context.Background()
	schema := schemas.MavenFeedSchema{}.GetResourceSchema()
	null, unknown := types.StringNull(), types.StringUnknown()
	value, nonASCII, blank := types.StringValue("a"), types.StringValue("päss"), types.StringValue(" ")

	for label, test := range map[string]struct {
		username, password types.String
		errors, warnings   int
	}{
		// Octopus sends no credential at all without a username, and corrupts a non-ASCII one, so the warnings
		// below can stack.
		"user and password":      {value, value, 0, 0},
		"password only":          {null, value, 0, 1},
		"user, no password":      {value, null, 0, 1},
		"user, blank password":   {value, blank, 0, 1},
		"user, unknown password": {value, unknown, 0, 0},
		"unknown user":           {unknown, value, 0, 0},
		"blank user, password":   {blank, value, 0, 1},
		"non-ascii password":     {null, nonASCII, 0, 2},
		"non-ascii user":         {nonASCII, value, 0, 1},
		"non-ascii both":         {nonASCII, nonASCII, 0, 2},
		"nothing":                {null, null, 0, 0},
	} {
		t.Run(label, func(t *testing.T) {
			state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
			require.Empty(t, state.SetAttribute(ctx, path.Root("username"), test.username))
			require.Empty(t, state.SetAttribute(ctx, path.Root("password"), test.password))

			var resp frameworkresource.ValidateConfigResponse
			(&mavenFeedTypeResource{}).ValidateConfig(ctx, frameworkresource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schema, Raw: state.Raw}}, &resp)
			require.Equal(t, [2]int{test.errors, test.warnings}, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, resp.Diagnostics)
			for _, diagnostic := range resp.Diagnostics.Warnings() {
				// A diagnostic with a path makes Terraform print that line of the configuration, and the password is a secret.
				_, hasPath := diagnostic.(diag.DiagnosticWithPath)
				require.False(t, hasPath, "%s carries a path", diagnostic.Summary())
			}
		})
	}
}

func TestMavenFeedURIValidator(t *testing.T) {
	attributes := schemas.MavenFeedSchema{}.GetResourceSchema().Attributes
	uri := attributes["feed_uri"].(schema.StringAttribute)
	require.NotEmpty(t, uri.Validators)
	require.NotEmpty(t, uri.Description, "the schema must describe the attribute")

	values := map[string]string{
		"repository root": "https://repo.example.org/maven2", "trailing slash": "https://repo.example.org/maven2/",
		"padded": " https://repo.example.org/maven2 ", "sub path": "https://example.org/nexus/repository/maven-public",
		"not a uri": "not a uri", "empty": "", "relative": "/maven2", "query": "https://repo.example.org/maven2?x=1",
		"fragment": "https://repo.example.org/maven2#f", "file scheme": "file:///srv/repo",
		"ftp scheme": "ftp://repo.example.org/maven2", "javascript scheme": "javascript:alert(1)",
		"userinfo": "https://user:pass@repo.example.org/maven2",
	}
	for label, expected := range map[string][2]int{
		"repository root": {0, 0}, "trailing slash": {0, 0}, "padded": {0, 0}, "sub path": {0, 0},
		"not a uri": {1, 0}, "empty": {1, 0}, "relative": {1, 0}, "query": {1, 0}, "fragment": {1, 0},
		"file scheme": {0, 1}, "ftp scheme": {0, 1}, "javascript scheme": {0, 1},
		"userinfo": {0, 1}, "unknown skipped": {0, 0},
	} {
		t.Run(label, func(t *testing.T) {
			value := types.StringValue(values[label])
			if label == "unknown skipped" {
				value = types.StringUnknown()
			}
			resp := validator.StringResponse{}
			for _, v := range uri.Validators {
				v.ValidateString(context.Background(), validator.StringRequest{ConfigValue: value}, &resp)
			}
			require.Equal(t, expected, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, resp.Diagnostics)
		})
	}
}

func TestMavenFeedNameValidator(t *testing.T) {
	attributes := schemas.MavenFeedSchema{}.GetResourceSchema().Attributes
	name := attributes["name"].(schema.StringAttribute)
	require.NotEmpty(t, name.Validators)
	require.NotEmpty(t, name.Description, "the schema must describe the attribute")

	values := map[string]string{
		"plain": "my-feed_1.2,3#4", "44 characters": strings.Repeat("a", 44), "45 characters": strings.Repeat("a", 45),
		// 𠮷 is outside the BMP, so it counts as two UTF-16 code units, the way Octopus counts them.
		"44 UTF-16 units": strings.Repeat("𠮷", 22), "46 UTF-16 units": strings.Repeat("𠮷", 23),
		"slash": "a/b", "backslash": "a\\b", "brace": "a{b}", "colon": "a:b", "control character": "a\x01b",
		"dotdot": "..", "dot and space": ". ", "dot inside": "a.b", "empty": "",
	}
	for label, expected := range map[string][2]int{
		"plain": {0, 0}, "44 characters": {0, 0}, "45 characters": {1, 0},
		"44 UTF-16 units": {0, 0}, "46 UTF-16 units": {1, 0},
		"slash": {1, 0}, "backslash": {1, 0}, "brace": {1, 0}, "colon": {1, 0}, "control character": {1, 0},
		"dotdot": {1, 0}, "dot and space": {1, 0}, "dot inside": {0, 0}, "empty": {1, 0}, "unknown skipped": {0, 0},
	} {
		t.Run(label, func(t *testing.T) {
			value := types.StringValue(values[label])
			if label == "unknown skipped" {
				value = types.StringUnknown()
			}
			resp := validator.StringResponse{}
			for _, v := range name.Validators {
				v.ValidateString(context.Background(), validator.StringRequest{ConfigValue: value}, &resp)
			}
			require.Equal(t, expected, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, resp.Diagnostics)
		})
	}
}
