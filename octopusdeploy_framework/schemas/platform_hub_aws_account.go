package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	PlatformHubAwsAccountResourceName   = "platform_hub_aws_account"
	PlatformHubAwsAccountDatasourceName = "platform_hub_aws_accounts"
)

type PlatformHubAwsAccountSchema struct{}

var _ EntitySchema = PlatformHubAwsAccountSchema{}

type PlatformHubAwsAccountModel struct {
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	AccessKey   types.String `tfsdk:"access_key"`
	SecretKey   types.String `tfsdk:"secret_key"`

	ResourceModel
}

func (a PlatformHubAwsAccountSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages a Platform Hub AWS account in Octopus Deploy. Platform Hub accounts belong to the whole Octopus instance rather than to a space: the name is unique across every space, ignoring case, and the account is the same whichever space the provider is configured for. " +
			"Octopus trims the surrounding white space from the name, the access key and the description as it stores them and answers the trimmed value, and stores a text that is a date and time in another form, so the provider refuses such values while planning. " +
			"Octopus stores a region with the account, which this resource does not manage; it keeps the region Octopus holds when it updates the account.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"name": util.ResourceString().
				Required().
				Description("The name of this AWS account. It must be unique across the whole Octopus instance, ignoring case - Platform Hub accounts are not scoped to a space - and a second account with the same name is refused with `This account name has already been used. Please choose a different name.` " +
					"It cannot be blank or `all` in any case, and is limited to 200 characters counted in UTF-16 code units. Octopus removes surrounding white space from it, and stores a text that is a date and time in another form, so such values are refused here.").
				Validators(platformHubAwsAccountNameValidator{}).
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The description of this AWS account. Octopus removes surrounding white space from it and refuses more than 10240 characters counted in UTF-16 code units, and stores a text that is a date and time in another form, so such values are refused here. Leaving it out resets the description Octopus holds.").
				Validators(platformHubAwsAccountDescriptionValidator{}).
				Build(),
			"access_key": util.ResourceString().
				Required().
				Description("The access key for the AWS account. It must not be blank; Octopus refuses a blank one with `Access Key is required.` " +
					"Octopus removes surrounding white space from it, and stores a text that is a date and time in another form, so such values are refused here. Octopus does not check the key when the account is saved; it is used when a deployment or an account test signs a request with it.").
				Validators(platformHubAwsAccountAccessKeyValidator{}).
				Build(),
			"secret_key": util.ResourceString().
				Required().
				Sensitive().
				Description("The secret key for the AWS account. It must not be blank. Octopus never returns it, so a key that was changed in Octopus is not shown in a plan, and the first plan after an import writes this value. " +
					"Octopus stores the key exactly as it is written, so a line break at the end, as `file()` returns it, makes the key useless; the plan warns about surrounding white space. Use `trimspace()` to remove it. A key that is a date and time is refused, because Octopus stores it in another form and no plan can show the difference.").
				Validators(platformHubAwsAccountSecretKeyValidator{}).
				Build(),
		},
	}
}

func (a PlatformHubAwsAccountSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Use this data source to retrieve information about Platform Hub AWS accounts in Octopus Deploy.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":   util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
			"name": util.DataSourceString().Optional().Description("The name of the AWS account to filter by.").Build(),
			"skip": util.DataSourceInt64().Optional().Description("The number of records to skip.").Build(),
			"take": util.DataSourceInt64().Optional().Description("The number of records to take.").Build(),
			"aws_accounts": datasourceSchema.ListNestedAttribute{
				Computed:    true,
				Optional:    false,
				Description: "Provides information about existing Platform Hub AWS accounts.",
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: GetPlatformHubAwsAccountDatasourceAttributes(),
				},
			},
		},
	}
}

func GetPlatformHubAwsAccountDatasourceAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"id":          util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
		"name":        util.DataSourceString().Computed().Description("The name of this AWS account.").Build(),
		"description": util.DataSourceString().Computed().Description("The description of this AWS account.").Build(),
		"access_key":  util.DataSourceString().Computed().Description("The access key for the AWS account.").Build(),
	}
}
