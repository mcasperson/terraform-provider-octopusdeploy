package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	PlatformHubVersionControlLibrarySettingsResourceName = "platform_hub_version_control_library_settings"
	PlatformHubVersionControlGitHubSettingsResourceName  = "platform_hub_version_control_github_settings"
	PlatformHubVersionControlSettingsDataSourceName      = "platform_hub_version_control_settings"

	// PlatformHubVersionControlSettingsID is the identifier every Platform Hub version control
	// resource stores: the settings are a server singleton, not a collection.
	PlatformHubVersionControlSettingsID = "platform-hub-version-control-settings"
)

// platformHubVersionControlCommonResourceAttributes are the repository attributes shared by every
// Platform Hub version control settings resource, whatever credential it authenticates with.
func platformHubVersionControlCommonResourceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":             GetIdResourceSchema(),
		"url":            util.ResourceString().Required().Validators(platformHubVersionControlURLValidator{}).Description("The URL of the git repository.").Build(),
		"default_branch": util.ResourceString().Required().Validators(platformHubVersionControlDefaultBranchValidator{}).Description("The default branch of the git repository.").Build(),
		"base_path":      util.ResourceString().Required().Validators(platformHubVersionControlBasePathValidator{}).Description("The base path within the repository.").Build(),
		"protected_default_branch": util.ResourceBool().
			Optional().
			Computed().
			Default(false).
			Description("Whether the default branch is protected, so changes must be made on another branch. Defaults to `false`.").
			Build(),
		"protected_branch_name_patterns": util.ResourceSet(types.StringType).
			Optional().
			Computed().
			DefaultEmpty().
			Validators(platformHubVersionControlProtectedPatternsValidator{}).
			Description("Branch name patterns that are protected in addition to the default branch. Octopus does not keep these in a meaningful order, so the order they are written in here is not significant.").
			Build(),
	}
}

// PlatformHubVersionControlSettingsCommonModel holds the repository attributes shared by every
// Platform Hub version control settings resource.
type PlatformHubVersionControlSettingsCommonModel struct {
	URL                         types.String `tfsdk:"url"`
	DefaultBranch               types.String `tfsdk:"default_branch"`
	BasePath                    types.String `tfsdk:"base_path"`
	ProtectedDefaultBranch      types.Bool   `tfsdk:"protected_default_branch"`
	ProtectedBranchNamePatterns types.Set    `tfsdk:"protected_branch_name_patterns"`
}

// PlatformHubVersionControlLibrarySettingsSchema describes Platform Hub version control settings that
// authenticate with a Platform Hub Git credential from the library (a "Reference" credential).
type PlatformHubVersionControlLibrarySettingsSchema struct{}

var _ EntitySchema = PlatformHubVersionControlLibrarySettingsSchema{}

func (p PlatformHubVersionControlLibrarySettingsSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

func (p PlatformHubVersionControlLibrarySettingsSchema) GetResourceSchema() schema.Schema {
	attributes := platformHubVersionControlCommonResourceAttributes()
	attributes["git_credential_id"] = util.ResourceString().
		Required().
		Validators(platformHubVersionControlGitCredentialIDValidator{}).
		Description("The ID of the Platform Hub Git credential (`octopusdeploy_platform_hub_git_credential`) used to authenticate with the repository.").
		Build()

	return schema.Schema{
		Description: "This resource manages Platform Hub version control settings that authenticate with a Platform Hub Git credential from the library in Octopus Deploy. " +
			"The settings are a single server-wide configuration: only one Platform Hub version control settings resource should be declared, and destroying it leaves the configuration on the server.",
		Attributes: attributes,
	}
}

type PlatformHubVersionControlLibrarySettingsResourceModel struct {
	GitCredentialID types.String `tfsdk:"git_credential_id"`
	PlatformHubVersionControlSettingsCommonModel
	ResourceModel
}

// PlatformHubVersionControlGitHubSettingsSchema describes Platform Hub version control settings that
// authenticate through a Platform Hub GitHub App connection.
type PlatformHubVersionControlGitHubSettingsSchema struct{}

var _ EntitySchema = PlatformHubVersionControlGitHubSettingsSchema{}

func (p PlatformHubVersionControlGitHubSettingsSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

func (p PlatformHubVersionControlGitHubSettingsSchema) GetResourceSchema() schema.Schema {
	attributes := platformHubVersionControlCommonResourceAttributes()
	attributes["github_connection_id"] = util.ResourceString().
		Required().
		Validators(platformHubVersionControlGitHubConnectionIDValidator{}).
		Description("The ID of the Platform Hub GitHub App connection used to authenticate with the repository. The connection is created by installing the Octopus GitHub App and connecting it in Platform Hub.").
		Build()

	return schema.Schema{
		Description: "This resource manages Platform Hub version control settings that authenticate through a Platform Hub GitHub App connection in Octopus Deploy. " +
			"The settings are a single server-wide configuration: only one Platform Hub version control settings resource should be declared, and destroying it leaves the configuration on the server.",
		Attributes: attributes,
	}
}

type PlatformHubVersionControlGitHubSettingsResourceModel struct {
	GitHubConnectionID types.String `tfsdk:"github_connection_id"`
	PlatformHubVersionControlSettingsCommonModel
	ResourceModel
}

// PlatformHubVersionControlSettingsDataSourceSchema reads the current Platform Hub version control
// settings, whichever credential type they use.
type PlatformHubVersionControlSettingsDataSourceSchema struct{}

var _ EntitySchema = PlatformHubVersionControlSettingsDataSourceSchema{}

func (p PlatformHubVersionControlSettingsDataSourceSchema) GetResourceSchema() schema.Schema {
	return schema.Schema{}
}

func (p PlatformHubVersionControlSettingsDataSourceSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Provides information about the Platform Hub version control settings in Octopus Deploy. Secrets are never returned.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":                       util.DataSourceString().Computed().Description("The identifier of the Platform Hub version control settings.").Build(),
			"url":                      util.DataSourceString().Computed().Description("The URL of the git repository. Empty when Platform Hub version control has not been configured.").Build(),
			"default_branch":           util.DataSourceString().Computed().Description("The default branch of the git repository.").Build(),
			"base_path":                util.DataSourceString().Computed().Description("The base path within the repository.").Build(),
			"protected_default_branch": util.DataSourceBool().Computed().Description("Whether the default branch is protected.").Build(),
			"protected_branch_name_patterns": util.DataSourceSet(types.StringType).
				Computed().
				Description("Branch name patterns that are protected in addition to the default branch.").
				Build(),
			"credential_type": util.DataSourceString().
				Computed().
				Description("The type of credential used to authenticate with the repository: `Anonymous`, `UsernamePassword`, `Reference` (a Platform Hub Git credential from the library) or `GitHub` (a GitHub App connection).").
				Build(),
			"username": util.DataSourceString().
				Computed().
				Sensitive().
				Description("The username, when `credential_type` is `UsernamePassword`; otherwise null. The password is never returned.").
				Build(),
			"git_credential_id": util.DataSourceString().
				Computed().
				Description("The ID of the Platform Hub Git credential, when `credential_type` is `Reference`; otherwise null.").
				Build(),
			"github_connection_id": util.DataSourceString().
				Computed().
				Description("The ID of the Platform Hub GitHub App connection, when `credential_type` is `GitHub`; otherwise null.").
				Build(),
		},
	}
}

type PlatformHubVersionControlSettingsDataSourceModel struct {
	ID                          types.String `tfsdk:"id"`
	URL                         types.String `tfsdk:"url"`
	DefaultBranch               types.String `tfsdk:"default_branch"`
	BasePath                    types.String `tfsdk:"base_path"`
	ProtectedDefaultBranch      types.Bool   `tfsdk:"protected_default_branch"`
	ProtectedBranchNamePatterns types.Set    `tfsdk:"protected_branch_name_patterns"`
	CredentialType              types.String `tfsdk:"credential_type"`
	Username                    types.String `tfsdk:"username"`
	GitCredentialID             types.String `tfsdk:"git_credential_id"`
	GitHubConnectionID          types.String `tfsdk:"github_connection_id"`
}
