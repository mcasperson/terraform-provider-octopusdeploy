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

const gitHubFeedType = "octopusdeploy_github_repository_feed"

func gitHubFeedHCL(name, body string) string {
	return fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"https://api.github.com\"\n %s\n}\n", gitHubFeedType, name, body)
}

func addGitHubFeed(t *testing.T, name, username, password string) string {
	t.Helper()
	feed, err := feeds.NewGitHubRepositoryFeed(name)
	require.NoError(t, err)
	feed.FeedURI = "https://api.github.com"
	feed.DownloadAttempts, feed.DownloadRetryBackoffSeconds = 5, 10
	feed.Username = username
	if password != "" {
		feed.Password = core.NewSensitiveValue(password)
	}
	created, err := feeds.Add(octoClient, feed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
	return created.GetID()
}

func gitHubFeedHoldsPassword(t *testing.T, id string, expected bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		password, _ := feedDocument(t, id, nil)["Password"].(map[string]any)
		if password["HasValue"] != expected {
			return fmt.Errorf("Octopus holds a password: %v", feedDocument(t, id, nil)["Password"])
		}
		return nil
	}
}

// Octopus clears the password of a GitHub feed on any update that names no new one, so an update of an imported
// feed - whose password Terraform cannot read - removed the credentials the feed authenticates with.
func TestAccGitHubFeedKeepsAPasswordItDoesNotKnow(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addGitHubFeed(t, name, "imported-user", "imported-secret")
	body := "username = \"imported-user\""
	feedTest(t, name,
		resource.TestStep{Config: gitHubFeedHCL(name, body), ResourceName: gitHubFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true},
		// The password is missing from the plan of an imported feed, and the update must keep the one Octopus holds.
		resource.TestStep{Config: gitHubFeedHCL(name+"2", body), Check: gitHubFeedHoldsPassword(t, id, true)},
		// A password named by the configuration is still written.
		resource.TestStep{Config: gitHubFeedHCL(name+"3", body+"\npassword = \"from-config\""), Check: gitHubFeedHoldsPassword(t, id, true)},
		// A password removed from the configuration is cleared, as everywhere else.
		resource.TestStep{Config: gitHubFeedHCL(name+"4", body), Check: gitHubFeedHoldsPassword(t, id, false)},
	)
}

// A password removed in Octopus was invisible: the state kept the configured one, so the feed authenticated with a
// password Octopus no longer held and no plan showed it.
func TestAccGitHubFeedRemovedPasswordIsPlannedAgain(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	body := "username = \"a\"\npassword = \"b\""
	feedTest(t, name,
		resource.TestStep{Config: gitHubFeedHCL(name, body), Check: feedStringID(gitHubFeedType, &id)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["Password"] = map[string]any{"HasValue": false} })
			},
			Config:           gitHubFeedHCL(name, body),
			ConfigPlanChecks: feedAction(gitHubFeedType, plancheck.ResourceActionUpdate),
			// The check reads the ID when it runs: gitHubFeedHoldsPassword captures it by value at the moment it is
			// called, and this step is built before the first step has stored the ID.
			Check: func(*terraform.State) error { return gitHubFeedHoldsPassword(t, id, true)(nil) },
		},
		resource.TestStep{Config: gitHubFeedHCL(name, body), ConfigPlanChecks: feedAction(gitHubFeedType, plancheck.ResourceActionNoop)},
	)
}

// Each of these was stored although the feed can never work, or ended the apply with an inconsistent result.
func TestAccGitHubFeedRefusesWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(resourceName, body string) string {
		return fmt.Sprintf("resource %q \"test\" {\n name = %q\n %s\n}\n", gitHubFeedType, resourceName, body)
	}
	steps := []resource.TestStep{
		{Config: config(name, "feed_uri = \"https://api.github.com\"\npackage_acquisition_location_options = [\"AzureWebApp\"]"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		{Config: config(name, "feed_uri = \"https://api.github.com\"\npackage_acquisition_location_options = [\"ExecutionTarget\"]"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		{Config: config(name, "feed_uri = \"https://api.github.com\"\npackage_acquisition_location_options = [\"ExecutionTarget\", \"Server\"]"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		{Config: config(name, "feed_uri = \"not a uri\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(name, "feed_uri = \"\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(name, "feed_uri = \"https://api.github.com?x=1\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`query\s+or\s+a\s+fragment`)},
		{Config: config(name, "feed_uri = \"https://api.github.com#frag\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`query\s+or\s+a\s+fragment`)},
		{Config: config(strings.Repeat("a", 45), "feed_uri = \"https://api.github.com\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`length\s+must\s+be\s+at\s+most\s+44`)},
		{Config: config(name, "feed_uri = \"https://api.github.com\"\nusername = \"a\"\n")},
	}
	feedTest(t, name, steps...)
}

// Each of these applies and converges, but the feed can never download a package, or authenticates in a shape GitHub
// refuses. The acceptance framework cannot read a diagnostic, so the warnings themselves are checked in
// TestGitHubFeedCredentialDiagnostics; here the configurations at least converge.
func TestAccGitHubFeedWarnsAboutWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	for label, config := range map[string]string{
		"file uri":           fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"file:///srv/packages\"\n}\n", gitHubFeedType, name),
		"userinfo uri":       fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"https://user:pass@api.github.com\"\n}\n", gitHubFeedType, name),
		"user no password":   gitHubFeedHCL(name, "username = \"a\"\n"),
		"non-ascii password": gitHubFeedHCL(name, "username = \"a\"\npassword = \"pässwörd\"\n"),
	} {
		t.Run(label, func(t *testing.T) {
			feedTest(t, name, resource.TestStep{Config: config}, resource.TestStep{Config: config, ConfigPlanChecks: feedAction(gitHubFeedType, plancheck.ResourceActionNoop)})
		})
	}
}

// The address is trimmed by Octopus and the configured spelling is kept, and a change made in Octopus is planned.
func TestAccGitHubFeedFeedURIConverges(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	padded := fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \" https://api.github.com \"\n}\n", gitHubFeedType, name)
	feedTest(t, name,
		resource.TestStep{Config: padded, Check: feedStringID(gitHubFeedType, &id)},
		// The configured spelling is kept, so the plan is empty.
		resource.TestStep{Config: padded, ConfigPlanChecks: feedAction(gitHubFeedType, plancheck.ResourceActionNoop)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["FeedUri"] = "https://ghe.example.com/api/v3" })
			},
			Config:           padded,
			ConfigPlanChecks: feedAction(gitHubFeedType, plancheck.ResourceActionUpdate),
			Check: func(*terraform.State) error {
				if value := feedDocument(t, id, nil)["FeedUri"]; value != "https://api.github.com" {
					return fmt.Errorf("Octopus holds %v", value)
				}
				return nil
			},
		},
		resource.TestStep{Config: padded, ConfigPlanChecks: feedAction(gitHubFeedType, plancheck.ResourceActionNoop)},
	)
}

func TestGitHubFeedCredentialDiagnostics(t *testing.T) {
	ctx := context.Background()
	schema := schemas.GitHubRepositoryFeedSchema{}.GetResourceSchema()
	null, unknown := types.StringNull(), types.StringUnknown()
	value, nonASCII, blank := types.StringValue("a"), types.StringValue("päss"), types.StringValue(" ")
	token := types.StringValue("ghp_token")

	for label, test := range map[string]struct {
		username, password types.String
		errors, warnings   int
	}{
		"user and token":           {value, token, 0, 0},
		"token only":               {null, token, 0, 0},
		"user, no password":        {value, null, 0, 1},
		"user, blank password":     {value, blank, 0, 1},
		"user, unknown password":   {value, unknown, 0, 0},
		"unknown user":             {unknown, token, 0, 0},
		"non-ascii password":       {null, nonASCII, 0, 1},
		"non-ascii user and token": {nonASCII, token, 0, 1},
		"non-ascii both":           {nonASCII, nonASCII, 0, 2},
		"nothing":                  {null, null, 0, 0},
	} {
		t.Run(label, func(t *testing.T) {
			state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
			require.Empty(t, state.SetAttribute(ctx, path.Root("username"), test.username))
			require.Empty(t, state.SetAttribute(ctx, path.Root("password"), test.password))

			var resp frameworkresource.ValidateConfigResponse
			(&githubRepositoryFeedTypeResource{}).ValidateConfig(ctx, frameworkresource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schema, Raw: state.Raw}}, &resp)
			require.Equal(t, [2]int{test.errors, test.warnings}, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, resp.Diagnostics)
			for _, diagnostic := range resp.Diagnostics.Warnings() {
				// A diagnostic with a path makes Terraform print that line of the configuration, and the password is a secret.
				_, hasPath := diagnostic.(diag.DiagnosticWithPath)
				require.False(t, hasPath, "%s carries a path", diagnostic.Summary())
			}
		})
	}
}

func TestGitHubFeedURIValidator(t *testing.T) {
	attributes := schemas.GitHubRepositoryFeedSchema{}.GetResourceSchema().Attributes
	uri := attributes["feed_uri"].(schema.StringAttribute)
	require.NotEmpty(t, uri.Validators)
	require.NotEmpty(t, uri.Description, "the schema must describe the attribute")

	values := map[string]string{
		"github api": "https://api.github.com", "ghe path": "https://ghe.example.com/api/v3",
		"trailing slash": "https://api.github.com/", "padded": " https://api.github.com ",
		"not a uri": "not a uri", "empty": "", "relative": "/repos/x", "query": "https://api.github.com?x=1",
		"fragment": "https://api.github.com#f", "file scheme": "file:///srv/packages", "ftp scheme": "ftp://example.com",
		"userinfo": "https://user:pass@api.github.com",
	}
	for label, expected := range map[string][2]int{
		"github api": {0, 0}, "ghe path": {0, 0}, "trailing slash": {0, 0}, "padded": {0, 0},
		"not a uri": {1, 0}, "empty": {1, 0}, "relative": {1, 0}, "query": {1, 0}, "fragment": {1, 0},
		"file scheme": {0, 1}, "ftp scheme": {0, 1}, "userinfo": {0, 1}, "unknown skipped": {0, 0},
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
