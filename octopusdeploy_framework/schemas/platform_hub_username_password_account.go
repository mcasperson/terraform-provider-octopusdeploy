package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	PlatformHubUsernamePasswordAccountResourceName   = "platform_hub_username_password_account"
	PlatformHubUsernamePasswordAccountDatasourceName = "platform_hub_username_password_accounts"
)

type PlatformHubUsernamePasswordAccountSchema struct{}

var _ EntitySchema = PlatformHubUsernamePasswordAccountSchema{}

type PlatformHubUsernamePasswordAccountModel struct {
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Username    types.String `tfsdk:"username"`
	Password    types.String `tfsdk:"password"`

	ResourceModel
}

func (a PlatformHubUsernamePasswordAccountSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages a Platform Hub Username-Password account in Octopus Deploy.",
		Attributes: map[string]resourceSchema.Attribute{
			"id":          GetIdResourceSchema(),
			"name": util.ResourceString().Required().
				Description("The name of this Username-Password account. It must be unique across the whole Octopus instance, ignoring case - Platform Hub accounts are not scoped to a space. Octopus trims surrounding white space from it, refuses a blank name, one over 200 characters, and \"all\" in any case, and stores a date and time in another form, so such values are refused here.").
				Validators(platformHubUsernamePasswordAccountNameValidator{}).
				Build(),
			"description": util.ResourceString().Optional().Computed().Default("").
				Description("The description of this Username-Password account. Octopus trims surrounding white space from it, refuses more than 10240 characters, and stores a date and time in another form, so such values are refused here. Leaving it out resets the description Octopus holds.").
				Validators(platformHubUsernamePasswordAccountDescriptionValidator{}).
				Build(),
			"username": util.ResourceString().
				Required().
				Description("The username for the account. Octopus trims surrounding white space from it, refuses a blank username, and stores a date and time in another form, so such values are refused here.").
				Validators(platformHubUsernamePasswordAccountUsernameValidator{}).
				Build(),
			"password": util.ResourceString().
				Required().
				Sensitive().
				Description("The password for the account. Octopus stores a blank password, which makes sign-ins with it fail, and stores a padded password exactly as written, and stores a date and time in another form, so blank and date-like values are refused here and padded ones warn. Octopus never returns the password, so a password changed in Octopus out of band is invisible to the plan.").
				Validators(platformHubUsernamePasswordAccountPasswordValidator{}).
				Build(),
		},
	}
}

func (a PlatformHubUsernamePasswordAccountSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Use this data source to retrieve information about Platform Hub Username-Password accounts in Octopus Deploy.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":   util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
			"name": util.DataSourceString().Optional().Description("The name of the Username-Password account to filter by.").Build(),
			"skip": util.DataSourceInt64().Optional().Description("The number of records to skip.").Build(),
			"take": util.DataSourceInt64().Optional().Description("The number of records to take.").Build(),
			"username_password_accounts": datasourceSchema.ListNestedAttribute{
				Computed:    true,
				Optional:    false,
				Description: "Provides information about existing Platform Hub Username-Password accounts.",
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: GetPlatformHubUsernamePasswordAccountDatasourceAttributes(),
				},
			},
		},
	}
}

func GetPlatformHubUsernamePasswordAccountDatasourceAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"id":          util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
		"name":        util.DataSourceString().Computed().Description("The name of this Username-Password account.").Build(),
		"description": util.DataSourceString().Computed().Description("The description of this Username-Password account.").Build(),
		"username":    util.DataSourceString().Computed().Description("The username for the account.").Build(),
	}
}
