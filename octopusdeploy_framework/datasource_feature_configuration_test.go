package octopusdeploy_framework

import (
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

// The instance holds one feature configuration, so the data source reports
// whatever the resource of the same test wrote, including the feature nothing
// writes and the properties Octopus clears rather than merges.
func TestAccDataSourceFeatureConfiguration(t *testing.T) {
	resourceName := "octopusdeploy_feature_configuration.acceptance"
	dataSourceName := "data.octopusdeploy_feature_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckFeatureConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotFeatureConfiguration,
				Config:    testAccFeatureConfigurationConfig(true, false, "Core", "https://example.com/support", "Get support") + testAccDataSourceFeatureConfigurationConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "id", schemas.FeatureConfigurationID),
					resource.TestCheckResourceAttrPair(dataSourceName, "github_app_enabled", resourceName, "github_app_enabled"),
					resource.TestCheckResourceAttrPair(dataSourceName, "community_action_templates_enabled", resourceName, "community_action_templates_enabled"),
					resource.TestCheckResourceAttrPair(dataSourceName, "experimental_ui_feature_enabled", resourceName, "experimental_ui_feature_enabled"),
					resource.TestCheckResourceAttrPair(dataSourceName, "default_powershell_edition", resourceName, "default_powershell_edition"),
					resource.TestCheckResourceAttrPair(dataSourceName, "help_sidebar_support_link", resourceName, "help_sidebar_support_link"),
					resource.TestCheckResourceAttrPair(dataSourceName, "help_sidebar_support_link_label", resourceName, "help_sidebar_support_link_label"),
					// A feature the resource left out is reported with the
					// value the instance holds for it, which the resource
					// reports as well.
					resource.TestCheckResourceAttrPair(dataSourceName, "built_in_worker_enabled", resourceName, "built_in_worker_enabled"),
					resource.TestCheckResourceAttr(dataSourceName, "github_app_enabled", "true"),
					resource.TestCheckResourceAttr(dataSourceName, "default_powershell_edition", "Core"),
				),
			},
			// A configuration whose cleared properties are absent reports
			// them as absent too.
			{
				Config: testAccFeatureConfigurationFeaturesOnlyConfig(false) + testAccDataSourceFeatureConfigurationConfig(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(dataSourceName, "default_powershell_edition"),
					resource.TestCheckNoResourceAttr(dataSourceName, "help_sidebar_support_link"),
					resource.TestCheckNoResourceAttr(dataSourceName, "help_sidebar_support_link_label"),
					resource.TestCheckResourceAttr(dataSourceName, "webhook_trigger_enabled", "false"),
				),
			},
		},
	})
}

func TestFlattenFeatureConfigurationDataSource(t *testing.T) {
	// An instance that has never had a feature written to it is reported with
	// the features it was installed with and none of the properties it holds
	// nothing for.
	data := flattenFeatureConfigurationDataSource(&featureConfiguration{
		BuiltInWorkerEnabled:         featureConfigurationBoolPointer(true),
		WebhookTriggerEnabled:        featureConfigurationBoolPointer(true),
		ExperimentalUIFeatureEnabled: featureConfigurationBoolPointer(false),
	})

	require.Equal(t, schemas.FeatureConfigurationID, data.ID.ValueString())
	require.True(t, data.BuiltInWorkerEnabled.ValueBool())
	require.True(t, data.WebhookTriggerEnabled.ValueBool())
	require.False(t, data.ExperimentalUIFeatureEnabled.ValueBool())
	require.True(t, data.DefaultPowerShellEdition.IsNull())
	require.True(t, data.HelpSidebarSupportLink.IsNull())
	require.True(t, data.HelpSidebarSupportLinkLabel.IsNull())
	require.True(t, data.GitHubAppEnabled.IsNull())

	// Everything an instance reports is reported, which includes the edition and
	// the link of a help sidebar and the one feature nothing writes.
	data = flattenFeatureConfigurationDataSource(&featureConfiguration{
		GitHubAppEnabled:             featureConfigurationBoolPointer(false),
		DefaultPowerShellEdition:     featureConfigurationPointer(schemas.FeaturePowerShellEditionCore),
		ExperimentalUIFeatureEnabled: featureConfigurationBoolPointer(true),
		HelpSidebarSupportLink:       featureConfigurationPointer("mailto:help@example.com"),
		HelpSidebarSupportLinkLabel:  featureConfigurationPointer("Email us"),
	})

	require.False(t, data.GitHubAppEnabled.ValueBool())
	require.Equal(t, schemas.FeaturePowerShellEditionCore, data.DefaultPowerShellEdition.ValueString())
	require.True(t, data.ExperimentalUIFeatureEnabled.ValueBool())
	require.Equal(t, "mailto:help@example.com", data.HelpSidebarSupportLink.ValueString())
	require.Equal(t, "Email us", data.HelpSidebarSupportLinkLabel.ValueString())

	// An empty label is what Octopus stores for a label cleared by a write,
	// which is not the same as holding no label at all.
	data = flattenFeatureConfigurationDataSource(&featureConfiguration{
		HelpSidebarSupportLinkLabel: featureConfigurationPointer(""),
	})

	require.Equal(t, "", data.HelpSidebarSupportLinkLabel.ValueString())
	require.False(t, data.HelpSidebarSupportLinkLabel.IsNull())
}

func testAccDataSourceFeatureConfigurationConfig() string {
	return `
data "octopusdeploy_feature_configuration" "acceptance" {
  depends_on = [octopusdeploy_feature_configuration.acceptance]
}
`
}
