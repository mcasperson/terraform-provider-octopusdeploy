package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	PlatformHubGcpAccountResourceName   = "platform_hub_gcp_account"
	PlatformHubGcpAccountDatasourceName = "platform_hub_gcp_accounts"
)

type PlatformHubGcpAccountSchema struct{}

var _ EntitySchema = PlatformHubGcpAccountSchema{}

type PlatformHubGcpAccountModel struct {
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	JsonKey     types.String `tfsdk:"json_key"`

	ResourceModel
}

func (a PlatformHubGcpAccountSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages a Platform Hub GCP account in Octopus Deploy. Platform Hub accounts belong to the whole Octopus instance rather than to a space: the name is unique across every space, ignoring case, and the account is the same whichever space the provider is configured for. " +
			"Octopus trims the surrounding white space from the name and the description as it stores them and answers the trimmed value, and stores a text that is a date and time in another form, so the provider refuses such values while planning.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"name": util.ResourceString().
				Required().
				Description("The name of this GCP account. It must be unique across the whole Octopus instance, ignoring case - Platform Hub accounts are not scoped to a space - and a second account with the same name is refused with `This account name has already been used. Please choose a different name.` " +
					"It cannot be blank or `all` in any case, and is limited to 200 characters counted in UTF-16 code units. Octopus removes surrounding white space from it, and stores a text that is a date and time in another form, so such values are refused here.").
				Validators(platformHubGcpAccountNameValidator{}).
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The description of this GCP account. Octopus removes surrounding white space from it and refuses more than 10240 characters counted in UTF-16 code units, and stores a text that is a date and time in another form, so such values are refused here. Leaving it out resets the description Octopus holds.").
				Validators(platformHubGcpAccountDescriptionValidator{}).
				Build(),
			"json_key": util.ResourceString().
				Required().
				Sensitive().
				Description("The base64 encoding of the Google Cloud service account key file. Octopus base64-decodes this value when it tests the account and reads the result as the key file, so a raw JSON key - the JSON of the key file itself - stores and then fails every account test; the plan warns when this value is not base64 text that decodes to a key file. Use `filebase64(\"service-account-key.json\")` or `base64encode(file(\"service-account-key.json\"))`. " +
					"Octopus stores the key exactly as it is written and never returns it, so a key that was changed in Octopus is not shown in a plan, the first plan after an import writes this value, and the diagnostics of this attribute never print the key. It must not be blank, and a text that is a date and time is refused, because Octopus stores it in another form.").
				Validators(platformHubGcpAccountJsonKeyValidator{}).
				Build(),
		},
	}
}

func (a PlatformHubGcpAccountSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Use this data source to retrieve information about Platform Hub GCP accounts in Octopus Deploy.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":   util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
			"name": util.DataSourceString().Optional().Description("The name of the GCP account to filter by.").Build(),
			"skip": util.DataSourceInt64().Optional().Description("The number of records to skip.").Build(),
			"take": util.DataSourceInt64().Optional().Description("The number of records to take.").Build(),
			"gcp_accounts": datasourceSchema.ListNestedAttribute{
				Computed:    true,
				Optional:    false,
				Description: "Provides information about existing Platform Hub GCP accounts.",
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: GetPlatformHubGcpAccountDatasourceAttributes(),
				},
			},
		},
	}
}

func GetPlatformHubGcpAccountDatasourceAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"id":          util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
		"name":        util.DataSourceString().Computed().Description("The name of this GCP account.").Build(),
		"description": util.DataSourceString().Computed().Description("The description of this GCP account.").Build(),
	}
}
