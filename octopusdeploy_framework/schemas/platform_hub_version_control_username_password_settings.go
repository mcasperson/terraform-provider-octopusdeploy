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
	return schema.Schema{
		Description: "This resource manages Platform Hub version control settings with username and password authentication in Octopus Deploy. Platform Hub has one set of version control settings per Octopus instance, so declare only one Platform Hub version control settings resource. Destroying this resource only removes it from Terraform state and leaves the settings on the server.",
		Attributes: map[string]schema.Attribute{
			"id":             GetIdResourceSchema(),
			"url":            util.ResourceString().Required().Description("The URL of the git repository.").Build(),
			"default_branch": util.ResourceString().Required().Description("The default branch of the git repository.").Build(),
			"base_path":      util.ResourceString().Required().Description("The base path within the repository.").Build(),
			"username":       util.ResourceString().Required().Sensitive().Description("The username for authentication.").Build(),
			"password":       util.ResourceString().Required().Sensitive().Description("The password for authentication. Octopus never returns it, so an imported resource needs one apply to write it back.").Build(),
		},
	}
}

type PlatformHubVersionControlUsernamePasswordSettingsResourceModel struct {
	URL           types.String `tfsdk:"url"`
	DefaultBranch types.String `tfsdk:"default_branch"`
	BasePath      types.String `tfsdk:"base_path"`
	Username      types.String `tfsdk:"username"`
	Password      types.String `tfsdk:"password"`

	ResourceModel
}
