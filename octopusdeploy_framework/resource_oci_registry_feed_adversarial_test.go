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

const ociRegistryFeedType = "octopusdeploy_oci_registry_feed"

const ociRegistryFeedURI = "oci://registry.example.org"

func ociRegistryFeedHCLWithURI(name, uri, body string) string {
	return fmt.Sprintf("resource %q \"test\" {\n  name  = %q\n  feed_uri = %q\n  %s\n}\n", ociRegistryFeedType, name, uri, body)
}

func ociRegistryFeedHCL(name, body string) string {
	return ociRegistryFeedHCLWithURI(name, ociRegistryFeedURI, body)
}

func addOCIRegistryFeed(t *testing.T, name, username, password string) string {
	t.Helper()
	feed, err := feeds.NewOCIRegistryFeed(name)
	require.NoError(t, err)
	feed.FeedURI = ociRegistryFeedURI
	feed.Username = username
	if password != "" {
		feed.Password = core.NewSensitiveValue(password)
	}
	created, err := feeds.Add(octoClient, feed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
	return created.GetID()
}

// ociRegistryFeedHoldsPassword takes the id by pointer because a step's id is often only known after an earlier step
// has applied; the check must read it then, not when the step is constructed.
func ociRegistryFeedHoldsPassword(t *testing.T, id *string, expected bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		answered := feedDocument(t, *id, nil)["Password"]
		password, _ := answered.(map[string]any)
		if password["HasValue"] != expected {
			return fmt.Errorf("Octopus holds a password: %v", answered)
		}
		return nil
	}
}

// Octopus clears the password of a feed on any modify that names none: the client sends {"HasValue": false} and
// FeedResourceMapper maps that to null. The first update of an imported feed - whose password Terraform cannot read -
// therefore removed the credential the feed authenticates with.
func TestAccOCIRegistryFeedKeepsAPasswordItDoesNotKnow(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addOCIRegistryFeed(t, name, "imported-user", "imported-secret")
	body := "username = \"imported-user\""
	feedTest(t, name,
		resource.TestStep{Config: ociRegistryFeedHCL(name, body), ResourceName: ociRegistryFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true},
		// The password is missing from the plan of an imported feed, and the update must keep the one Octopus holds.
		resource.TestStep{Config: ociRegistryFeedHCL(name+"2", body), Check: ociRegistryFeedHoldsPassword(t, &id, true)},
		// A password named by the configuration is still written.
		resource.TestStep{Config: ociRegistryFeedHCL(name+"3", body+"\n  password = \"from-config\""), Check: ociRegistryFeedHoldsPassword(t, &id, true)},
		// A password removed from the configuration is cleared, as everywhere else.
		resource.TestStep{Config: ociRegistryFeedHCL(name+"4", body), Check: ociRegistryFeedHoldsPassword(t, &id, false)},
	)
}

// A password removed in Octopus was invisible: the state kept the configured one, so the feed authenticated with a
// password Octopus no longer held and no plan showed it.
func TestAccOCIRegistryFeedRemovedPasswordIsPlannedAgain(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	body := "username = \"a\"\n  password = \"b\""
	feedTest(t, name,
		resource.TestStep{Config: ociRegistryFeedHCL(name, body), Check: feedStringID(ociRegistryFeedType, &id)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(document map[string]any) { document["Password"] = map[string]any{"HasValue": false} })
			},
			Config:           ociRegistryFeedHCL(name, body),
			ConfigPlanChecks: feedAction(ociRegistryFeedType, plancheck.ResourceActionUpdate),
			Check:            ociRegistryFeedHoldsPassword(t, &id, true),
		},
	)
}

// An update keeps a password neither the configuration nor the state names. Sending it to another registry would hand
// one registry's credential to another, so the plan warns and the update refuses it.
func TestAccOCIRegistryFeedRefusesToMoveAnUnknownPassword(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addOCIRegistryFeed(t, name, "imported-user", "imported-secret")
	body := "username = \"imported-user\"\n  lifecycle { ignore_changes = [password] }"
	other := "oci://other.example.org"
	feedTest(t, name,
		resource.TestStep{Config: ociRegistryFeedHCL(name, body), ResourceName: ociRegistryFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true},
		resource.TestStep{
			Config:      ociRegistryFeedHCLWithURI(name, other, body),
			ExpectError: regexp.MustCompile(`password that the plan does not name`),
		},
		// Naming the password allows the move, and keeping the same registry is not refused.
		resource.TestStep{Config: ociRegistryFeedHCLWithURI(name, other, "username = \"imported-user\"\n  password = \"named\"\n")},
		resource.TestStep{Config: ociRegistryFeedHCLWithURI(name+"2", other, "username = \"imported-user\"\n  password = \"named\"\n")},
	)
}

// Octopus stores an address it can never request, or one that names a different endpoint than the one written.
func TestAccOCIRegistryFeedRefusesAnUnusableAddress(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var steps []resource.TestStep
	for label, testCase := range map[string]struct {
		uri     string
		problem string
	}{
		"no scheme":   {"registry.example.org", `must be an absolute URL`},
		"http scheme": {"http://registry.example.org", `must start with "oci://"`},
		"https":       {"https://registry.example.org", `must start with "oci://"`},
		"no host":     {"oci://", `must name the host`},
		"credentials": {"oci://user:secret@registry.example.org", `must not carry credentials`},
		"query":       {"oci://registry.example.org?x=1", `cannot carry a query or a fragment`},
		"fragment":    {"oci://registry.example.org#f", `cannot carry a query or a fragment`},
	} {
		steps = append(steps, resource.TestStep{
			Config:      ociRegistryFeedHCLWithURI(name+"-"+label, testCase.uri, ""),
			ExpectError: regexp.MustCompile(testCase.problem),
		})
	}
	// A path Octopus puts after the /v2 it inserts, and a loopback address it requests over HTTPS, are warnings, so
	// they must still apply and converge. TestOCIRegistryFeedURIValidator asserts the warnings themselves.
	for label, uri := range map[string]string{"path": "oci://registry.example.org/harbor", "loopback": "oci://127.0.0.1:5000"} {
		steps = append(steps,
			resource.TestStep{Config: ociRegistryFeedHCLWithURI(name+"-"+label, uri, "username = \"a\"\n  password = \"b\"")},
			resource.TestStep{Config: ociRegistryFeedHCLWithURI(name+"-"+label+"2", uri, "username = \"a\"\n  password = \"b\"")},
		)
	}
	// An invalid configuration must not be the last one.
	steps = append(steps, resource.TestStep{Config: ociRegistryFeedHCL(name, "username = \"a\"\n  password = \"b\"")})
	feedTest(t, name, steps...)
}

// The name limit counts UTF-16 code units, so 𠮷 - one rune but two code units - reaches it sooner than its rune
// count suggests. A random base keeps the names unique between runs and lets CheckDestroy find the feed by it.
func TestAccOCIRegistryFeedRefusesAnOverlongName(t *testing.T) {
	t.Parallel()
	base := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	feedTest(t, base,
		resource.TestStep{Config: ociRegistryFeedHCL(base+strings.Repeat("a", 34), "")},                                                              // 44 code units, the limit
		resource.TestStep{Config: ociRegistryFeedHCL(base+strings.Repeat("a", 35), ""), ExpectError: regexp.MustCompile(`refuses more than 44`)},     // 45 code units
		resource.TestStep{Config: ociRegistryFeedHCL(base+strings.Repeat("a", 33)+"𠮷", ""), ExpectError: regexp.MustCompile(`refuses more than 44`)}, // 43 runes, 45 code units
		resource.TestStep{Config: ociRegistryFeedHCL(base+strings.Repeat("a", 32)+"𠮷", "")},                                                          // 42 runes, 44 code units, the limit
	)
}

// An address Octopus trims, and one whose scheme it rewrites, still have to converge on the configured spelling.
func TestAccOCIRegistryFeedKeepsTheConfiguredAddress(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	for _, uri := range []string{
		ociRegistryFeedURI, "  " + ociRegistryFeedURI + "  ", "OCI://registry.example.org",
		ociRegistryFeedURI + "/v2", ociRegistryFeedURI + "/v2/extra", "oci://localhost:5000",
	} {
		t.Run(uri, func(t *testing.T) {
			feedTest(t, name,
				resource.TestStep{Config: ociRegistryFeedHCLWithURI(name, uri, "username = \"a\"\n  password = \"b\"")},
				resource.TestStep{Config: ociRegistryFeedHCLWithURI(name+"2", uri, "username = \"a\"\n  password = \"b\"")},
			)
		})
	}
}

// Octopus encodes the credentials of an OCI feed as ASCII and does not trim them for this feed type, so white space
// and non-ASCII characters reach the registry changed. Neither can be shown in a diagnostic with a path.
func TestOCIRegistryFeedCredentialDiagnostics(t *testing.T) {
	ctx := context.Background()
	schema := schemas.OCIRegistryFeedSchema{}.GetResourceSchema()
	null, unknown := types.StringNull(), types.StringUnknown()
	value, nonASCII, padded := types.StringValue("a"), types.StringValue("päss"), types.StringValue(" a ")

	for label, test := range map[string]struct {
		username, password types.String
		errors, warnings   int
	}{
		"user and password":      {value, value, 0, 0},
		"password only":          {null, value, 0, 1},
		"user, no password":      {value, null, 0, 1},
		"user, unknown password": {value, unknown, 0, 0},
		"unknown user":           {unknown, value, 0, 0},
		"non-ascii password":     {null, nonASCII, 0, 2},
		"non-ascii user":         {nonASCII, value, 0, 1},
		"non-ascii both":         {nonASCII, nonASCII, 0, 2},
		"padded user":            {padded, value, 0, 1},
		"padded password":        {value, padded, 0, 1},
		"nothing":                {null, null, 0, 0},
	} {
		t.Run(label, func(t *testing.T) {
			state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
			require.Empty(t, state.SetAttribute(ctx, path.Root("username"), test.username))
			require.Empty(t, state.SetAttribute(ctx, path.Root("password"), test.password))

			var resp frameworkresource.ValidateConfigResponse
			(&ociRegistryFeedTypeResource{}).ValidateConfig(ctx, frameworkresource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schema, Raw: state.Raw}}, &resp)
			require.Equal(t, [2]int{test.errors, test.warnings}, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, resp.Diagnostics)
			for _, diagnostic := range resp.Diagnostics.Warnings() {
				// A diagnostic with a path makes Terraform print that line of the configuration, and the password is a secret.
				_, hasPath := diagnostic.(diag.DiagnosticWithPath)
				require.False(t, hasPath, "%s carries a path", diagnostic.Summary())
			}
		})
	}
}

func TestOCIRegistryFeedURIValidator(t *testing.T) {
	attributes := schemas.OCIRegistryFeedSchema{}.GetResourceSchema().Attributes
	uri := attributes["feed_uri"].(schema.StringAttribute)
	require.NotEmpty(t, uri.Validators)
	require.NotEmpty(t, uri.Description, "the schema must describe the attribute")

	values := map[string]string{
		"host": ociRegistryFeedURI, "v2 path": ociRegistryFeedURI + "/v2", "v2 sub path": ociRegistryFeedURI + "/v2/extra",
		"upper scheme": "OCI://registry.example.org", "upper host": "oci://REGISTRY.EXAMPLE.ORG",
		"port": "oci://registry.example.org:5000", "localhost": "oci://localhost:5000",
		"padded": "  " + ociRegistryFeedURI + "  ", "trailing slash": ociRegistryFeedURI + "/",
		"empty": "", "no scheme": "registry.example.org", "relative": "/registry",
		"http": "http://registry.example.org", "https": "https://registry.example.org",
		"no host": "oci://", "slashes only": "oci:///", "userinfo": "oci://user:secret@registry.example.org",
		"query": "oci://registry.example.org?x=1", "fragment": "oci://registry.example.org#f",
		"proxy path": "oci://registry.example.org/harbor", "loopback ip": "oci://127.0.0.1:5000",
		"loopback v6": "oci://[::1]:5000",
	}
	for label, expected := range map[string][2]int{
		"host": {0, 0}, "v2 path": {0, 0}, "v2 sub path": {0, 0}, "upper scheme": {0, 0}, "upper host": {0, 0},
		"port": {0, 0}, "localhost": {0, 0}, "padded": {0, 0}, "trailing slash": {0, 0},
		"empty": {1, 0}, "no scheme": {1, 0}, "relative": {1, 0}, "http": {1, 0}, "https": {1, 0},
		"no host": {1, 0}, "slashes only": {1, 0}, "userinfo": {1, 0}, "query": {1, 0}, "fragment": {1, 0},
		"proxy path": {0, 1}, "loopback ip": {0, 1}, "loopback v6": {0, 1}, "unknown skipped": {0, 0},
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

func TestOCIRegistryFeedSchemaCarriesTheMeasuredLimits(t *testing.T) {
	ociSchema := schemas.OCIRegistryFeedSchema{}.GetResourceSchema()

	name := ociSchema.Attributes["name"].(schema.StringAttribute)
	require.Contains(t, name.Description, "44", "the name description must state Octopus's limit")
	require.Len(t, name.Validators, 2)

	for _, attribute := range []string{"feed_uri", "password", "username", "space_id"} {
		require.NotEmpty(t, ociSchema.Attributes[attribute].GetDescription(), "%s has no description", attribute)
	}
	for _, attribute := range []string{"password", "username"} {
		require.True(t, ociSchema.Attributes[attribute].IsSensitive(), "%s is not sensitive", attribute)
	}
}

// Octopus reads a credential that is a date and time in another form, which only a deployment shows.
func TestOCIRegistryFeedRefusesADateLikeCredential(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	feedTest(t, name,
		resource.TestStep{Config: ociRegistryFeedHCL(name, "username = \"2024-01-01T00:00:00Z\"\n  password = \"b\""), ExpectError: regexp.MustCompile(`looks like a date`)},
		resource.TestStep{Config: ociRegistryFeedHCL(name, "username = \"a\"\n  password = \"2024-01-01T00:00:00Z\""), ExpectError: regexp.MustCompile(`looks like a date`)},
		resource.TestStep{Config: ociRegistryFeedHCL(name, "username = \"a\"\n  password = \"b\"")},
	)
}
