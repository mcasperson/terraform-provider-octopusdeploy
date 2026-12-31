package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

type PlatformHubVersionControlAnonymousSettingsSchema struct{}

var _ EntitySchema = PlatformHubVersionControlAnonymousSettingsSchema{}

func (p PlatformHubVersionControlAnonymousSettingsSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

func (p PlatformHubVersionControlAnonymousSettingsSchema) GetResourceSchema() schema.Schema {
	attributes := platformHubVersionControlCommonResourceAttributes()
	attributes["url"] = util.ResourceString().Required().Validators(platformHubVersionControlURLValidator{}).
		Description("The URL of the git repository. Octopus must be able to parse it as a URI (`Url must be a valid Uri.`), and it accepts the `git@host:path` SSH form and `http://` URLs as written. Octopus trims surrounding whitespace from the stored value on read, so a padded URL shows a permanent change in every later plan. Octopus does not contact the repository when these settings are saved, so an unreachable repository is accepted.").Build()
	attributes["default_branch"] = util.ResourceString().Required().Validators(platformHubVersionControlDefaultBranchValidator{}).
		Description("The default branch of the git repository. Octopus refuses a name that is not a valid git branch name, such as one containing a space (`'my branch' is not a valid branch name.`), and it refuses surrounding whitespace rather than trimming it. Names containing a slash, such as `feature/x`, are accepted.").Build()
	attributes["base_path"] = util.ResourceString().Required().Validators(platformHubVersionControlBasePathValidator{}).
		Description("The base path within the repository. Octopus stores this value verbatim, so surrounding whitespace, absolute paths and `..` segments are all accepted without any check.").Build()

	return schema.Schema{
		Description: "This resource manages Platform Hub version control settings with anonymous authentication in Octopus Deploy. Platform Hub has one set of version control settings per Octopus instance, and the API cannot return it to \"not version controlled\", so destroying this resource only removes it from Terraform state and leaves the settings on the server.",
		Attributes:  attributes,
	}
}

type PlatformHubVersionControlAnonymousSettingsResourceModel struct {
	PlatformHubVersionControlSettingsCommonModel
	ResourceModel
}
