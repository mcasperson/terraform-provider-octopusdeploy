package schemas

import (
	"context"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	SshKeyGitCredentialResourceDescription = "SSH key Git credential"
	SshKeyGitCredentialResourceName        = "ssh_key_git_credential"
	SshKeyGitCredentialDataSourceName      = "ssh_key_git_credentials"

	PlatformHubSshKeyGitCredentialResourceDescription = "Platform Hub SSH key Git credential"
	PlatformHubSshKeyGitCredentialResourceName        = "platform_hub_ssh_key_git_credential"
	PlatformHubSshKeyGitCredentialDataSourceName      = "platform_hub_ssh_key_git_credentials"
)

// SshKeyGitCredentialRepositoryRestrictionsModel mirrors the nested
// repository_restrictions attribute shared with octopusdeploy_git_credential.
type SshKeyGitCredentialRepositoryRestrictionsModel struct {
	Enabled             types.Bool `tfsdk:"enabled"`
	AllowedRepositories types.Set  `tfsdk:"allowed_repositories"`
}

// PlatformHubSshKeyGitCredentialResourceModel holds the attributes common to
// both SSH key credential resources. Platform Hub credentials belong to no
// space, so only the space-scoped model adds space_id.
type PlatformHubSshKeyGitCredentialResourceModel struct {
	Name                   types.String                                    `tfsdk:"name"`
	Description            types.String                                    `tfsdk:"description"`
	Username               types.String                                    `tfsdk:"username"`
	PrivateKey             types.String                                    `tfsdk:"private_key"`
	Passphrase             types.String                                    `tfsdk:"passphrase"`
	KeyName                types.String                                    `tfsdk:"key_name"`
	PrivateKeyFingerprint  types.String                                    `tfsdk:"private_key_fingerprint"`
	RepositoryRestrictions *SshKeyGitCredentialRepositoryRestrictionsModel `tfsdk:"repository_restrictions"`

	ResourceModel
}

type SshKeyGitCredentialResourceModel struct {
	SpaceID types.String `tfsdk:"space_id"`

	PlatformHubSshKeyGitCredentialResourceModel
}

type SshKeyGitCredentialsDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	SpaceID     types.String `tfsdk:"space_id"`
	IDs         types.List   `tfsdk:"ids"`
	Name        types.String `tfsdk:"name"`
	PartialName types.String `tfsdk:"partial_name"`
	Skip        types.Int64  `tfsdk:"skip"`
	Take        types.Int64  `tfsdk:"take"`
	Credentials types.List   `tfsdk:"ssh_key_git_credentials"`
}

type PlatformHubSshKeyGitCredentialsDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	IDs         types.List   `tfsdk:"ids"`
	Name        types.String `tfsdk:"name"`
	PartialName types.String `tfsdk:"partial_name"`
	Skip        types.Int64  `tfsdk:"skip"`
	Take        types.Int64  `tfsdk:"take"`
	Credentials types.List   `tfsdk:"ssh_key_git_credentials"`
}

type SshKeyGitCredentialSchema struct{}

var _ EntitySchema = SshKeyGitCredentialSchema{}

type PlatformHubSshKeyGitCredentialSchema struct{}

var _ EntitySchema = PlatformHubSshKeyGitCredentialSchema{}

func (s SshKeyGitCredentialSchema) GetResourceSchema() resourceSchema.Schema {
	attributes := sshKeyGitCredentialResourceAttributes()
	attributes["space_id"] = util.ResourceString().
		Optional().
		Computed().
		PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown(), stringplanmodifier.RequiresReplace()).
		Description("The space ID associated with this SSH key Git credential. Octopus keeps a credential in the space it was created in and refuses to move it, so changing this replaces the credential. Leave it out to use the space the provider connects with.").
		Validators(gitCredentialSpaceIDValidator{}).
		Build()

	return resourceSchema.Schema{
		Description: "Manages a Git credential that authenticates with an SSH key in Octopus Deploy. " +
			"Use `octopusdeploy_git_credential` for a credential that authenticates with a username and password.",
		Attributes: attributes,
	}
}

func (s PlatformHubSshKeyGitCredentialSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages a Platform Hub Git credential that authenticates with an SSH key in Octopus Deploy. " +
			"Use `octopusdeploy_platform_hub_git_credential` for a credential that authenticates with a username and password.",
		Attributes: sshKeyGitCredentialResourceAttributes(),
	}
}

func sshKeyGitCredentialResourceAttributes() map[string]resourceSchema.Attribute {
	return map[string]resourceSchema.Attribute{
		"id": GetIdResourceSchema(),
		"name": util.ResourceString().
			Required().
			Validators(gitCredentialNameValidator{}).
			Description("The name of this Git credential. Octopus trims it, stores at most 200 characters, and refuses a longer name with a database error.").
			Build(),
		"description": util.ResourceString().
			Optional().
			Computed().
			Default("").
			Validators(gitCredentialDescriptionValidator{}).
			Description("The description of this Git credential. Octopus trims it and stores at most 10240 characters.").
			Build(),
		"username": resourceSchema.StringAttribute{
			Description: "The username Octopus connects as, such as `git`. Leave it unset when the repository URLs " +
				"name the user themselves (`git@github.com:org/repo.git`). Octopus keeps the existing username when it " +
				"is sent an empty one, so removing a username replaces the credential.",
			Optional: true,
			Computed: true,
			Default:  stringdefault.StaticString(""),
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.RequiresReplaceIf(
					SshKeyGitCredentialUsernameRemoved,
					"Octopus cannot clear the username of an SSH key Git credential",
					"Octopus cannot clear the username of an SSH key Git credential",
				),
			},
		},
		"private_key": resourceSchema.StringAttribute{
			Description: "The private key, in OpenSSH or PEM format. Octopus never returns it, so the provider keeps " +
				"the value it was given and cannot detect a key changed outside Terraform; `private_key_fingerprint` " +
				"reports which key Octopus holds.",
			Required:  true,
			Sensitive: true,
			Validators: []validator.String{
				stringvalidator.LengthAtLeast(1),
			},
		},
		"passphrase": resourceSchema.StringAttribute{
			Description: "The passphrase that decrypts `private_key`, when the key is encrypted. Octopus decrypts the " +
				"key once and stores it unencrypted, so the passphrase is not stored and is sent again only with the key.",
			Optional:  true,
			Sensitive: true,
		},
		"key_name": util.ResourceString().
			Optional().
			Computed().
			Default("").
			Description("A label for the key, shown alongside the credential in Octopus.").
			Build(),
		"private_key_fingerprint": resourceSchema.StringAttribute{
			Description: "The SHA256 fingerprint of the key Octopus holds, in the form `ssh-keygen -l` prints it.",
			Computed:    true,
		},
		"repository_restrictions": sshKeyGitCredentialRepositoryRestrictionAttribute(),
	}
}

// sshKeyGitCredentialRepositoryRestrictionAttribute reuses the shape of the
// username/password credentials, with a description of the extra rules Octopus
// applies to SSH URLs.
func sshKeyGitCredentialRepositoryRestrictionAttribute() resourceSchema.SingleNestedAttribute {
	attribute := gitCredentialRepositoryRestrictionAttribute()
	attribute.Description = "Restricts the credential to the listed repositories. Every allowed repository of an SSH " +
		"key credential must be an `ssh://` or SCP-style (`git@host:path`) URL, and its host must already be an " +
		"SSH known host (`octopusdeploy_ssh_known_host`)."
	// The shared validator accepts any absolute URI, but Octopus rejects an
	// https:// or ftp:// entry for an SSH key credential, so validate the
	// SSH-only shapes here.
	repositories := attribute.Attributes["allowed_repositories"].(resourceSchema.SetAttribute)
	repositories.Validators = []validator.Set{
		noNullElementsValidator{},
		setvalidator.ValueStringsAre(sshKeyGitCredentialRepositoryURLValidator{}),
	}
	attribute.Attributes["allowed_repositories"] = repositories
	return attribute
}

// SshKeyGitCredentialUsernameRemoved replaces the credential when a username is
// removed. Octopus ignores an empty username on modify, so an in-place update
// would leave the old one behind and the apply would answer inconsistently.
func SshKeyGitCredentialUsernameRemoved(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	if req.StateValue.IsNull() || req.StateValue.IsUnknown() || req.PlanValue.IsUnknown() {
		return
	}

	resp.RequiresReplace = req.StateValue.ValueString() != "" && req.PlanValue.ValueString() == ""
}

func (s SshKeyGitCredentialSchema) GetDatasourceSchema() datasourceSchema.Schema {
	attributes := sshKeyGitCredentialDatasourceFilterAttributes()
	attributes["space_id"] = datasourceSchema.StringAttribute{
		Description: "The space to search. Defaults to the space the provider is configured with.",
		Optional:    true,
	}
	attributes["ssh_key_git_credentials"] = datasourceSchema.ListNestedAttribute{
		Description: "The SSH key Git credentials that match the filters. Credentials that authenticate with a " +
			"username and password are never included; use `octopusdeploy_git_credentials` for those.",
		Computed: true,
		NestedObject: datasourceSchema.NestedAttributeObject{
			Attributes: sshKeyGitCredentialDatasourceElementAttributes(true),
		},
	}

	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(SshKeyGitCredentialResourceDescription + "s"),
		Attributes:  attributes,
	}
}

func (s PlatformHubSshKeyGitCredentialSchema) GetDatasourceSchema() datasourceSchema.Schema {
	attributes := sshKeyGitCredentialDatasourceFilterAttributes()
	attributes["ssh_key_git_credentials"] = datasourceSchema.ListNestedAttribute{
		Description: "The Platform Hub SSH key Git credentials that match the filters. Credentials that " +
			"authenticate with a username and password are never included.",
		Computed: true,
		NestedObject: datasourceSchema.NestedAttributeObject{
			Attributes: sshKeyGitCredentialDatasourceElementAttributes(false),
		},
	}

	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(PlatformHubSshKeyGitCredentialResourceDescription + "s"),
		Attributes:  attributes,
	}
}

func sshKeyGitCredentialDatasourceFilterAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"id":   GetIdDatasourceSchema(true),
		"ids":  GetQueryIDsDatasourceSchema(),
		"skip": GetQuerySkipDatasourceSchema(),
		"take": GetQueryTakeDatasourceSchema(),
		"name": datasourceSchema.StringAttribute{
			Description: "A filter to search by the whole name, compared without regard to case.",
			Optional:    true,
		},
		"partial_name": datasourceSchema.StringAttribute{
			Description: "A filter to search by part of the name, compared without regard to case.",
			Optional:    true,
		},
	}
}

func sshKeyGitCredentialDatasourceElementAttributes(spaceScoped bool) map[string]datasourceSchema.Attribute {
	attributes := map[string]datasourceSchema.Attribute{
		"id":                      GetIdDatasourceSchema(true),
		"name":                    util.DataSourceString().Computed().Description("The name of this Git credential.").Build(),
		"description":             util.DataSourceString().Computed().Description("The description of this Git credential.").Build(),
		"username":                util.DataSourceString().Computed().Description("The username Octopus connects as.").Build(),
		"key_name":                util.DataSourceString().Computed().Description("The label of the key.").Build(),
		"private_key_fingerprint": util.DataSourceString().Computed().Description("The SHA256 fingerprint of the key Octopus holds.").Build(),
		"repository_restrictions": gitCredentialRepositoryRestrictionDataSourceAttribute(),
	}
	if spaceScoped {
		attributes["space_id"] = util.DataSourceString().Computed().Description("The space ID associated with this Git credential.").Build()
	}
	return attributes
}

// SshKeyGitCredentialObjectType is the attribute type of one element of a
// data source's ssh_key_git_credentials list.
func SshKeyGitCredentialObjectType(spaceScoped bool) map[string]attr.Type {
	attributeTypes := map[string]attr.Type{
		"id":                      types.StringType,
		"name":                    types.StringType,
		"description":             types.StringType,
		"username":                types.StringType,
		"key_name":                types.StringType,
		"private_key_fingerprint": types.StringType,
		"repository_restrictions": types.ObjectType{AttrTypes: SshKeyGitCredentialRepositoryRestrictionsObjectType()},
	}
	if spaceScoped {
		attributeTypes["space_id"] = types.StringType
	}
	return attributeTypes
}

func SshKeyGitCredentialRepositoryRestrictionsObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"enabled":              types.BoolType,
		"allowed_repositories": types.SetType{ElemType: types.StringType},
	}
}
