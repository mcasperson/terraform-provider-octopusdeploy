package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	GitCredentialResourceName   = "git_credential"
	GitCredentialDatasourceName = "git_credentials"
)

type GitCredentialSchema struct{}

var _ EntitySchema = GitCredentialSchema{}

func (g GitCredentialSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages a Git credential in Octopus Deploy.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"space_id": util.ResourceString().
				Optional().
				Computed().
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown(), stringplanmodifier.RequiresReplace()).
				Description("The space ID associated with this Git Credential. Octopus keeps a credential in the space it was created in and refuses to move it, so changing this replaces the credential. Leave it out to use the space the provider connects with.").
				Validators(gitCredentialSpaceIDValidator{}).
				Build(),
			"name": util.ResourceString().
				Required().
				Description("The name of this Git Credential. Octopus trims it, stores at most 200 characters, and refuses a name another credential in the space already holds, ignoring case.").
				Validators(gitCredentialNameValidator{}).
				Build(),
			"description": util.ResourceString().
				Optional().
				Computed().
				Default("").
				Description("The description of this Git Credential. Octopus trims it and stores at most 10240 characters. Leaving it out writes an empty description, which removes one Octopus holds.").
				Validators(gitCredentialDescriptionValidator{}).
				Build(),
			"type": util.ResourceString().
				Optional().
				Description("The Git credential authentication type. This resource manages username and password credentials only, and the attribute is never sent to Octopus, so the only accepted value is UsernamePassword. Manage an SSH key credential with octopusdeploy_ssh_key_git_credential.").
				Validators(gitCredentialTypeValidator{}).
				Build(),
			"username": util.ResourceString().
				Required().
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
				Description("The username for the Git credential. Octopus stores it exactly as it is written, and refuses a blank one.").
				Validators(gitCredentialUsernameValidator{}).
				Build(),
			"password": util.ResourceString().
				Required().
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
				Sensitive().
				Description("The password for the Git credential.").
				Validators(stringvalidator.LengthAtLeast(1)).
				Build(),
			"repository_restrictions": gitCredentialRepositoryRestrictionAttribute(),
		},
	}
}

func gitCredentialRepositoryRestrictionAttribute() resourceSchema.SingleNestedAttribute {
	return resourceSchema.SingleNestedAttribute{
		Description: "Sets the repository restrictions associated with the Git credential.",
		Attributes: map[string]resourceSchema.Attribute{
			"enabled": util.ResourceBool().
				Description("Whether repository restrictions are enabled. Octopus refuses an enabled restriction whose allowed_repositories is empty, and discards the list when the restriction is disabled.").
				Required().
				Build(),
			"allowed_repositories": util.ResourceSet(types.StringType).
				Description("Set of allowed repository URL's. Each entry is a Git remote URL, in the scp form user@host:path or as an absolute URI, and the '*' wildcard may only appear at the end. Octopus trims each entry when it stores it, and discards the whole list when enabled is false.").
				Required().
				Validators(noNullElementsValidator{}, setvalidator.ValueStringsAre(gitCredentialRepositoryURLValidator{})).
				Build(),
		},
		Optional: true,
		Computed: true,
		Default: objectdefault.StaticValue(
			util.ObjectValue(
				map[string]attr.Type{
					"enabled":              types.BoolType,
					"allowed_repositories": types.SetType{ElemType: types.StringType},
				},
				map[string]attr.Value{
					"enabled":              types.BoolValue(false),
					"allowed_repositories": types.SetValueMust(types.StringType, make([]attr.Value, 0)),
				},
			),
		),
	}
}

func (g GitCredentialSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Use this data source to retrieve information about Git credentials in Octopus Deploy.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":       util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
			"space_id": util.DataSourceString().Optional().Description("The space ID associated with this Git Credential.").Build(),
			"name":     util.DataSourceString().Optional().Description("The name of the Git Credential to filter by.").Build(),
			"skip":     util.DataSourceInt64().Optional().Description("The number of records to skip.").Build(),
			"take":     util.DataSourceInt64().Optional().Description("The number of records to take.").Build(),
			"git_credentials": datasourceSchema.ListNestedAttribute{
				Computed:    true,
				Optional:    false,
				Description: "Provides information about existing GitCredentials.",
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: GetGitCredentialDatasourceAttributes(),
				},
			},
		},
	}
}

func GetGitCredentialDatasourceAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"id":                      util.DataSourceString().Computed().Description("The unique ID for this resource.").Build(),
		"space_id":                util.DataSourceString().Computed().Description("The space ID associated with this Git Credential.").Build(),
		"name":                    util.DataSourceString().Computed().Description("The name of this Git Credential.").Build(),
		"description":             util.DataSourceString().Computed().Description("The description of this Git Credential.").Build(),
		"type":                    util.DataSourceString().Computed().Description("The Git credential authentication type.").Build(),
		"username":                util.DataSourceString().Computed().Description("The username for the Git credential.").Build(),
		"repository_restrictions": gitCredentialRepositoryRestrictionDataSourceAttribute(),
	}
}

func gitCredentialRepositoryRestrictionDataSourceAttribute() datasourceSchema.SingleNestedAttribute {
	return datasourceSchema.SingleNestedAttribute{
		Description: "Sets the repository restrictions associated with the Git credential.",
		Attributes: map[string]datasourceSchema.Attribute{
			"enabled": util.ResourceBool().
				Description("Whether repository restrictions are enabled.").
				Computed().
				Build(),
			"allowed_repositories": util.ResourceSet(types.StringType).
				Description("Set of allowed repository URL's.").
				Computed().
				Build(),
		},
		Computed: true,
	}
}
