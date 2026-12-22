package schemas

import "testing"

// The shared testableSchemas list is edited by many changes at once, so the Platform Hub version
// control schemas run the same type checks from their own test.
func TestPlatformHubVersionControlSettingsSchemasUseCorrectTypes(t *testing.T) {
	resourceTest(t, PlatformHubVersionControlLibrarySettingsSchema{})
	resourceTest(t, PlatformHubVersionControlGitHubSettingsSchema{})
	datasourceTest(t, PlatformHubVersionControlSettingsDataSourceSchema{})
}
