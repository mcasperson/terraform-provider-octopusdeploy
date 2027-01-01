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

const pyPiFeedType = "octopusdeploy_pypi_feed"

func pyPiFeedHCL(name, body string) string {
	return fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"https://pypi.example.org/simple\"\n %s\n}\n", pyPiFeedType, name, body)
}

func addPyPiFeed(t *testing.T, name, username, password string) string {
	t.Helper()
	feed, err := feeds.NewPyPiFeed(name, "https://pypi.example.org/simple")
	require.NoError(t, err)
	feed.DownloadAttempts, feed.DownloadRetryBackoffSeconds = 5, 10
	feed.Username = username
	if password != "" {
		feed.Password = core.NewSensitiveValue(password)
		feed.SetPassword(feed.Password)
	}
	created, err := feeds.Add(octoClient, feed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
	return created.GetID()
}

func pyPiFeedHoldsPassword(t *testing.T, id string, expected bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		password, _ := feedDocument(t, id, nil)["Password"].(map[string]any)
		if password["HasValue"] != expected {
			return fmt.Errorf("Octopus holds a password: %v", feedDocument(t, id, nil)["Password"])
		}
		return nil
	}
}

// Octopus clears the password of a PyPI feed on any update that names no new one, so an update of an imported
// feed - whose password Terraform cannot read - removed the credentials the feed authenticates with.
func TestAccPyPiFeedKeepsAPasswordItDoesNotKnow(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addPyPiFeed(t, name, "imported-user", "imported-secret")
	body := "username = \"imported-user\""
	feedTest(t, name,
		resource.TestStep{Config: pyPiFeedHCL(name, body), ResourceName: pyPiFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true},
		// The password is missing from the plan of an imported feed, and the update must keep the one Octopus holds.
		resource.TestStep{Config: pyPiFeedHCL(name+"2", body), Check: pyPiFeedHoldsPassword(t, id, true)},
		// A password named by the configuration is still written.
		resource.TestStep{Config: pyPiFeedHCL(name+"3", body+"\npassword = \"from-config\""), Check: pyPiFeedHoldsPassword(t, id, true)},
		// A password removed from the configuration is cleared, as everywhere else.
		resource.TestStep{Config: pyPiFeedHCL(name+"4", body), Check: pyPiFeedHoldsPassword(t, id, false)},
	)
}

// A password removed in Octopus was invisible: the state kept the configured one, so the feed authenticated with a
// password Octopus no longer held and no plan showed it.
func TestAccPyPiFeedRemovedPasswordIsPlannedAgain(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	body := "username = \"a\"\npassword = \"b\""
	feedTest(t, name,
		resource.TestStep{Config: pyPiFeedHCL(name, body), Check: feedStringID(pyPiFeedType, &id)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["Password"] = map[string]any{"HasValue": false} })
			},
			Config:           pyPiFeedHCL(name, body),
			ConfigPlanChecks: feedAction(pyPiFeedType, plancheck.ResourceActionUpdate),
			Check:            func(*terraform.State) error { return pyPiFeedHoldsPassword(t, id, true)(nil) },
		},
		resource.TestStep{Config: pyPiFeedHCL(name, body), ConfigPlanChecks: feedAction(pyPiFeedType, plancheck.ResourceActionNoop)},
	)
}

// Moving an imported feed to another server, or another username, would send the password Octopus holds
// somewhere Terraform does not know it belongs.
func TestAccPyPiFeedRefusesMovingAnUnknownPassword(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addPyPiFeed(t, name, "imported-user", "imported-secret")
	feedTest(t, name,
		resource.TestStep{Config: pyPiFeedHCL(name, "username = \"imported-user\""), ResourceName: pyPiFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true},
		resource.TestStep{Config: fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"https://other.example.org/simple\"\n username = \"imported-user\"\n}\n", pyPiFeedType, name+"2"), ExpectError: regexp.MustCompile(`would use it with the new feed_uri`)},
		resource.TestStep{Config: pyPiFeedHCL(name+"3", "username = \"other-user\""), ExpectError: regexp.MustCompile(`would use it with the new username`)},
		// Naming the password makes the move explicit.
		resource.TestStep{Config: fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \"https://other.example.org/simple\"\n username = \"imported-user\"\n password = \"from-config\"\n}\n", pyPiFeedType, name+"4"), Check: pyPiFeedHoldsPassword(t, id, true)},
	)
}

// Each of these was stored although the feed can never work, or ended the apply with an error a client cannot act on.
func TestAccPyPiFeedRefusesWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(resourceName, body string) string {
		return fmt.Sprintf("resource %q \"test\" {\n name = %q\n %s\n}\n", pyPiFeedType, resourceName, body)
	}
	steps := []resource.TestStep{
		{Config: config(name, "feed_uri = \"https://pypi.example.org/simple\"\npackage_acquisition_location_options = [\"Server\"]"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		{Config: config(name, "feed_uri = \"https://pypi.example.org/simple\"\npackage_acquisition_location_options = [\"ExecutionTarget\", \"Server\"]"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+package\s+acquisition\s+locations`)},
		{Config: config(name, "feed_uri = \"not a uri\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(name, "feed_uri = \"\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(name, "feed_uri = \"/simple/\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(name, "feed_uri = \"https:///simple\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(name, "feed_uri = \"https://pypi.example.org/simple?x=1\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(name, "feed_uri = \"https://pypi.example.org/simple#frag\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid\s+URL`)},
		{Config: config(strings.Repeat("a", 45), "feed_uri = \"https://pypi.example.org/simple\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`more than 44`)},
		{Config: config("a/b", "feed_uri = \"https://pypi.example.org/simple\"\n"), PlanOnly: true, ExpectError: regexp.MustCompile(`Invalid Feed Name`)},
		{Config: config(name, "feed_uri = \"https://pypi.example.org/simple\"\nusername = \"a\"\n")},
	}
	feedTest(t, name, steps...)
}

// The address is trimmed by Octopus and the configured spelling is kept, and a change made in Octopus is planned.
func TestAccPyPiFeedFeedURIConverges(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	padded := fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = \" https://pypi.example.org/simple \"\n}\n", pyPiFeedType, name)
	feedTest(t, name,
		resource.TestStep{Config: padded, Check: feedStringID(pyPiFeedType, &id)},
		resource.TestStep{Config: padded, ConfigPlanChecks: feedAction(pyPiFeedType, plancheck.ResourceActionNoop)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["FeedUri"] = "https://other.example.org/simple" })
			},
			Config:           padded,
			ConfigPlanChecks: feedAction(pyPiFeedType, plancheck.ResourceActionUpdate),
			Check: func(*terraform.State) error {
				if value := feedDocument(t, id, nil)["FeedUri"]; value != "https://pypi.example.org/simple" {
					return fmt.Errorf("Octopus holds %v", value)
				}
				return nil
			},
		},
		resource.TestStep{Config: padded, ConfigPlanChecks: feedAction(pyPiFeedType, plancheck.ResourceActionNoop)},
	)
}

func TestPyPiFeedCredentialDiagnostics(t *testing.T) {
	ctx := context.Background()
	schema := schemas.PyPiFeedSchema{}.GetResourceSchema()
	null, unknown := types.StringNull(), types.StringUnknown()
	value, nonASCII, blank := types.StringValue("a"), types.StringValue("päss"), types.StringValue(" ")

	for label, test := range map[string]struct {
		username, password types.String
		errors, warnings   int
	}{
		"user and password":      {value, value, 0, 0},
		"password only":          {null, value, 0, 0},
		"user, no password":      {value, null, 0, 1},
		"user, blank password":   {value, blank, 0, 1},
		"user, unknown password": {value, unknown, 0, 0},
		"unknown user":           {unknown, value, 0, 0},
		"non-ascii password":     {null, nonASCII, 0, 1},
		"non-ascii both":         {nonASCII, nonASCII, 0, 2},
		"nothing":                {null, null, 0, 0},
	} {
		t.Run(label, func(t *testing.T) {
			state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
			require.Empty(t, state.SetAttribute(ctx, path.Root("username"), test.username))
			require.Empty(t, state.SetAttribute(ctx, path.Root("password"), test.password))

			var resp frameworkresource.ValidateConfigResponse
			(&pyPiFeedTypeResource{}).ValidateConfig(ctx, frameworkresource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schema, Raw: state.Raw}}, &resp)
			require.Equal(t, [2]int{test.errors, test.warnings}, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, resp.Diagnostics)
			for _, diagnostic := range resp.Diagnostics.Warnings() {
				_, hasPath := diagnostic.(diag.DiagnosticWithPath)
				require.False(t, hasPath, "%s carries a path", diagnostic.Summary())
			}
		})
	}
}

func TestPyPiFeedURIValidator(t *testing.T) {
	attributes := schemas.PyPiFeedSchema{}.GetResourceSchema().Attributes
	uri := attributes["feed_uri"].(schema.StringAttribute)
	require.NotEmpty(t, uri.Validators)
	require.NotEmpty(t, uri.Description, "the schema must describe the attribute")

	values := map[string]string{
		"pypi": "https://pypi.example.org/simple", "trailing slash": "https://pypi.example.org/simple/",
		"padded": " https://pypi.example.org/simple ", "not a uri": "not a uri", "empty": "", "relative": "/simple/",
		"no host": "https:///simple", "query": "https://pypi.example.org/simple?x=1",
		"fragment": "https://pypi.example.org/simple#f", "ftp scheme": "ftp://example.com",
		"userinfo": "https://user:pass@pypi.example.org/simple",
	}
	for label, expected := range map[string][2]int{
		"pypi": {0, 0}, "trailing slash": {0, 0}, "padded": {0, 0},
		"not a uri": {1, 0}, "empty": {1, 0}, "relative": {1, 0}, "no host": {1, 0}, "query": {1, 0}, "fragment": {1, 0},
		"ftp scheme": {0, 1}, "userinfo": {0, 1}, "unknown skipped": {0, 0},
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
