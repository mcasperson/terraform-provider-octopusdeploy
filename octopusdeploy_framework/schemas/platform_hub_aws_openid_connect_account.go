package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	PlatformHubAwsOpenIDConnectAccountResourceName = "platform_hub_aws_openid_connect_account"
)

type PlatformHubAwsOpenIDConnectAccountSchema struct{}

type PlatformHubAwsOpenIDConnectAccountModel struct {
	Name                   types.String `tfsdk:"name"`
	Description            types.String `tfsdk:"description"`
	RoleArn                types.String `tfsdk:"role_arn"`
	SessionDuration        types.String `tfsdk:"session_duration"`
	ExecutionSubjectKeys   types.Set    `tfsdk:"execution_subject_keys"`
	HealthSubjectKeys      types.Set    `tfsdk:"health_subject_keys"`
	AccountTestSubjectKeys types.Set    `tfsdk:"account_test_subject_keys"`

	ResourceModel
}

func (a PlatformHubAwsOpenIDConnectAccountSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages a Platform Hub AWS OpenID Connect account in Octopus Deploy. Platform Hub accounts belong to the whole Octopus instance rather than to a space: the name is unique across every space, ignoring case, and the account is the same whichever space the provider is configured for. " +
			"Octopus trims the surrounding white space from the name, the description, the role ARN and the session duration as it stores them and answers the trimmed value, and stores a text that is a date and time in another form, so the provider refuses such values while planning. " +
			"Octopus stores a region and custom claims with the account, which this resource does not manage; it keeps the region and the custom claims Octopus holds when it updates the account.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"name": util.ResourceString().
				Required().
				Description("The name of this Platform Hub AWS OpenID Connect account. It must be unique across the whole Octopus instance, ignoring case - Platform Hub accounts are not scoped to a space - and a second account with the same name is refused with `This account name has already been used. Please choose a different name.` " +
					"It cannot be blank or `all` in any case, and is limited to 200 characters counted in UTF-16 code units. Octopus removes surrounding white space from it, and stores a text that is a date and time in another form, so such values are refused here.").
				Validators(platformHubAwsOIDCAccountNameValidator{}).
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("A user-friendly description of this Platform Hub AWS OpenID Connect account. Octopus removes surrounding white space from it and refuses more than 10240 characters counted in UTF-16 code units, and stores a text that is a date and time in another form, so such values are refused here. Leaving it out resets the description Octopus holds.").
				Validators(platformHubAwsOIDCAccountDescriptionValidator{}).
				Build(),
			"role_arn": util.ResourceString().
				Required().
				Description("The Amazon Resource Name (ARN) of the role that Octopus assumes with the OpenID Connect token it mints, such as `arn:aws:iam::123456789012:role/octopus`. It must not be blank. Octopus does not check the form, so the plan warns about a value that is not the ARN of a role. Octopus removes surrounding white space from it, and stores a text that is a date and time in another form, so such values are refused here.").
				Validators(platformHubAwsOIDCAccountRoleArnValidator{}).
				Build(),
			"session_duration": util.ResourceString().
				Optional().
				Computed().
				Default("3600").
				Description("The duration, in seconds, of the role session. `0` means the default. Octopus stores any text and only parses it when it assumes the role, so a value that is not a whole number is stored and then fails every deployment; AWS accepts 900 to 43200 seconds, up to the maximum of the role, so the plan warns about other values. Octopus stores the value untrimmed but answers it trimmed, so a value with white space around it is refused here. Leave the attribute out to use the default of 3600 seconds.").
				Validators(platformHubAwsOIDCAccountSessionDurationValidator{}).
				Build(),
			"execution_subject_keys": util.ResourceSet(types.StringType).
				Optional().
				Validators(noNullElementsValidator{}, newPlatformHubSubjectKeyValidator("execution_subject_keys", platformHubOIDCExecutionSubjectKeys, "`space`, `project`, `environment` and `tenant`")).
				Description("Keys to include in the subject of the token for a deployment or runbook run. Valid keys are `space`, `project`, `project-group`, `environment`, `tenant`, `account`, `runbook` and `type`. Octopus leaves out `tenant` without a tenant and `runbook` for a deployment. Octopus stores any other key, also one in upper case, and leaves it out of the subject, so the plan warns about it. Without a recognised key it uses `space`, `project`, `environment` and `tenant`. The order is not significant.").
				Build(),
			"health_subject_keys": util.ResourceSet(types.StringType).
				Optional().
				Validators(noNullElementsValidator{}, newPlatformHubSubjectKeyValidator("health_subject_keys", platformHubOIDCHealthSubjectKeys, "`space`, `account` and `target`")).
				Description("Keys to include in the subject of the token for a health check. Valid keys are `space`, `account`, `target` and `type`. Octopus leaves out `target` while it discovers targets in the cloud. Octopus stores any other key, also one in upper case, and leaves it out of the subject, so the plan warns about it. Without a recognised key it uses `space`, `account` and `target`. The order is not significant.").
				Build(),
			"account_test_subject_keys": util.ResourceSet(types.StringType).
				Optional().
				Validators(noNullElementsValidator{}, newPlatformHubSubjectKeyValidator("account_test_subject_keys", platformHubOIDCAccountTestKeys, "`space` and `account`")).
				Description("Keys to include in the subject of the token for an account test. Valid keys are `space`, `account` and `type`. Octopus stores any other key, also one in upper case, and leaves it out of the subject, so the plan warns about it. Without a recognised key it uses `space` and `account`. The order is not significant.").
				Build(),
		},
	}
}
