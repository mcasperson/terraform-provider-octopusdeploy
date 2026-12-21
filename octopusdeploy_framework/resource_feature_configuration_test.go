package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// featureConfigurationHeld holds what the instance reported before the tests of
// this resource wrote to it. The instance has one feature configuration and
// every space shares it, so these tests put it back the way they found it.
var featureConfigurationHeld *featureConfiguration

// The instance holds one feature configuration, so these tests write it, change
// it and put it back at the end of each one.
func TestAccFeatureConfiguration(t *testing.T) {
	resourceName := "octopusdeploy_feature_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckFeatureConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotFeatureConfiguration,
				Config:    testAccFeatureConfigurationConfig(true, false, "Core", "https://example.com/support", "Get support"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckFeatureConfigurationFeature("community_action_templates_enabled", false),
					testAccCheckFeatureConfigurationFeature("github_app_enabled", true),
					testAccCheckFeatureConfigurationString("default_powershell_edition", "Core"),
					testAccCheckFeatureConfigurationString("help_sidebar_support_link", "https://example.com/support"),
					testAccCheckFeatureConfigurationString("help_sidebar_support_link_label", "Get support"),
					resource.TestCheckResourceAttr(resourceName, "id", schemas.FeatureConfigurationID),
					resource.TestCheckResourceAttr(resourceName, "community_action_templates_enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "github_app_enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "default_powershell_edition", "Core"),
					// Octopus reports the one feature nothing writes, so
					// the state holds whatever the instance reports.
					resource.TestCheckResourceAttr(resourceName, "experimental_ui_feature_enabled", "false"),
					// A feature the configuration leaves out is reported
					// with the value the instance holds for it, which this
					// instance was installed with.
					resource.TestCheckResourceAttr(resourceName, "built_in_worker_enabled", "true"),
				),
			},
			// The imported state is everything Octopus reports, which is
			// everything this resource holds.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     schemas.FeatureConfigurationID,
				ImportStateVerify: true,
			},
			// Changing a feature writes it, and leaves the features the
			// configuration still names as they are.
			{
				Config: testAccFeatureConfigurationConfig(false, true, "Desktop", "mailto:help@example.com", "Email us"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckFeatureConfigurationFeature("community_action_templates_enabled", true),
					testAccCheckFeatureConfigurationFeature("github_app_enabled", false),
					testAccCheckFeatureConfigurationString("default_powershell_edition", "Desktop"),
					testAccCheckFeatureConfigurationString("help_sidebar_support_link", "mailto:help@example.com"),
					testAccCheckFeatureConfigurationString("help_sidebar_support_link_label", "Email us"),
					resource.TestCheckResourceAttr(resourceName, "github_app_enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "default_powershell_edition", "Desktop"),
				),
			},
			// Octopus replaces the link and its label with every write
			// rather than merging them, so naming different ones writes
			// the different ones and keeps the features the configuration
			// still names.
			{
				Config: testAccFeatureConfigurationConfig(false, true, "Desktop", "https://example.com/help", "Help desk"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckFeatureConfigurationFeature("github_app_enabled", false),
					testAccCheckFeatureConfigurationString("help_sidebar_support_link", "https://example.com/help"),
					testAccCheckFeatureConfigurationString("help_sidebar_support_link_label", "Help desk"),
					resource.TestCheckResourceAttr(resourceName, "help_sidebar_support_link", "https://example.com/help"),
					resource.TestCheckResourceAttr(resourceName, "help_sidebar_support_link_label", "Help desk"),
				),
			},
		},
	})
}

// Octopus changes only the features a request names and clears the link, the
// label and the edition a request leaves out, so a feature that drops out of a
// configuration keeps its value while those three do not.
func TestAccFeatureConfigurationLeavesFeaturesAloneAndClearsProperties(t *testing.T) {
	resourceName := "octopusdeploy_feature_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckFeatureConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotFeatureConfiguration,
				Config:    testAccFeatureConfigurationConfig(true, true, "Core", "https://example.com/support", "Get support"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckFeatureConfigurationFeature("community_action_templates_enabled", true),
					testAccCheckFeatureConfigurationFeature("github_app_enabled", true),
				),
			},
			// A configuration that names one feature alone leaves the
			// others as the instance holds them, which is what the first
			// step wrote.
			{
				Config: testAccFeatureConfigurationFeaturesOnlyConfig(false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckFeatureConfigurationFeature("webhook_trigger_enabled", false),
					testAccCheckFeatureConfigurationFeature("github_app_enabled", true),
					testAccCheckFeatureConfigurationFeature("community_action_templates_enabled", true),
					// Octopus clears the properties a request leaves out,
					// so dropping them from the configuration empties
					// them in the instance as well.
					testAccCheckFeatureConfigurationHasNoString("default_powershell_edition"),
					testAccCheckFeatureConfigurationHasNoString("help_sidebar_support_link"),
					testAccCheckFeatureConfigurationHasNoString("help_sidebar_support_link_label"),
					resource.TestCheckNoResourceAttr(resourceName, "default_powershell_edition"),
					resource.TestCheckNoResourceAttr(resourceName, "help_sidebar_support_link"),
					resource.TestCheckNoResourceAttr(resourceName, "help_sidebar_support_link_label"),
				),
			},
		},
	})
}

func TestAccFeatureConfigurationValidatesAttributes(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckFeatureConfigurationRestored,
		Steps: []resource.TestStep{
			// Octopus reads the name of any other PowerShell edition as a
			// request it cannot parse, so the provider refuses one before
			// sending it.
			{
				PreConfig:   testAccSnapshotFeatureConfiguration,
				Config:      testAccFeatureConfigurationEditionConfig("PowerShell7"),
				ExpectError: regexp.MustCompile(`(?i)value\s+must\s+be\s+one\s+of`),
			},
			// Octopus shows a support link label beside a link, and refuses
			// a configuration that names one without the other as an
			// invalid link, so the provider says which attribute is missing.
			{
				Config:      testAccFeatureConfigurationLabelWithoutLinkConfig("Get support"),
				ExpectError: regexp.MustCompile(`(?i)names\s+a\s+help\s+sidebar\s+support\s+link\s+label\s+without\s+naming\s+a\s+help`),
			},
			// Octopus measures the label of a support link between two and
			// thirty eight characters.
			{
				Config:      testAccFeatureConfigurationLinkAndLabelConfig("https://example.com/help", "a"),
				ExpectError: regexp.MustCompile(`(?i)string\s+length\s+must\s+be\s+between\s+2\s+and\s+38`),
			},
			{
				Config:      testAccFeatureConfigurationLinkAndLabelConfig("https://example.com/help", "way too long to be a help sidebar label at all"),
				ExpectError: regexp.MustCompile(`(?i)string\s+length\s+must\s+be\s+between\s+2\s+and\s+38`),
			},
			// Octopus trims a link and its label before storing them and
			// reports them trimmed, so a configuration naming whitespace
			// around one is refused rather than left to plan the same
			// change for ever.
			{
				Config:      testAccFeatureConfigurationLinkAndLabelConfig("  https://example.com/help  ", "Help desk"),
				ExpectError: regexp.MustCompile(`(?i)whitespace\s+around\s+it`),
			},
			{
				Config:      testAccFeatureConfigurationLinkAndLabelConfig("https://example.com/help", "  Help desk  "),
				ExpectError: regexp.MustCompile(`(?i)whitespace\s+around\s+it`),
			},
		},
	})
}

func TestFeatureConfigurationPath(t *testing.T) {
	require.Equal(t, "/api/featuresconfiguration", featureConfigurationPath())
}

func TestFeatureConfigurationRequest(t *testing.T) {
	// A configuration naming two features, an edition, a link and a label sends
	// all five and nothing else.
	model := &schemas.FeatureConfigurationResourceModel{
		GitHubAppEnabled:                      types.BoolValue(false),
		WebhookTriggerEnabled:                 types.BoolValue(true),
		DefaultPowerShellEdition:              types.StringValue(schemas.FeaturePowerShellEditionCore),
		HelpSidebarSupportLink:                types.StringValue("https://example.com/support"),
		HelpSidebarSupportLinkLabel:           types.StringValue("Get support"),
		ExperimentalUIFeatureEnabled:          types.BoolValue(true),
		KubernetesCloudTargetDiscoveryEnabled: types.BoolValue(true),
	}

	request := featureConfigurationRequest(model)

	require.NotNil(t, request.GitHubAppEnabled)
	require.False(t, *request.GitHubAppEnabled)
	require.NotNil(t, request.WebhookTriggerEnabled)
	require.True(t, *request.WebhookTriggerEnabled)
	require.Equal(t, schemas.FeaturePowerShellEditionCore, *request.DefaultPowerShellEdition)
	require.Equal(t, "https://example.com/support", *request.HelpSidebarSupportLink)
	require.Equal(t, "Get support", *request.HelpSidebarSupportLinkLabel)

	// Octopus reports the experimental UI feature but ignores any request to
	// change it, so a resource naming one sends nothing for it.
	require.Nil(t, request.ExperimentalUIFeatureEnabled)

	// A feature the configuration says nothing about is sent as nothing at all,
	// which is how Octopus is told to leave it alone.
	require.Nil(t, request.BuiltInWorkerEnabled)
	require.Nil(t, request.CommunityActionTemplatesEnabled)
	require.Nil(t, request.HelpSidebarEnabled)

	// The features a configuration does name are sent as it names them.
	require.NotNil(t, request.KubernetesCloudTargetDiscoveryEnabled)
	require.True(t, *request.KubernetesCloudTargetDiscoveryEnabled)

	// A model whose boolean attributes are unknown - which is what a feature
	// left out of a new resource plans as - sends no feature either.
	model = &schemas.FeatureConfigurationResourceModel{
		GitHubAppEnabled:            types.BoolUnknown(),
		HelpSidebarEnabled:          types.BoolNull(),
		HelpSidebarSupportLink:      types.StringNull(),
		HelpSidebarSupportLinkLabel: types.StringUnknown(),
	}

	request = featureConfigurationRequest(model)
	require.Nil(t, request.GitHubAppEnabled)
	require.Nil(t, request.HelpSidebarEnabled)
	require.Nil(t, request.HelpSidebarSupportLink)
	require.Nil(t, request.HelpSidebarSupportLinkLabel)
}

func TestFlattenFeatureConfiguration(t *testing.T) {
	// Everything Octopus reports lands in the model, including the feature
	// nothing writes.
	configuration := &featureConfiguration{
		BuiltInWorkerEnabled:         featureConfigurationBoolPointer(true),
		GitHubAppEnabled:             featureConfigurationBoolPointer(false),
		DefaultPowerShellEdition:     featureConfigurationPointer(schemas.FeaturePowerShellEditionDesktop),
		ExperimentalUIFeatureEnabled: featureConfigurationBoolPointer(true),
		HelpSidebarSupportLink:       featureConfigurationPointer("https://example.com/support"),
		HelpSidebarSupportLinkLabel:  featureConfigurationPointer("Get support"),
	}

	model := &schemas.FeatureConfigurationResourceModel{}
	flattenFeatureConfiguration(configuration, model)

	require.Equal(t, schemas.FeatureConfigurationID, model.ID.ValueString())
	require.True(t, model.BuiltInWorkerEnabled.ValueBool())
	require.False(t, model.GitHubAppEnabled.ValueBool())
	require.Equal(t, schemas.FeaturePowerShellEditionDesktop, model.DefaultPowerShellEdition.ValueString())
	require.True(t, model.ExperimentalUIFeatureEnabled.ValueBool())
	require.Equal(t, "https://example.com/support", model.HelpSidebarSupportLink.ValueString())
	require.Equal(t, "Get support", model.HelpSidebarSupportLinkLabel.ValueString())

	// A property Octopus holds nothing for is reported as null, which is how a
	// configuration that has been cleared reads.
	configuration.DefaultPowerShellEdition = nil
	configuration.HelpSidebarSupportLink = nil
	configuration.HelpSidebarSupportLinkLabel = nil
	flattenFeatureConfiguration(configuration, model)

	require.True(t, model.DefaultPowerShellEdition.IsNull())
	require.True(t, model.HelpSidebarSupportLink.IsNull())
	require.True(t, model.HelpSidebarSupportLinkLabel.IsNull())

	// A feature Octopus reports nothing for is reported as nothing rather than
	// as switched off.
	configuration.GitHubAppEnabled = nil
	flattenFeatureConfiguration(configuration, model)
	require.True(t, model.GitHubAppEnabled.IsNull())
}

func TestFeatureConfigurationBoolValue(t *testing.T) {
	require.Nil(t, featureConfigurationBoolValue(types.BoolNull()))
	require.Nil(t, featureConfigurationBoolValue(types.BoolUnknown()))

	enabled := featureConfigurationBoolValue(types.BoolValue(false))
	require.NotNil(t, enabled)
	require.False(t, *enabled)
}

func TestFeatureConfigurationValueHelpers(t *testing.T) {
	require.True(t, featureConfigurationBoolValueFromAPI(nil).IsNull())
	require.False(t, featureConfigurationBoolValueFromAPI(featureConfigurationBoolPointer(false)).ValueBool())

	require.True(t, featureConfigurationStringValueFromAPI(nil).IsNull())
	require.Equal(t, "Desktop", featureConfigurationStringValueFromAPI(featureConfigurationPointer("Desktop")).ValueString())
	require.Equal(t, "", featureConfigurationStringValueFromAPI(featureConfigurationPointer("")).ValueString())
}

// featureConfigurationPointer names a value the way Octopus reports a property
// that holds one, which is as a pointer, leaving the nil to report a property
// that holds nothing.
func featureConfigurationPointer(value string) *string {
	return &value
}

func featureConfigurationBoolPointer(value bool) *bool {
	return &value
}

// testAccSnapshotFeatureConfiguration remembers what the instance holds before a
// test writes to it, because the instance holds one feature configuration for
// every space it has.
func testAccSnapshotFeatureConfiguration() {
	if octoClient == nil {
		return
	}

	configuration, err := getFeatureConfiguration(octoClient)
	if err != nil {
		panic(fmt.Sprintf("unable to read the feature configuration before changing it: %s", err))
	}

	featureConfigurationHeld = configuration
}

// testAccCheckFeatureConfigurationRestored puts the feature configuration of the
// instance back as it was found, and fails when that did not take.
func testAccCheckFeatureConfigurationRestored(_ *terraform.State) error {
	if featureConfigurationHeld == nil {
		return fmt.Errorf("the feature configuration of the instance was never captured, so it cannot be restored")
	}

	if _, err := modifyFeatureConfiguration(octoClient, featureConfigurationHeld); err != nil {
		return fmt.Errorf("error restoring the feature configuration: %s", err)
	}

	configuration, err := getFeatureConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving feature configuration: %s", err)
	}

	if diff := featureConfigurationDifference(featureConfigurationHeld, configuration); diff != "" {
		return fmt.Errorf("the feature configuration was not restored: %s", diff)
	}

	return nil
}

// featureConfigurationDifference names the properties of two configurations that
// an instance does not report the same way.
func featureConfigurationDifference(expected *featureConfiguration, actual *featureConfiguration) string {
	difference := ""

	difference += featureConfigurationBoolDifference("IsBuiltInWorkerEnabled", expected.BuiltInWorkerEnabled, actual.BuiltInWorkerEnabled)
	difference += featureConfigurationBoolDifference("IsCommunityActionTemplatesEnabled", expected.CommunityActionTemplatesEnabled, actual.CommunityActionTemplatesEnabled)
	difference += featureConfigurationBoolDifference("IsCompositeDockerHubRegistryFeedEnabled", expected.CompositeDockerHubRegistryFeedEnabled, actual.CompositeDockerHubRegistryFeedEnabled)
	difference += featureConfigurationBoolDifference("IsConfigureFeedsWithLocalOrSmbPathsEnabled", expected.ConfigureFeedsWithLocalOrSmbPathsEnabled, actual.ConfigureFeedsWithLocalOrSmbPathsEnabled)
	difference += featureConfigurationBoolDifference("IsGitHubAppEnabled", expected.GitHubAppEnabled, actual.GitHubAppEnabled)
	difference += featureConfigurationBoolDifference("IsHelpSidebarEnabled", expected.HelpSidebarEnabled, actual.HelpSidebarEnabled)
	difference += featureConfigurationBoolDifference("IsKubernetesCloudTargetDiscoveryEnabled", expected.KubernetesCloudTargetDiscoveryEnabled, actual.KubernetesCloudTargetDiscoveryEnabled)
	difference += featureConfigurationBoolDifference("IsProjectsPageOnboardingEnabled", expected.ProjectsPageOnboardingEnabled, actual.ProjectsPageOnboardingEnabled)
	difference += featureConfigurationBoolDifference("IsWebhookTriggerEnabled", expected.WebhookTriggerEnabled, actual.WebhookTriggerEnabled)

	difference += featureConfigurationStringDifference("DefaultPowerShellEdition", expected.DefaultPowerShellEdition, actual.DefaultPowerShellEdition)
	difference += featureConfigurationStringDifference("HelpSidebarSupportLink", expected.HelpSidebarSupportLink, actual.HelpSidebarSupportLink)
	difference += featureConfigurationStringDifference("HelpSidebarSupportLinkLabel", expected.HelpSidebarSupportLinkLabel, actual.HelpSidebarSupportLinkLabel)

	return difference
}

func featureConfigurationBoolDifference(name string, expected *bool, actual *bool) string {
	if (expected == nil) != (actual == nil) {
		return fmt.Sprintf("%s is held by one configuration and not the other; ", name)
	}

	if expected != nil && *expected != *actual {
		return fmt.Sprintf("%s differs, expected %t and got %t; ", name, *expected, *actual)
	}

	return ""
}

func featureConfigurationStringDifference(name string, expected *string, actual *string) string {
	if (expected == nil) != (actual == nil) {
		return fmt.Sprintf("%s is held by one configuration and not the other; ", name)
	}

	if expected != nil && *expected != *actual {
		return fmt.Sprintf("%s differs, expected %q and got %q; ", name, *expected, *actual)
	}

	return ""
}

// testAccCheckFeatureConfigurationFeature asserts the feature the instance holds,
// which is not necessarily the feature a resource of this type wrote.
func testAccCheckFeatureConfigurationFeature(attribute string, expected bool) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getFeatureConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving feature configuration: %s", err)
		}

		value, err := featureConfigurationReportedFeature(configuration, attribute)
		if err != nil {
			return err
		}

		if value == nil {
			return fmt.Errorf("the feature configuration should name %s, but reports nothing for it", attribute)
		}

		if *value != expected {
			return fmt.Errorf("the feature configuration should hold %s %t, but holds %t", attribute, expected, *value)
		}

		return nil
	}
}

// testAccCheckFeatureConfigurationString asserts a property the instance holds,
// which Octopus replaces with every write rather than merging.
func testAccCheckFeatureConfigurationString(attribute string, expected string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getFeatureConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving feature configuration: %s", err)
		}

		value, err := featureConfigurationReportedString(configuration, attribute)
		if err != nil {
			return err
		}

		if value == nil || *value != expected {
			return fmt.Errorf("the feature configuration should hold %s %q, but holds %v", attribute, expected, value)
		}

		return nil
	}
}

func testAccCheckFeatureConfigurationHasNoString(attribute string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getFeatureConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving feature configuration: %s", err)
		}

		value, err := featureConfigurationReportedString(configuration, attribute)
		if err != nil {
			return err
		}

		if value != nil {
			return fmt.Errorf("the feature configuration should hold no %s, but holds %q", attribute, *value)
		}

		return nil
	}
}

func featureConfigurationReportedFeature(configuration *featureConfiguration, attribute string) (*bool, error) {
	switch attribute {
	case "built_in_worker_enabled":
		return configuration.BuiltInWorkerEnabled, nil
	case "community_action_templates_enabled":
		return configuration.CommunityActionTemplatesEnabled, nil
	case "composite_docker_hub_registry_feed_enabled":
		return configuration.CompositeDockerHubRegistryFeedEnabled, nil
	case "configure_feeds_with_local_or_smb_paths_enabled":
		return configuration.ConfigureFeedsWithLocalOrSmbPathsEnabled, nil
	case "github_app_enabled":
		return configuration.GitHubAppEnabled, nil
	case "help_sidebar_enabled":
		return configuration.HelpSidebarEnabled, nil
	case "kubernetes_cloud_target_discovery_enabled":
		return configuration.KubernetesCloudTargetDiscoveryEnabled, nil
	case "projects_page_onboarding_enabled":
		return configuration.ProjectsPageOnboardingEnabled, nil
	case "webhook_trigger_enabled":
		return configuration.WebhookTriggerEnabled, nil
	default:
		return nil, fmt.Errorf("unknown feature %s", attribute)
	}
}

func featureConfigurationReportedString(configuration *featureConfiguration, attribute string) (*string, error) {
	switch attribute {
	case "default_powershell_edition":
		return configuration.DefaultPowerShellEdition, nil
	case "help_sidebar_support_link":
		return configuration.HelpSidebarSupportLink, nil
	case "help_sidebar_support_link_label":
		return configuration.HelpSidebarSupportLinkLabel, nil
	default:
		return nil, fmt.Errorf("unknown property %s", attribute)
	}
}

// testAccFeatureConfigurationConfig names two features, an edition, a link and a
// label, which are the properties Octopus replaces rather than merges.
func testAccFeatureConfigurationConfig(githubAppEnabled bool, communityActionTemplatesEnabled bool, edition string, link string, label string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_feature_configuration" "acceptance" {
  community_action_templates_enabled = %t
  github_app_enabled                 = %t
  default_powershell_edition         = %q
  help_sidebar_support_link          = %q
  help_sidebar_support_link_label    = %q
}
`, communityActionTemplatesEnabled, githubAppEnabled, edition, link, label)
}

// testAccFeatureConfigurationFeaturesOnlyConfig names one feature and none of the
// properties Octopus clears, so it shows what a feature that is left out keeps.
func testAccFeatureConfigurationFeaturesOnlyConfig(webhookTriggerEnabled bool) string {
	return fmt.Sprintf(`
resource "octopusdeploy_feature_configuration" "acceptance" {
  webhook_trigger_enabled = %t
}
`, webhookTriggerEnabled)
}

func testAccFeatureConfigurationEditionConfig(edition string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_feature_configuration" "acceptance" {
  default_powershell_edition = %q
}
`, edition)
}

func testAccFeatureConfigurationLabelWithoutLinkConfig(label string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_feature_configuration" "acceptance" {
  help_sidebar_support_link_label = %q
}
`, label)
}

func testAccFeatureConfigurationLinkAndLabelConfig(link string, label string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_feature_configuration" "acceptance" {
  help_sidebar_support_link       = %q
  help_sidebar_support_link_label = %q
}
`, link, label)
}
