package octopusdeploy_framework

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestEnsureResourceCompatibilityByVersionNewerOrSameShouldPass(t *testing.T) {
	testServerVersionShouldPass(t, "2025.1", "2025.1")
	testServerVersionShouldPass(t, "2025.1", "2025.1.24564")
	testServerVersionShouldPass(t, "2025.1", "2025.2")
	testServerVersionShouldPass(t, "2025.1.0", "2025.1")
}

func TestEnsureResourceCompatibilityByVersionOlderShouldFail(t *testing.T) {
	testServerVersionShouldFail(t, "2025.1", "2024.4")
	testServerVersionShouldFail(t, "2025.1.12345", "2025.1.12344")
	testServerVersionShouldFail(t, "2025.1.7108", "2025.1")
}

func TestEnsureResourceCompatibilityByVersionLocalAlwaysPasses(t *testing.T) {
	testServerVersionShouldPass(t, "2025.1", "0.0.0-local")
	testServerVersionShouldPass(t, "2020.3.023498", "0.0.0-local")
}

func TestEnsureResourceCompatibilityByVersionTreatsInvalidVersionAsEmpty(t *testing.T) {
	testServerVersionShouldPass(t, "2025.not-a-number", "2024.4.20456")
	testServerVersionShouldFail(t, "2025.2", "local")
	testServerVersionShouldFail(t, "2025.0.1501", "2025.local.1500")
}

func TestEnsureResourceCompatibilityByVersionIgnoresBranches(t *testing.T) {
	testServerVersionShouldPass(t, "2025.1", "2025.1-my-branch")
	testServerVersionShouldFail(t, "2025.2.100-testing", "2025.2.99-experiment")
}

func testServerVersionShouldPass(t *testing.T, limit string, current string) {
	configuration := Config{OctopusVersion: current}
	diags := configuration.EnsureResourceCompatibilityByVersion("compatible_resource_name", limit)

	assert.False(t, diags.HasError(), "Expected %s to pass limit %s", current, limit)
}

func testServerVersionShouldFail(t *testing.T, limit string, current string) {
	configuration := Config{OctopusVersion: current}
	diags := configuration.EnsureResourceCompatibilityByVersion("incompatible_resource_name", limit)

	assert.True(t, diags.HasError(), "Expected %s to fail limit %s", current, limit)
}

func TestEnsureResourceCompatibilityByFeature(t *testing.T) {
	features := map[string]bool{
		"BashParametersArrayFeatureToggle":     true,
		"argocd-integration-eap":               false,
		"disable-eeps-rule-enterprise-license": true,
		"default-calamari-to-netcore":          true,
		"enable-automatic-pipeline-selector":   false,
		"DeprecationNotificationFeatureToggle": false,
		"heartbeat":                            true,
		"FeatureTogglesFeatureToggle":          true,
	}
	testFeatureToggleShouldPass(t, features, "disable-eeps-rule-enterprise-license")
	testFeatureToggleShouldFail(t, features, "DeprecationNotificationFeatureToggle")
	testFeatureToggleShouldFail(t, features, "non-existing-feature-toggle")
}

func TestEnsureResourceCompatibilityByFeatureWhenUnableToLoad(t *testing.T) {
	var features map[string]bool = nil

	// Because we load feature during provider config, we don't want to fail when API missing features endpoint
	testFeatureToggleShouldPass(t, features, "github-api-repository")
	testFeatureToggleShouldPass(t, features, "FSharpDeprecationFeatureToggle")
	testFeatureToggleShouldPass(t, features, "non-existing-feature-toggle")
}

func testFeatureToggleShouldPass(t *testing.T, features map[string]bool, feature string) {
	configuration := Config{FeatureToggles: features}
	diags := configuration.EnsureResourceCompatibilityByFeature("enabled_resource_name", feature)

	assert.False(t, diags.HasError(), "Expected feature %q to be enabled", feature)
}

func testFeatureToggleShouldFail(t *testing.T, features map[string]bool, feature string) {
	configuration := Config{FeatureToggles: features}
	diags := configuration.EnsureResourceCompatibilityByFeature("disabled_resource_name", feature)

	assert.True(t, diags.HasError(), "Expected feature %q to be disabled", feature)
}

func TestFeatureToggleEnabledOrRetired(t *testing.T) {
	const toggle = "SomeFeatureToggle"
	const retired = "2027.1.322"

	cases := []struct {
		name     string
		toggles  map[string]bool
		version  string
		expected bool
	}{
		{"listed and enabled on an old server", map[string]bool{toggle: true}, "2026.4.100", true},
		{"listed and disabled on a new server", map[string]bool{toggle: false}, "2027.1.400", false},
		{"not listed on a server that predates it", map[string]bool{}, "2026.4.100", false},
		{"not listed on the last release with it", map[string]bool{}, "2027.1.313", false},
		{"not listed on the first release without it", map[string]bool{}, "2027.1.322", true},
		{"not listed on a later release", map[string]bool{}, "2027.2.10", true},
		{"not listed on a local build", map[string]bool{}, "0.0.0-local", true},
		{"toggles unknown", nil, "2027.2.10", false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			configuration := Config{OctopusVersion: c.version, FeatureToggles: c.toggles}
			assert.Equal(t, c.expected, configuration.FeatureToggleEnabledOrRetired(toggle, retired))
		})
	}
}
