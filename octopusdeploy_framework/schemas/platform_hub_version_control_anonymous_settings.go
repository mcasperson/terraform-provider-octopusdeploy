package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type PlatformHubVersionControlAnonymousSettingsSchema struct{}

var _ EntitySchema = PlatformHubVersionControlAnonymousSettingsSchema{}

func (p PlatformHubVersionControlAnonymousSettingsSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

func (p PlatformHubVersionControlAnonymousSettingsSchema) GetResourceSchema() schema.Schema {
	return schema.Schema{
		Description: "This resource manages Platform Hub version control settings with anonymous authentication in Octopus Deploy. Platform Hub has one set of version control settings per Octopus instance, and the API cannot return it to \"not version controlled\", so destroying this resource only removes it from Terraform state and leaves the settings on the server.",
		Attributes: map[string]schema.Attribute{
			"id":             GetIdResourceSchema(),
			"url":            util.ResourceString().Required().Description("The URL of the git repository. Octopus must be able to parse it as a URI (`Url must be a valid Uri.`), and it accepts the `git@host:path` SSH form and `http://` URLs as written. Octopus trims surrounding whitespace from the stored value without reporting an error, so a padded URL applies cleanly but then shows a permanent change in every later plan. Octopus does not contact the repository when these settings are saved, so an unreachable repository is accepted.").Build(),
			"default_branch": util.ResourceString().Required().Description("The default branch of the git repository. Octopus refuses a name that is not a valid git branch name, such as one containing a space (`'my branch' is not a valid branch name.`), and it refuses surrounding whitespace rather than trimming it. Names containing a slash, such as `feature/x`, are accepted.").Build(),
			"base_path":      util.ResourceString().Required().Description("The base path within the repository. Octopus stores this value verbatim, so surrounding whitespace, absolute paths and `..` segments are all accepted without any check.").Build(),
		},
	}
}

type PlatformHubVersionControlAnonymousSettingsResourceModel struct {
	URL           types.String `tfsdk:"url"`
	DefaultBranch types.String `tfsdk:"default_branch"`
	BasePath      types.String `tfsdk:"base_path"`

	ResourceModel
}
