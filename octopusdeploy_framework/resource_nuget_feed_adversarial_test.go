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
	nugetFeedType = "octopusdeploy_nuget_feed"
	nugetFeedURI  = "https://example.org/nuget"
)

func nugetFeedConfig(name, body string) string {
	return fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = %q\n %s\n}\n", nugetFeedType, name, nugetFeedURI, body)
}

func addNugetFeed(t *testing.T, name, username, password string) string {
	t.Helper()
	feed, err := feeds.NewNuGetFeed(name, nugetFeedURI)
	require.NoError(t, err)
	// NuGetFeed does not shadow the credentials pair, so the embedded fields are the ones the client sends.
	feed.Username = username
	if password != "" {
		feed.Password = core.NewSensitiveValue(password)
	}
	created, err := feeds.Add(octoClient, feed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
	return created.GetID()
}

func nugetFeedHoldsPassword(t *testing.T, id string, expected bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		password, _ := feedDocument(t, id, nil)["Password"].(map[string]any)
		if password["HasValue"] != expected {
			return fmt.Errorf("Octopus holds a password: %v", feedDocument(t, id, nil)["Password"])
		}
		return nil
	}
}

// Octopus clears the password of a NuGet feed on an update that names no new one, so an update of an imported
// feed - whose password Terraform cannot read - removed the credentials the feed authenticates with.
func TestAccNuGetFeedKeepsAPasswordItDoesNotKnow(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addNugetFeed(t, name, "imported-user", "imported-secret")
	body := "username = \"imported-user\""
	feedTest(t, name,
		resource.TestStep{Config: nugetFeedConfig(name, body), ResourceName: nugetFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true},
		// The password is missing from the plan of an imported feed, and the update must keep the one Octopus holds.
		resource.TestStep{Config: nugetFeedConfig(name+"2", body), Check: nugetFeedHoldsPassword(t, id, true)},
		// A password named by the configuration is still written.
		resource.TestStep{Config: nugetFeedConfig(name+"3", body+"\npassword = \"from-config\""), Check: nugetFeedHoldsPassword(t, id, true)},
		// A password removed from the configuration is cleared, as everywhere else.
		resource.TestStep{Config: nugetFeedConfig(name+"4", body), Check: nugetFeedHoldsPassword(t, id, false)},
	)
}

// A password removed in Octopus was invisible: the state kept the configured one, so no plan showed the feed
// reaching the server anonymously.
func TestAccNuGetFeedRemovedPasswordIsPlannedAgain(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	body := "username = \"a\"\npassword = \"b\""
	feedTest(t, name,
		resource.TestStep{Config: nugetFeedConfig(name, body), Check: feedStringID(nugetFeedType, &id)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["Password"] = map[string]any{"HasValue": false} })
			},
			Config:           nugetFeedConfig(name, body),
			ConfigPlanChecks: feedAction(nugetFeedType, plancheck.ResourceActionUpdate),
			// The check reads the ID when it runs: nugetFeedHoldsPassword captures it by value at the moment it is
			// called, and this step is built before the first step has stored the ID.
			Check: func(*terraform.State) error { return nugetFeedHoldsPassword(t, id, true)(nil) },
		},
		resource.TestStep{Config: nugetFeedConfig(name, body), ConfigPlanChecks: feedAction(nugetFeedType, plancheck.ResourceActionNoop)},
	)
}

// Each of these was stored although the feed can never work, or ended the apply with an inconsistent result.
func TestAccNuGetFeedRefusesWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(resourceName, body string) string {
		return fmt.Sprintf("resource %q \"test\" {\n name = %q\n %s\n}\n", nugetFeedType, resourceName, body)
	}
	steps := []resource.TestStep{
		// Octopus ignores what is sent for the acquisition locations and always answers ["Server", "ExecutionTarget"].
		{Config: config(name, fmt.Sprintf("feed_uri = %q\npackage_acquisition_location_options = [\"Server\"]", nugetFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		{Config: config(name, fmt.Sprintf("feed_uri = %q\npackage_acquisition_location_options = [\"ExecutionTarget\"]", nugetFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		{Config: config(name, fmt.Sprintf("feed_uri = %q\npackage_acquisition_location_options = [\"NotAcquired\", \"ExecutionTarget\", \"Server\"]", nugetFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		// The server answers the fixed list in its own order, so another order ends the apply with an inconsistent result.
		{Config: config(name, fmt.Sprintf("feed_uri = %q\npackage_acquisition_location_options = [\"ExecutionTarget\", \"Server\"]", nugetFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		// The server refuses a name of more than 44 characters and one that is not a valid path segment.
		{Config: config(strings.Repeat("a", 45), fmt.Sprintf("feed_uri = %q\n", nugetFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`at\s+most\s+44`)},
		{Config: config("a/b", fmt.Sprintf("feed_uri = %q\n", nugetFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`invalid\s+characters`)},
		{Config: config("..", fmt.Sprintf("feed_uri = %q\n", nugetFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`resolves\s+to\s+the\s+current\s+or\s+parent\s+directory`)},
		{Config: config(" . ", fmt.Sprintf("feed_uri = %q\n", nugetFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`resolves\s+to\s+the\s+current\s+or\s+parent\s+directory`)},
		{Config: config("a{b}", fmt.Sprintf("feed_uri = %q\n", nugetFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`invalid\s+characters`)},
		// The server refuses an empty address, one it cannot parse, and one whose white space hides the http prefix.
		{Config: config(name, "feed_uri = \"not a uri\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(name, "feed_uri = \"\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(name, "feed_uri = \"example.org/nuget\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(name, fmt.Sprintf("feed_uri = %q\n", " "+nugetFeedURI+" ")), PlanOnly: true, ExpectError: regexp.MustCompile(`surrounding\s+white\s+space`)},
		// Octopus appends the v2 and v3 paths it uses for discovery to the address, so a query or a fragment
		// swallows them.
		{Config: config(name, fmt.Sprintf("feed_uri = %q\n", nugetFeedURI+"?x=1")), PlanOnly: true, ExpectError: regexp.MustCompile(`query\s+or\s+a\s+fragment`)},
		{Config: config(name, fmt.Sprintf("feed_uri = %q\n", nugetFeedURI+"#frag")), PlanOnly: true, ExpectError: regexp.MustCompile(`query\s+or\s+a\s+fragment`)},
		// Octopus reads a credential that looks like a date as a date and stores it in another form, which ended
		// the apply with an inconsistent result.
		{Config: config(name, fmt.Sprintf("feed_uri = %q\nusername = \"2024-01-01T00:00:00Z\"\n", nugetFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`looks\s+like\s+a\s+date`)},
		{Config: config(name, fmt.Sprintf("feed_uri = %q\npassword = \"2024-01-01T00:00:00Z\"\n", nugetFeedURI)), PlanOnly: true, ExpectError: regexp.MustCompile(`looks\s+like\s+a\s+date`)},
		// Octopus refuses credentials with an address that is not an HTTP address, whatever the server allows.
		{Config: config(name, "feed_uri = \"/srv/nuget\"\nusername = \"a\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`need\s+an\s+HTTP\s+feed\s+address`)},
		{Config: config(name, "feed_uri = \"/srv/nuget\"\npassword = \"b\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`need\s+an\s+HTTP\s+feed\s+address`)},
		// A valid configuration still applies, so a refusal above is not the last word.
		{Config: config(name, fmt.Sprintf("feed_uri = %q\nusername = \"a\"\npassword = \"b\"\n", nugetFeedURI))},
	}
	feedTest(t, name, steps...)
}

// Each of these applies and converges, but Octopus ignores the credential or cannot request the address, so the
// feed can never download a package from a server that requires authentication. A local or SMB address is not
// one of them here: the server refuses one unless it allows feeds with such paths, which is off by default, so
// those shapes are checked in TestNuGetFeedURIValidator instead. The acceptance framework cannot read a
// diagnostic, so the warnings themselves are checked in TestNuGetFeedCredentialDiagnostics and
// TestNuGetFeedURIValidator; here the configurations at least converge.
func TestAccNuGetFeedWarnsAboutWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	for label, config := range map[string]string{
		"userinfo uri":     fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"https://user:pass@example.org/nuget\"\n}\n", nugetFeedType, name),
		"user no password": nugetFeedConfig(name, "username = \"a\"\n"),
		"blank username":   nugetFeedConfig(name, "username = \" \"\npassword = \"b\"\n"),
		"password no user": nugetFeedConfig(name, "password = \"b\"\n"),
	} {
		t.Run(label, func(t *testing.T) {
			feedTest(t, name, resource.TestStep{Config: config}, resource.TestStep{Config: config, ConfigPlanChecks: feedAction(nugetFeedType, plancheck.ResourceActionNoop)})
		})
	}
}

// The name and the username are stored as Octopus writes them - it trims neither - so the configured spelling is
// kept and the plan is empty, and a change made in Octopus is planned.
func TestAccNuGetFeedKeepsTheConfiguredSpelling(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	padded := fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = %q\n username = \"  user  \"\n download_retry_backoff_seconds = 0\n download_attempts = 1\n}\n", nugetFeedType, "  "+name+"  ", nugetFeedURI)
	feedTest(t, name,
		resource.TestStep{Config: padded, Check: feedStringID(nugetFeedType, &id)},
		// The configured spellings are kept, so the plan is empty.
		resource.TestStep{Config: padded, ConfigPlanChecks: feedAction(nugetFeedType, plancheck.ResourceActionNoop)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["FeedUri"] = "https://example.org/other" })
			},
			Config:           padded,
			ConfigPlanChecks: feedAction(nugetFeedType, plancheck.ResourceActionUpdate),
			Check: func(*terraform.State) error {
				// The apply writes the configured address back, so Octopus holds it again.
				if value := feedDocument(t, id, nil)["FeedUri"]; value != nugetFeedURI {
					return fmt.Errorf("Octopus holds %v", value)
				}
				return nil
			},
		},
		resource.TestStep{Config: padded, ConfigPlanChecks: feedAction(nugetFeedType, plancheck.ResourceActionNoop)},
	)
}

func TestNuGetFeedCredentialDiagnostics(t *testing.T) {
	ctx := context.Background()
	schema := schemas.NugetFeedSchema{}.GetResourceSchema()
	null, unknown := types.StringNull(), types.StringUnknown()
	value, blank := types.StringValue("a"), types.StringValue(" ")
	httpURI, localURI, unknownURI := types.StringValue(nugetFeedURI), types.StringValue("/srv/nuget"), types.StringUnknown()

	for label, test := range map[string]struct {
		username, password, uri types.String
		errors, warnings        int
	}{
		// An HTTP address, with the credentials in every shape the plan can know.
		"user and password":       {value, value, httpURI, 0, 0},
		"password only":           {null, value, httpURI, 0, 1},
		"user, no password":       {value, null, httpURI, 0, 1},
		"user, blank password":    {value, blank, httpURI, 0, 1},
		"user, unknown password":  {value, unknown, httpURI, 0, 0},
		"unknown user":            {unknown, value, httpURI, 0, 0},
		"blank user, password":    {blank, value, httpURI, 0, 1},
		"blank user, no password": {blank, null, httpURI, 0, 1},
		"nothing":                 {null, null, httpURI, 0, 0},
		"user, unknown uri":       {value, null, unknownURI, 0, 1},
		// Octopus refuses credentials with an address that is not an HTTP address, whatever their shape, and the
		// credential shapes do not matter once the feed cannot be created.
		"local, user":          {value, null, localURI, 1, 0},
		"local, user and pass": {value, value, localURI, 1, 0},
		"local, blank user":    {blank, value, localURI, 1, 0},
		"local, password":      {null, value, localURI, 1, 0},
		"local, nothing":       {null, null, localURI, 0, 0},
		"local, unknown user":  {unknown, value, localURI, 1, 0},
	} {
		t.Run(label, func(t *testing.T) {
			state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
			require.Empty(t, state.SetAttribute(ctx, path.Root("username"), test.username))
			require.Empty(t, state.SetAttribute(ctx, path.Root("password"), test.password))
			require.Empty(t, state.SetAttribute(ctx, path.Root("feed_uri"), test.uri))

			var resp frameworkresource.ValidateConfigResponse
			(&nugetFeedTypeResource{}).ValidateConfig(ctx, frameworkresource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schema, Raw: state.Raw}}, &resp)
			require.Equal(t, [2]int{test.errors, test.warnings}, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, resp.Diagnostics)
			for _, diagnostic := range append(resp.Diagnostics.Errors(), resp.Diagnostics.Warnings()...) {
				// A diagnostic with a path makes Terraform print that line of the configuration, and a credential is a secret.
				_, hasPath := diagnostic.(diag.DiagnosticWithPath)
				require.False(t, hasPath, "%s carries a path", diagnostic.Summary())
			}
		})
	}
}

func TestNuGetFeedURIValidator(t *testing.T) {
	attributes := schemas.NugetFeedSchema{}.GetResourceSchema().Attributes
	uri := attributes["feed_uri"].(schema.StringAttribute)
	require.NotEmpty(t, uri.Validators)
	require.NotEmpty(t, uri.Description, "the schema must describe the attribute")

	values := map[string]string{
		"registry root": nugetFeedURI, "trailing slash": nugetFeedURI + "/", "uppercase scheme": strings.ToUpper(nugetFeedURI),
		"sub path": nugetFeedURI + "/index.json", "padded": " " + nugetFeedURI + " ",
		"not a uri": "not a uri", "empty": "", "blank": "   ", "relative": "/nuget",
		"unc": "\\\\server\\share\\nuget", "single backslash": "\\server\\share", "drive path": "C:/feeds",
		"file scheme": "file:///srv/nuget", "ftp scheme": "ftp://example.org/nuget", "oci scheme": "oci://example.org",
		"scheme, no authority": "foo:bar", "query": nugetFeedURI + "?x=1", "fragment": nugetFeedURI + "#f",
		"no host": "https://", "space in host": "http://exa mple.org",
		"userinfo": "https://user:pass@example.org/nuget",
	}
	for label, expected := range map[string][2]int{
		"registry root": {0, 0}, "trailing slash": {0, 0}, "uppercase scheme": {0, 0}, "sub path": {0, 0},
		"padded": {1, 0}, "not a uri": {1, 0}, "empty": {1, 0}, "blank": {1, 0},
		"relative": {0, 1}, "unc": {0, 1}, "single backslash": {1, 0}, "drive path": {0, 1},
		"file scheme": {0, 1}, "ftp scheme": {0, 1}, "oci scheme": {0, 1}, "scheme, no authority": {0, 1},
		"query": {1, 0}, "fragment": {1, 0}, "no host": {1, 0}, "space in host": {1, 0},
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
func TestNuGetFeedSecretDateValidator(t *testing.T) {
	attributes := schemas.NugetFeedSchema{}.GetResourceSchema().Attributes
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

func TestNuGetFeedNameValidator(t *testing.T) {
	attributes := schemas.NugetFeedSchema{}.GetResourceSchema().Attributes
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
