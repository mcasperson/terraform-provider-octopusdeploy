package schemas

import (
	"fmt"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	PlatformHubGenericOidcAccountResourceName        = "platform_hub_generic_oidc_account"
	PlatformHubGenericOidcAccountDatasourceName      = "platform_hub_generic_oidc_accounts"
	PlatformHubGenericOidcAccountType                = "GenericOidcAccount"
	PlatformHubGenericOidcAccountResourceDescription = "Platform Hub Generic OIDC account"
)

type PlatformHubGenericOidcAccountSchema struct{}

var _ EntitySchema = PlatformHubGenericOidcAccountSchema{}

type PlatformHubGenericOidcAccountModel struct {
	Name                 types.String `tfsdk:"name"`
	Description          types.String `tfsdk:"description"`
	ExecutionSubjectKeys types.Set    `tfsdk:"execution_subject_keys"`
	Audience             types.String `tfsdk:"audience"`

	ResourceModel
}

func (a PlatformHubGenericOidcAccountSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages a " + PlatformHubGenericOidcAccountResourceDescription + " in Octopus Deploy. Octopus mints an OpenID Connect token for the account, which has to be exchanged for an access token by the system that uses it. Platform Hub accounts belong to the whole Octopus instance rather than to a space, so they have no environment or tenant scoping, and the name is unique across the instance, ignoring case. Octopus removes surrounding white space from the name, the description and the audience as it stores them, and reads a text that is a date and time in another form, so the plan refuses such values. Every attribute this resource manages that is left out is reset by the next update; the custom claims and the health check and account test subject keys this resource does not manage keep what Octopus holds.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"name": util.ResourceString().
				Required().
				Description("The name of this Generic OIDC account. It must be unique across the whole Octopus instance, ignoring case - Platform Hub accounts are not scoped to a space - and a second account with the same name is refused with `This account name has already been used. Please choose a different name.` " +
					"It cannot be blank or `all` in any case, and is limited to " + fmt.Sprint(MaximumGenericOidcAccountNameLength) + " characters. Octopus removes surrounding white space from it, and reads a text that is a date and time in another form, so such values are refused here.").
				Validators(platformHubGenericOidcAccountNameValidator{}).
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The description of this Generic OIDC account. Octopus removes surrounding white space from it and refuses more than " + fmt.Sprint(MaximumGenericOidcAccountDescriptionLength) + " characters, and reads a text that is a date and time in another form, so such values are refused here. Leaving it out resets the description Octopus holds.").
				Validators(platformHubGenericOidcAccountDescriptionValidator{}).
				Build(),
			"execution_subject_keys": util.ResourceSet(types.StringType).
				Optional().
				Computed().
				Description("The claims Octopus puts in the token it mints for a deployment or a runbook run. Valid keys are `space`, `project`, `project-group`, `runbook`, `tenant`, `environment`, `account` and `type`. Octopus stores any other key and leaves it out of the token, so the plan warns about it; it leaves out `tenant` and `runbook` when the deployment has none. Without a valid key it uses `space`, `project`, `environment` and `tenant`. Leaving this out resets the keys Octopus holds.").
				Validators(noNullElementsValidator{}, newPlatformHubSubjectKeyValidator("execution_subject_keys", platformHubOIDCExecutionSubjectKeys, "`space`, `project`, `environment` and `tenant`")).
				Build(),
			"audience": util.ResourceString().
				Optional().
				Computed().
				Description("The audience the token is minted for. Octopus removes surrounding white space from it, and reads a text that is a date and time in another form, so such values are refused here. Unlike the GCP OpenID Connect account, Octopus stores a blank audience for this account type, and leaving the attribute out resets the audience Octopus holds.").
				Validators(platformHubGenericOidcAccountAudienceValidator{}).
				Build(),
		},
	}
}

func (a PlatformHubGenericOidcAccountSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Use this data source to retrieve information about Platform Hub Generic OIDC accounts in Octopus Deploy.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":   util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
			"name": util.DataSourceString().Optional().Description("The name of the Generic OIDC account to filter by.").Build(),
			"skip": util.DataSourceInt64().Optional().Description("The number of records to skip.").Build(),
			"take": util.DataSourceInt64().Optional().Description("The number of records to take.").Build(),
			"generic_oidc_accounts": datasourceSchema.ListNestedAttribute{
				Computed:    true,
				Optional:    false,
				Description: "Provides information about existing Platform Hub Generic OIDC accounts.",
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: GetPlatformHubGenericOidcAccountDatasourceAttributes(),
				},
			},
		},
	}
}

func GetPlatformHubGenericOidcAccountDatasourceAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"id":                     util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
		"name":                   util.DataSourceString().Computed().Description("The name of this Generic OIDC account.").Build(),
		"description":            util.DataSourceString().Computed().Description("The description of this Generic OIDC account.").Build(),
		"execution_subject_keys": util.DataSourceSet(types.StringType).Computed().Description("Keys to include in a deployment or runbook.").Build(),
		"audience":               util.DataSourceString().Computed().Description("The audience associated with this account.").Build(),
	}
}
