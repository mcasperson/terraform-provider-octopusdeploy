package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type PlatformHubVersionControlUsernamePasswordSettingsSchema struct{}

var _ EntitySchema = PlatformHubVersionControlUsernamePasswordSettingsSchema{}

func (p PlatformHubVersionControlUsernamePasswordSettingsSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

func (p PlatformHubVersionControlUsernamePasswordSettingsSchema) GetResourceSchema() schema.Schema {
	attributes := platformHubVersionControlCommonResourceAttributes()
	attributes["url"] = util.ResourceString().Required().Validators(platformHubVersionControlURLValidator{}).
		Description("The URL of the git repository. Octopus must be able to parse it as a URI, and it accepts the `git@host:path` SSH form and `http://` URLs as written. Octopus stores a padded URL verbatim, so it round-trips.").Build()
	attributes["default_branch"] = util.ResourceString().Required().Validators(platformHubVersionControlDefaultBranchValidator{}).
		Description("The default branch of the git repository. Octopus refuses a name that is not a valid git branch name, such as one containing a space (`'my branch' is not a valid branch name.`), and it refuses surrounding whitespace rather than trimming it. Names containing a slash, such as `feature/x`, are accepted.").Build()
	attributes["base_path"] = util.ResourceString().Required().Validators(platformHubVersionControlBasePathValidator{}).
		Description("The base path within the repository. Octopus stores this value verbatim, so surrounding whitespace, absolute paths and `..` segments are all accepted without any check.").Build()
	attributes["protected_branch_name_patterns"] = util.ResourceSet(types.StringType).
		Optional().Computed().DefaultEmpty().
		Validators(platformHubVersionControlProtectedPatternsValidator{}).
		Description("Branch name patterns that are protected in addition to the default branch. Octopus does not keep these in a meaningful order, so the order they are written in here is not significant.").Build()
	attributes["username"] = util.ResourceString().Required().Sensitive().
		Validators(platformHubVersionControlUsernameValidator{}).
		Description("The username for authentication. Octopus stores it verbatim, so surrounding whitespace round-trips.").Build()
	attributes["password"] = util.ResourceString().Required().Sensitive().
		Validators(platformHubVersionControlPasswordValidator{}).
		Description("The password for authentication. Octopus never returns it, so an imported resource needs one apply to write it back.").Build()

	return schema.Schema{
		Description: "This resource manages Platform Hub version control settings with username and password authentication in Octopus Deploy. Platform Hub has one set of version control settings per Octopus instance, so declare only one Platform Hub version control settings resource. Destroying this resource only removes it from Terraform state and leaves the settings on the server.",
		Attributes:  attributes,
	}
}

type PlatformHubVersionControlUsernamePasswordSettingsResourceModel struct {
	Username types.String `tfsdk:"username"`
	Password types.String `tfsdk:"password"`

	PlatformHubVersionControlSettingsCommonModel
	ResourceModel
}
