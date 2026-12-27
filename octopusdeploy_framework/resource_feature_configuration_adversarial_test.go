package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

// featureConfigurationStringValidator runs every validator of a string attribute of the feature
// configuration schema over a value, answering whether the configuration is accepted. It reads the
// validators from the schema, so it covers the ones the resource actually applies.
func featureConfigurationStringValidator(t *testing.T, attribute string) func(value types.String) bool {
	t.Helper()
	attributeSchema, ok := schemas.FeatureConfigurationSchema{}.GetResourceSchema().Attributes[attribute].(resourceSchema.StringAttribute)
	require.True(t, ok, "%s is a string attribute", attribute)
	require.NotEmpty(t, attributeSchema.Validators, "%s has validators", attribute)
	return func(value types.String) bool {
		response := &validator.StringResponse{}
		for _, v := range attributeSchema.Validators {
			v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root(attribute), ConfigValue: value}, response)
		}
		return !response.Diagnostics.HasError()
	}
}

// Octopus accepts a help sidebar support link only as an absolute http:, https:, mailto: or tel: URI,
// comparing the scheme case sensitively, and the portal shows the link to every user of the instance.
// Every shape below is refused by Octopus at apply time, or - for a link carrying a credential - would
// hand that credential to all of them; the provider now refuses them while planning instead.
func TestFeatureConfigurationLinkValidator(t *testing.T) {
	link := featureConfigurationStringValidator(t, "help_sidebar_support_link")

	for _, value := range []string{
		"https://example.com",
		"http://example.com/path?q=1#frag",
		"https://example.com:8443/x",
		"https://[::1]:8080/",
		"https://localhost",
		"https://127.0.0.1/x",
		"https://example.com/パス",
		"mailto:support@example.com",
		"mailto:a.b+c-d@example.com",
		"tel:+1-555-0100",
		"tel:1 555 0100",
	} {
		require.True(t, link(types.StringValue(value)), "%q should be accepted", value)
	}

	for _, value := range []string{
		"",                                 // a link the sidebar cannot point at manages nothing
		"HTTP://EXAMPLE.COM",               // the scheme is compared case sensitively
		"HtTpS://example.com",              //
		"javascript:alert(1)",              //
		"file:///etc/passwd",               //
		"data:text/html,x",                 //
		"ftp://example.com",                //
		"www.example.com",                  // no scheme
		"//example.com",                    // no scheme
		"https://",                         // no host
		"http:",                            // no host
		"http:foo",                         // no host
		"https:/example.com",               // no host
		"not a uri",                        //
		"https://exa mple.com",             // a space in the host
		"https://exa%mple.com",             // a bare percent in the host
		"https://user:pass@example.com",    // a credential the portal would show to all of them
		"https://user@example.com",         //
		"https://example.com\r\nX-Evil: 1", // control characters
		"https://example.com\x00",          //
		"mailto:sup\x01port@example.com",   //
		"tel:\x7f",                         //
		"  https://example.com  ",          // whitespace around it, refused by the trim validator
		"https://example.com\t",            //
	} {
		require.False(t, link(types.StringValue(value)), "%q should be refused", value)
	}

	// A value the configuration leaves out, or that is not yet known, is not refused.
	require.True(t, link(types.StringNull()))
	require.True(t, link(types.StringUnknown()))
}

// Octopus measures the label of a support link in UTF-16 code units - an emoji counts as two -
// between two and thirty eight characters. A byte or a rune count disagrees with it at both ends,
// so the provider counts the same way.
func TestFeatureConfigurationLabelValidator(t *testing.T) {
	label := featureConfigurationStringValidator(t, "help_sidebar_support_link_label")

	for _, value := range []string{
		"ab",
		strings.Repeat("a", 2),
		strings.Repeat("a", 38),
		strings.Repeat("🌏", 19), // 38 UTF-16 units, 76 bytes
		strings.Repeat("路", 38), // 38 UTF-16 units, 114 bytes
		"Help desk",
	} {
		require.True(t, label(types.StringValue(value)), "%q should be accepted", value)
	}

	for _, value := range []string{
		"",
		"a",
		"é",                     // one UTF-16 unit, two bytes: a byte count would accept it
		strings.Repeat("a", 39), //
		strings.Repeat("🌏", 20), // 40 UTF-16 units
		strings.Repeat("路", 39), // 39 UTF-16 units
		"  ab  ",                // whitespace around it, refused by the trim validator
	} {
		require.False(t, label(types.StringValue(value)), "%q should be refused", value)
	}

	require.True(t, label(types.StringNull()))
	require.True(t, label(types.StringUnknown()))
}

// The instance holds one feature configuration and Octopus addresses it by its route rather than by
// an ID it allocates, so an import names a fixed ID. Anything else is refused rather than silently
// adopting the singleton.
func TestFeatureConfigurationImportRefusesOtherIDs(t *testing.T) {
	r := &featureConfigurationResource{}
	for _, id := range []string{"", "banana", "features ", " Features", "Features", "FEATURES", "featuresconfiguration", "Spaces-1:features", "features/extra"} {
		t.Run(fmt.Sprintf("%q", id), func(t *testing.T) {
			resp := &frameworkresource.ImportStateResponse{}
			r.ImportState(context.Background(), frameworkresource.ImportStateRequest{ID: id}, resp)
			require.True(t, resp.Diagnostics.HasError(), "import of %q was not refused", id)
			require.Equal(t, "unexpected ID for feature configuration", resp.Diagnostics.Errors()[0].Summary())
		})
	}
}

// featureConfigurationHeldServer answers the feature configuration endpoint with held and every
// other request with the version document, which is all SetOctopus needs.
func featureConfigurationHeldServer(t *testing.T, held string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == featureConfigurationPath() {
			_, _ = fmt.Fprint(w, held)
			return
		}
		_, _ = w.Write([]byte(approvalRuleServerSetup))
	}))
	t.Cleanup(server.Close)
	return server
}

// The first apply of a resource writes over the help sidebar link, its label and the default
// PowerShell edition that the portal or another resource last wrote, with nothing in the plan saying
// so: the plan of a new resource holds the configuration's values, not the ones the instance holds.
// The plan now warns about it.
func TestFeatureConfigurationWarnsBeforeItReplacesOrClearsWhatTheInstanceHolds(t *testing.T) {
	ctx := context.Background()
	schema := schemas.FeatureConfigurationSchema{}.GetResourceSchema()
	nullRaw := tftypes.NewValue(schema.Type().TerraformType(ctx), nil)

	for name, test := range map[string]struct {
		held     string
		link     types.String
		label    types.String
		edition  types.String
		warnings int
		wants    []string
	}{
		"the instance holds nothing": {
			held: `{}`, link: types.StringNull(), label: types.StringNull(), edition: types.StringNull(), warnings: 0,
		},
		"the link is cleared": {
			held: `{"HelpSidebarSupportLink":"https://existing"}`, link: types.StringNull(), label: types.StringNull(), edition: types.StringNull(),
			warnings: 1, wants: []string{"help_sidebar_support_link"},
		},
		"the link is kept": {
			held: `{"HelpSidebarSupportLink":"https://existing"}`, link: types.StringValue("https://existing"), label: types.StringNull(), edition: types.StringNull(),
			warnings: 0,
		},
		"the link is replaced": {
			held: `{"HelpSidebarSupportLink":"https://existing"}`, link: types.StringValue("https://new"), label: types.StringNull(), edition: types.StringNull(),
			warnings: 1, wants: []string{"replace", "help_sidebar_support_link"},
		},
		"an empty held link is ignored": {
			held: `{"HelpSidebarSupportLink":""}`, link: types.StringNull(), label: types.StringNull(), edition: types.StringNull(),
			warnings: 0,
		},
		"the label is cleared": {
			held: `{"HelpSidebarSupportLinkLabel":"Old label"}`, link: types.StringNull(), label: types.StringNull(), edition: types.StringNull(),
			warnings: 1, wants: []string{"help_sidebar_support_link_label"},
		},
		"the edition is cleared": {
			held: `{"DefaultPowerShellEdition":"Desktop"}`, link: types.StringNull(), label: types.StringNull(), edition: types.StringNull(),
			warnings: 1, wants: []string{"default_powershell_edition"},
		},
		"all three are cleared": {
			held: `{"HelpSidebarSupportLink":"https://existing","HelpSidebarSupportLinkLabel":"Old label","DefaultPowerShellEdition":"Desktop"}`,
			link: types.StringNull(), label: types.StringNull(), edition: types.StringNull(),
			warnings: 1, wants: []string{"help_sidebar_support_link", "help_sidebar_support_link_label", "default_powershell_edition"},
		},
		"a planned value that is not known is skipped": {
			held: `{"HelpSidebarSupportLink":"https://existing"}`, link: types.StringUnknown(), label: types.StringNull(), edition: types.StringNull(),
			warnings: 0,
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := featureConfigurationHeldServer(t, test.held)
			config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
			require.Empty(t, config.SetOctopus(ctx).Errors())

			plan := tfsdk.Plan{Schema: schema, Raw: nullRaw}
			require.Empty(t, plan.Set(ctx, &schemas.FeatureConfigurationResourceModel{
				HelpSidebarSupportLink:      test.link,
				HelpSidebarSupportLinkLabel: test.label,
				DefaultPowerShellEdition:    test.edition,
			}))

			response := frameworkresource.ModifyPlanResponse{Plan: plan}
			(&featureConfigurationResource{Config: config}).ModifyPlan(ctx,
				frameworkresource.ModifyPlanRequest{Plan: plan, State: tfsdk.State{Schema: schema, Raw: nullRaw}}, &response)

			require.Empty(t, response.Diagnostics.Errors())
			require.Len(t, response.Diagnostics.Warnings(), test.warnings)
			if test.warnings == 1 {
				detail := response.Diagnostics.Warnings()[0].Detail()
				for _, want := range test.wants {
					require.Contains(t, detail, want)
				}
			}
		})
	}
}

func testAccFeatureConfigurationAdversarial(t *testing.T, steps ...resource.TestStep) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckFeatureConfigurationRestored,
		Steps:                    steps,
	})
}

// A link Octopus refuses is now refused while planning, so a create never reaches the server only to
// fail with a message about a scheme the configuration already carried. No step applies, so the test
// leaves nothing for the post-test destroy to trip over.
func TestAccFeatureConfigurationRefusesLinksOctopusDoesNotAccept(t *testing.T) {
	var steps []resource.TestStep
	for i, link := range []string{
		"javascript:alert(1)",
		"HTTP://example.com",
		"https://",
		"http:foo",
		"https://user:pass@example.com",
		"www.example.com",
		"not a uri",
		"https://exa mple.com",
	} {
		step := resource.TestStep{
			Config:      testAccFeatureConfigurationLinkAndLabelConfig(link, "Get support"),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`(?i)invalid\s+help\s+sidebar\s+support\s+link`),
		}
		if i == 0 {
			step.PreConfig = testAccSnapshotFeatureConfiguration
		}
		steps = append(steps, step)
	}
	testAccFeatureConfigurationAdversarial(t, steps...)
}

// A label of nineteen emoji is thirty eight characters to Octopus but seventy six bytes, and a label
// of one accented character is one character to Octopus but two bytes. The provider counts UTF-16
// code units, so the first is written and the second is refused while planning. The refused shapes
// come first and a valid apply ends the test, so the post-test destroy plans against a configuration
// Octopus can accept.
func TestAccFeatureConfigurationLabelIsCountedInUTF16CodeUnits(t *testing.T) {
	emojiLabel := strings.Repeat("🌏", 19)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckFeatureConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig:   testAccSnapshotFeatureConfiguration,
				Config:      testAccFeatureConfigurationLinkAndLabelConfig("https://example.com/help", "é"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?i)string\s+length\s+must\s+be\s+between\s+2\s+and\s+38`),
			},
			{
				Config:      testAccFeatureConfigurationLinkAndLabelConfig("https://example.com/help", strings.Repeat("🌏", 20)),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?i)string\s+length\s+must\s+be\s+between\s+2\s+and\s+38`),
			},
			{
				Config: testAccFeatureConfigurationLinkAndLabelConfig("https://example.com/help", emojiLabel),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckFeatureConfigurationString("help_sidebar_support_link", "https://example.com/help"),
					testAccCheckFeatureConfigurationString("help_sidebar_support_link_label", emojiLabel),
				),
			},
		},
	})
}
