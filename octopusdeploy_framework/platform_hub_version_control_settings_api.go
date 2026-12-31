package octopusdeploy_framework

import (
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The go-octopusdeploy client's platformhubversioncontrolsettings.Resource cannot carry these
// resources: its UnmarshalJSON drops "Reference" credentials (they come back as a nil credential),
// and it has no ProtectedDefaultBranch / ProtectedBranchNamePatterns fields, so a PUT through it
// silently resets branch protection. These local types mirror the server's
// PlatformHubVersionControlSettingsResource (Octopus.Server.MessageContracts) instead.

const (
	platformHubVersionControlSettingsPath = "/api/platformhub/versioncontrol"

	platformHubVersionControlCredentialTypeAnonymous        = "Anonymous"
	platformHubVersionControlCredentialTypeUsernamePassword = "UsernamePassword"
	platformHubVersionControlCredentialTypeReference        = "Reference"
	platformHubVersionControlCredentialTypeGitHub           = "GitHub"
)

// platformHubVersionControlCredentials is the server's GitCredentialUsageResource. "Id" is the
// Platform Hub Git credential ID for "Reference" and the GitHub App connection ID for "GitHub".
// The password of a "UsernamePassword" credential is never read by these resources.
// platformHubVersionControlSensitiveValue mirrors the server's SensitiveValue: the password is
// sent as an object with HasValue and NewValue, never as a bare string, and a GET answers
// HasValue=true with NewValue=null.
type platformHubVersionControlSensitiveValue struct {
	HasValue bool    `json:"HasValue"`
	NewValue *string `json:"NewValue"`
	Hint     *string `json:"Hint,omitempty"`
}

type platformHubVersionControlCredentials struct {
	Type     string                                   `json:"Type"`
	ID       string                                   `json:"Id,omitempty"`
	Username string                                   `json:"Username,omitempty"`
	Password *platformHubVersionControlSensitiveValue `json:"Password,omitempty"`
}

type platformHubVersionControlSettings struct {
	URL                         string                               `json:"Url"`
	Credentials                 platformHubVersionControlCredentials `json:"Credentials"`
	DefaultBranch               string                               `json:"DefaultBranch"`
	BasePath                    string                               `json:"BasePath"`
	ProtectedDefaultBranch      bool                                 `json:"ProtectedDefaultBranch"`
	ProtectedBranchNamePatterns []string                             `json:"ProtectedBranchNamePatterns"`
}

func getPlatformHubVersionControlSettings(client newclient.Client) (*platformHubVersionControlSettings, error) {
	return newclient.Get[platformHubVersionControlSettings](client.HttpSession(), platformHubVersionControlSettingsPath)
}

func updatePlatformHubVersionControlSettings(client newclient.Client, settings *platformHubVersionControlSettings) (*platformHubVersionControlSettings, error) {
	return newclient.Put[platformHubVersionControlSettings](client.HttpSession(), platformHubVersionControlSettingsPath, settings)
}

// newPlatformHubVersionControlSettingsRequest builds the PUT body from the attributes every
// version control settings resource shares and the credential that resource configures. The
// modify endpoint replaces the whole configuration, so the protected branch patterns are always
// sent, as an empty array rather than null when none are configured.
func newPlatformHubVersionControlSettingsRequest(common schemas.PlatformHubVersionControlSettingsCommonModel, credentials platformHubVersionControlCredentials) *platformHubVersionControlSettings {
	return &platformHubVersionControlSettings{
		URL:                         common.URL.ValueString(),
		Credentials:                 credentials,
		DefaultBranch:               common.DefaultBranch.ValueString(),
		BasePath:                    common.BasePath.ValueString(),
		ProtectedDefaultBranch:      common.ProtectedDefaultBranch.ValueBool(),
		ProtectedBranchNamePatterns: expandPlatformHubVersionControlPatterns(common.ProtectedBranchNamePatterns),
	}
}

func expandPlatformHubVersionControlPatterns(set types.Set) []string {
	patterns := []string{}
	if set.IsNull() || set.IsUnknown() {
		return patterns
	}
	for _, element := range set.Elements() {
		if value, ok := element.(types.String); ok && !value.IsNull() && !value.IsUnknown() {
			patterns = append(patterns, value.ValueString())
		}
	}
	return patterns
}

func flattenPlatformHubVersionControlPatterns(patterns []string) types.Set {
	elements := make([]attr.Value, 0, len(patterns))
	for _, pattern := range patterns {
		elements = append(elements, types.StringValue(pattern))
	}
	return types.SetValueMust(types.StringType, elements)
}

func flattenPlatformHubVersionControlSettingsCommon(settings *platformHubVersionControlSettings) schemas.PlatformHubVersionControlSettingsCommonModel {
	return schemas.PlatformHubVersionControlSettingsCommonModel{
		URL:                         types.StringValue(settings.URL),
		DefaultBranch:               types.StringValue(settings.DefaultBranch),
		BasePath:                    types.StringValue(settings.BasePath),
		ProtectedDefaultBranch:      types.BoolValue(settings.ProtectedDefaultBranch),
		ProtectedBranchNamePatterns: flattenPlatformHubVersionControlPatterns(settings.ProtectedBranchNamePatterns),
	}
}

// isPlatformHubVersionControlConfiguredWith reports whether the server holds version control
// settings that use the given credential type. An unconfigured Platform Hub answers an empty URL.
func isPlatformHubVersionControlConfiguredWith(settings *platformHubVersionControlSettings, credentialType string) bool {
	return settings != nil && settings.URL != "" && settings.Credentials.Type == credentialType
}

func flattenPlatformHubVersionControlSettingsDataSource(settings *platformHubVersionControlSettings) schemas.PlatformHubVersionControlSettingsDataSourceModel {
	model := schemas.PlatformHubVersionControlSettingsDataSourceModel{
		ID:                          types.StringValue(schemas.PlatformHubVersionControlSettingsID),
		URL:                         types.StringValue(settings.URL),
		DefaultBranch:               types.StringValue(settings.DefaultBranch),
		BasePath:                    types.StringValue(settings.BasePath),
		ProtectedDefaultBranch:      types.BoolValue(settings.ProtectedDefaultBranch),
		ProtectedBranchNamePatterns: flattenPlatformHubVersionControlPatterns(settings.ProtectedBranchNamePatterns),
		CredentialType:              types.StringValue(settings.Credentials.Type),
		Username:                    types.StringNull(),
		GitCredentialID:             types.StringNull(),
		GitHubConnectionID:          types.StringNull(),
	}

	switch settings.Credentials.Type {
	case platformHubVersionControlCredentialTypeUsernamePassword:
		model.Username = types.StringValue(settings.Credentials.Username)
	case platformHubVersionControlCredentialTypeReference:
		model.GitCredentialID = types.StringValue(settings.Credentials.ID)
	case platformHubVersionControlCredentialTypeGitHub:
		model.GitHubConnectionID = types.StringValue(settings.Credentials.ID)
	}

	return model
}
