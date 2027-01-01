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

const (
	npmFeedType = "octopusdeploy_npm_feed"
	npmFeedURI  = "https://registry.example.org/npm"
)

func npmFeedConfig(name, body string) string {
	return fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = %q\n %s\n}\n", npmFeedType, name, npmFeedURI, body)
}

func addNpmFeed(t *testing.T, name, username, password string) string {
	t.Helper()
	feed, err := feeds.NewNpmFeed(name, npmFeedURI)
	require.NoError(t, err)
	// The client sends the outer pair when it creates a feed and the embedded pair when it updates one.
	feed.Username = username
	feed.SetUsername(username)
	if password != "" {
		feed.Password = core.NewSensitiveValue(password)
		feed.SetPassword(feed.Password)
	}
	created, err := feeds.Add(octoClient, feed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
	return created.GetID()
}

func npmFeedHoldsPassword(t *testing.T, id string, expected bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		password, _ := feedDocument(t, id, nil)["Password"].(map[string]any)
		if password["HasValue"] != expected {
			return fmt.Errorf("Octopus holds a password: %v", feedDocument(t, id, nil)["Password"])
		}
		return nil
	}
}

// Octopus clears the password of an npm feed on an update that names no new one, so an update of an imported
// feed - whose password Terraform cannot read - removed the credentials the feed authenticates with.
func TestAccNpmFeedKeepsAPasswordItDoesNotKnow(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addNpmFeed(t, name, "imported-user", "imported-secret")
	body := "username = \"imported-user\""
	feedTest(t, name,
		resource.TestStep{Config: npmFeedConfig(name, body), ResourceName: npmFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true},
		// The password is missing from the plan of an imported feed, and the update must keep the one Octopus holds.
		resource.TestStep{Config: npmFeedConfig(name+"2", body), Check: npmFeedHoldsPassword(t, id, true)},
		// A password named by the configuration is still written.
		resource.TestStep{Config: npmFeedConfig(name+"3", body+"\npassword = \"from-config\""), Check: npmFeedHoldsPassword(t, id, true)},
		// A password removed from the configuration is cleared, as everywhere else.
		resource.TestStep{Config: npmFeedConfig(name+"4", body), Check: npmFeedHoldsPassword(t, id, false)},
	)
}

// A password removed in Octopus was invisible: the state kept the configured one, so no plan showed the feed
// reaching the registry anonymously.
func TestAccNpmFeedRemovedPasswordIsPlannedAgain(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	body := "username = \"a\"\npassword = \"b\""
	feedTest(t, name,
		resource.TestStep{Config: npmFeedConfig(name, body), Check: feedStringID(npmFeedType, &id)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["Password"] = map[string]any{"HasValue": false} })
			},
			Config:           npmFeedConfig(name, body),
			ConfigPlanChecks: feedAction(npmFeedType, plancheck.ResourceActionUpdate),
			// The check reads the ID when it runs: npmFeedHoldsPassword captures it by value at the moment it is
			// called, and this step is built before the first step has stored the ID.
			Check: func(*terraform.State) error { return npmFeedHoldsPassword(t, id, true)(nil) },
		},
		resource.TestStep{Config: npmFeedConfig(name, body), ConfigPlanChecks: feedAction(npmFeedType, plancheck.ResourceActionNoop)},
	)
}

// Each of these was stored although the feed can never work, or ended the apply with an inconsistent result.
func TestAccNpmFeedRefusesWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(resourceName, body string) string {
		return fmt.Sprintf("resource %q \"test\" {\n name = %q\n %s\n}\n", npmFeedType, resourceName, body)
	}
	steps := []resource.TestStep{
		// Octopus ignores what is sent for the acquisition locations and always answers ["Server", "ExecutionTarget"].
		{Config: config(name, fmt.Sprintf("feed_uri = %q\npackage_acquisition_location_options = [\"Server\"]", npmFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		{Config: config(name, fmt.Sprintf("feed_uri = %q\npackage_acquisition_location_options = [\"ExecutionTarget\"]", npmFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		{Config: config(name, fmt.Sprintf("feed_uri = %q\npackage_acquisition_location_options = [\"NotAcquired\", \"ExecutionTarget\", \"Server\"]", npmFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		// The server answers the fixed list in its own order, so another order ends the apply with an inconsistent result.
		{Config: config(name, fmt.Sprintf("feed_uri = %q\npackage_acquisition_location_options = [\"ExecutionTarget\", \"Server\"]", npmFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		// The server refuses a name of more than 44 characters and one that is not a valid path segment.
		{Config: config(strings.Repeat("a", 45), fmt.Sprintf("feed_uri = %q\n", npmFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`at\s+most\s+44`)},
		{Config: config("a/b", fmt.Sprintf("feed_uri = %q\n", npmFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`invalid\s+characters`)},
		{Config: config("..", fmt.Sprintf("feed_uri = %q\n", npmFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`resolves\s+to\s+the\s+current\s+or\s+parent\s+directory`)},
		{Config: config(" . ", fmt.Sprintf("feed_uri = %q\n", npmFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`resolves\s+to\s+the\s+current\s+or\s+parent\s+directory`)},
		{Config: config("a{b}", fmt.Sprintf("feed_uri = %q\n", npmFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`invalid\s+characters`)},
		// The server refuses an empty address, and appends the path of a package to the rest, so a query or a
		// fragment swallows it.
		{Config: config(name, "feed_uri = \"not a uri\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(name, "feed_uri = \"\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(name, "feed_uri = \"https://registry.example.org/npm?x=1\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`query\s+or\s+a\s+fragment`)},
		{Config: config(name, "feed_uri = \"https://registry.example.org/npm#frag\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`query\s+or\s+a\s+fragment`)},
		// Octopus reads a credential that looks like a date as a date and stores it in another form, which ended
		// the apply with an inconsistent result.
		{Config: config(name, fmt.Sprintf("feed_uri = %q\nusername = \"2024-01-01T00:00:00Z\"\n", npmFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`looks\s+like\s+a\s+date`)},
		{Config: config(name, fmt.Sprintf("feed_uri = %q\npassword = \"2024-01-01T00:00:00Z\"\n", npmFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`looks\s+like\s+a\s+date`)},
		// A valid configuration still applies, so a refusal above is not the last word.
		{Config: config(name, fmt.Sprintf("feed_uri = %q\nusername = \"a\"\n", npmFeedURI))},
	}
	feedTest(t, name, steps...)
}

// Each of these applies and converges, but the feed can never download a package, or ignores the credentials.
// A password without a username is not one of them: Octopus sends it as a Bearer token, which npm registries
// understand. The acceptance framework cannot read a diagnostic, so the warnings themselves are checked in
// TestNpmFeedCredentialDiagnostics and TestNpmFeedURIValidator; here the configurations at least converge.
func TestAccNpmFeedWarnsAboutWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	for label, config := range map[string]string{
		"file uri":           fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"file:///srv/registry\"\n}\n", npmFeedType, name),
		"ftp uri":            fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"ftp://registry.example.org/npm\"\n}\n", npmFeedType, name),
		"javascript uri":     fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"javascript:alert(1)\"\n}\n", npmFeedType, name),
		"userinfo uri":       fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"https://user:pass@registry.example.org/npm\"\n}\n", npmFeedType, name),
		"user no password":   npmFeedConfig(name, "username = \"a\"\n"),
		"non-ascii password": npmFeedConfig(name, "username = \"a\"\npassword = \"pässwörd\"\n"),
		"blank username":     npmFeedConfig(name, "username = \" \"\npassword = \"b\"\n"),
		"password no user":   npmFeedConfig(name, "password = \"b\"\n"),
		"non-ascii username": npmFeedConfig(name, "username = \"päss\"\npassword = \"b\"\n"),
	} {
		t.Run(label, func(t *testing.T) {
			feedTest(t, name, resource.TestStep{Config: config}, resource.TestStep{Config: config, ConfigPlanChecks: feedAction(npmFeedType, plancheck.ResourceActionNoop)})
		})
	}
}

// The address and the username are stored as Octopus trims or keeps them, the configured spelling is kept, and a
// change made in Octopus is planned.
func TestAccNpmFeedKeepsTheConfiguredSpelling(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	padded := fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \" %s \"\n username = \"  user  \"\n download_retry_backoff_seconds = 0\n download_attempts = 1\n}\n", npmFeedType, name, npmFeedURI)
	feedTest(t, name,
		resource.TestStep{Config: padded, Check: feedStringID(npmFeedType, &id)},
		// The configured spellings are kept, so the plan is empty.
		resource.TestStep{Config: padded, ConfigPlanChecks: feedAction(npmFeedType, plancheck.ResourceActionNoop)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["FeedUri"] = "https://registry.example.org/other" })
			},
			Config:           padded,
			ConfigPlanChecks: feedAction(npmFeedType, plancheck.ResourceActionUpdate),
			Check: func(*terraform.State) error {
				// Octopus trims the address as it stores it; the state keeps the configured spelling.
				if value := feedDocument(t, id, nil)["FeedUri"]; value != npmFeedURI {
					return fmt.Errorf("Octopus holds %v", value)
				}
				return nil
			},
		},
		resource.TestStep{Config: padded, ConfigPlanChecks: feedAction(npmFeedType, plancheck.ResourceActionNoop)},
	)
}

func TestNpmFeedCredentialDiagnostics(t *testing.T) {
	ctx := context.Background()
	schema := schemas.NpmFeedSchema{}.GetResourceSchema()
	null, unknown := types.StringNull(), types.StringUnknown()
	value, nonASCII, blank := types.StringValue("a"), types.StringValue("päss"), types.StringValue(" ")

	for label, test := range map[string]struct {
		username, password types.String
		errors, warnings   int
	}{
		// A password alone draws no warning: Octopus sends it as a Bearer token, which npm registries understand.
		// A whitespace-only username does, because Octopus ignores it and the authentication shape changes.
		"user and password":       {value, value, 0, 0},
		"password only":           {null, value, 0, 0},
		"user, no password":       {value, null, 0, 1},
		"user, blank password":    {value, blank, 0, 1},
		"user, unknown password":  {value, unknown, 0, 0},
		"unknown user":            {unknown, value, 0, 0},
		"blank user, password":    {blank, value, 0, 1},
		"blank user, no password": {blank, null, 0, 1},
		"non-ascii password":      {null, nonASCII, 0, 1},
		"non-ascii user":          {nonASCII, value, 0, 1},
		"non-ascii both":          {nonASCII, nonASCII, 0, 2},
		"nothing":                 {null, null, 0, 0},
	} {
		t.Run(label, func(t *testing.T) {
			state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
			require.Empty(t, state.SetAttribute(ctx, path.Root("username"), test.username))
			require.Empty(t, state.SetAttribute(ctx, path.Root("password"), test.password))

			var resp frameworkresource.ValidateConfigResponse
			(&npmFeedTypeResource{}).ValidateConfig(ctx, frameworkresource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schema, Raw: state.Raw}}, &resp)
			require.Equal(t, [2]int{test.errors, test.warnings}, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, resp.Diagnostics)
			for _, diagnostic := range resp.Diagnostics.Warnings() {
				// A diagnostic with a path makes Terraform print that line of the configuration, and the credential is a secret.
				_, hasPath := diagnostic.(diag.DiagnosticWithPath)
				require.False(t, hasPath, "%s carries a path", diagnostic.Summary())
			}
		})
	}
}

func TestNpmFeedURIValidator(t *testing.T) {
	attributes := schemas.NpmFeedSchema{}.GetResourceSchema().Attributes
	uri := attributes["feed_uri"].(schema.StringAttribute)
	require.NotEmpty(t, uri.Validators)
	require.NotEmpty(t, uri.Description, "the schema must describe the attribute")

	values := map[string]string{
		"registry root": "https://registry.example.com/npm", "trailing slash": "https://registry.example.com/npm/",
		"padded": " https://registry.example.com/npm ", "sub path": "https://example.org/nexus/repository/npm-public",
		"not a uri": "not a uri", "empty": "", "relative": "/npm", "query": "https://registry.example.com/npm?x=1",
		"fragment": "https://registry.example.com/npm#f", "file scheme": "file:///srv/registry",
		"ftp scheme": "ftp://registry.example.org/npm", "javascript scheme": "javascript:alert(1)",
		"userinfo": "https://user:pass@registry.example.org/npm",
	}
	for label, expected := range map[string][2]int{
		"registry root": {0, 0}, "trailing slash": {0, 0}, "padded": {0, 0}, "sub path": {0, 0},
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

// The server stores a date-only text, a time-only text and an impossible date as it is, and rewrites the rest, so
// the validator refuses only the texts the OctopusDate regular expression matches.
func TestNpmFeedSecretDateValidator(t *testing.T) {
	attributes := schemas.NpmFeedSchema{}.GetResourceSchema().Attributes
	password := attributes["password"].(schema.StringAttribute)
	require.NotEmpty(t, password.Validators)

	values := map[string]string{
		"iso zulu": "2024-01-01T00:00:00Z", "iso offset": "2024-01-01T00:00:00+01:00",
		"iso with millis": "2024-01-01T00:00:00.123Z", "epoch": "/Date(1704067200000)/",
		"impossible date": "2024-13-45T00:00:00Z", "date only": "2024-01-01",
		"time only": "00:00:00", "us date": "01/01/2024", "plain credential": "Password01!",
		"empty": "",
	}
	for label, expected := range map[string][2]int{
		"iso zulu": {1, 0}, "iso offset": {1, 0}, "iso with millis": {1, 0}, "epoch": {1, 0},
		"impossible date": {1, 0}, "date only": {0, 0}, "time only": {0, 0}, "us date": {0, 0},
		"plain credential": {0, 0}, "empty": {1, 0}, "null": {0, 0}, "unknown": {0, 0},
	} {
		t.Run(label, func(t *testing.T) {
			value := types.StringValue(values[label])
			switch label {
			case "null":
				value = types.StringNull()
			case "unknown":
				value = types.StringUnknown()
			}
			resp := validator.StringResponse{}
			for _, v := range password.Validators {
				v.ValidateString(context.Background(), validator.StringRequest{ConfigValue: value}, &resp)
			}
			require.Equal(t, expected, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, resp.Diagnostics)
		})
	}
}

func TestNpmFeedNameValidator(t *testing.T) {
	attributes := schemas.NpmFeedSchema{}.GetResourceSchema().Attributes
	name := attributes["name"].(schema.StringAttribute)
	require.NotEmpty(t, name.Validators)
	require.NotEmpty(t, name.Description, "the schema must describe the attribute")

	values := map[string]string{
		"plain": "my-feed_1.2,3#4", "44 characters": strings.Repeat("a", 44), "45 characters": strings.Repeat("a", 45),
		// 𠮷 is outside the BMP, so it counts as two UTF-16 code units, the way Octopus counts them.
		"44 UTF-16 units": strings.Repeat("𠮷", 22), "46 UTF-16 units": strings.Repeat("𠮷", 23),
		"slash": "a/b", "brace": "a{b}", "colon": "a:b", "control character": "a\x01b",
		"dotdot": "..", "dot inside": "a.b", "empty": "",
	}
	for label, expected := range map[string][2]int{
		"plain": {0, 0}, "44 characters": {0, 0}, "45 characters": {1, 0},
		"44 UTF-16 units": {0, 0}, "46 UTF-16 units": {1, 0},
		"slash": {1, 0}, "brace": {1, 0}, "colon": {1, 0}, "control character": {1, 0},
		"dotdot": {1, 0}, "dot inside": {0, 0}, "empty": {1, 0}, "unknown skipped": {0, 0},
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
