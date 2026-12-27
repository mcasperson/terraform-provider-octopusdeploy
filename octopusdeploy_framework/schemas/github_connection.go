package schemas

import (
	"regexp"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	GitHubConnectionResourceDescription = "GitHub connection"
	GitHubConnectionResourceName        = "github_connection"
	GitHubConnectionDataSourceName      = "github_connections"

	PlatformHubGitHubConnectionResourceDescription = "Platform Hub GitHub connection"
	PlatformHubGitHubConnectionResourceName        = "platform_hub_github_connection"
	PlatformHubGitHubConnectionDataSourceName      = "platform_hub_github_connections"
)

var gitHubNumericIDPattern = regexp.MustCompile(`^\s*\d+\s*$`)

// PlatformHubGitHubConnectionResourceModel holds the attributes common to both
// GitHub connection resources; only the space-scoped model adds space_id.
type PlatformHubGitHubConnectionResourceModel struct {
	InstallationID  types.String `tfsdk:"installation_id"`
	RepositoryIDs   types.Set    `tfsdk:"repository_ids"`
	Status          types.String `tfsdk:"status"`
	StatusMessage   types.String `tfsdk:"status_message"`
	AccountID       types.String `tfsdk:"account_id"`
	AccountLogin    types.String `tfsdk:"account_login"`
	AccountType     types.String `tfsdk:"account_type"`
	AllRepositories types.Bool   `tfsdk:"all_repositories"`
	Repositories    types.List   `tfsdk:"repositories"`

	ResourceModel
}

type GitHubConnectionResourceModel struct {
	SpaceID types.String `tfsdk:"space_id"`

	PlatformHubGitHubConnectionResourceModel
}

type GitHubConnectionsDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	SpaceID     types.String `tfsdk:"space_id"`
	IDs         types.List   `tfsdk:"ids"`
	Skip        types.Int64  `tfsdk:"skip"`
	Take        types.Int64  `tfsdk:"take"`
	Connections types.List   `tfsdk:"github_connections"`
}

type PlatformHubGitHubConnectionsDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	IDs         types.List   `tfsdk:"ids"`
	Skip        types.Int64  `tfsdk:"skip"`
	Take        types.Int64  `tfsdk:"take"`
	Connections types.List   `tfsdk:"github_connections"`
}

type GitHubConnectionSchema struct{}

var _ EntitySchema = GitHubConnectionSchema{}

type PlatformHubGitHubConnectionSchema struct{}

var _ EntitySchema = PlatformHubGitHubConnectionSchema{}

const gitHubConnectionPrerequisites = "Octopus creates and changes the connection on behalf of the user who owns the API " +
	"key, so before applying, that user must have authorized the Octopus GitHub App from the Octopus portal " +
	"(service accounts cannot), must be an administrator of every repository listed, and the Octopus Server must have " +
	"the GitHub App enabled, as Octopus Cloud does. Reading and deleting a connection needs none of that."

func (s GitHubConnectionSchema) GetResourceSchema() resourceSchema.Schema {
	attributes := gitHubConnectionResourceAttributes()
	attributes["space_id"] = resourceSchema.StringAttribute{
		Description: "The ID of the space the connection belongs to. Defaults to the space the provider is configured with.",
		Optional:    true,
		Computed:    true,
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.UseStateForUnknown(),
			stringplanmodifier.RequiresReplace(),
		},
	}

	return resourceSchema.Schema{
		Description: "Manages a space's connection to a GitHub App installation, which lets Config as Code projects " +
			"in the space use the listed repositories without a personal access token. A space can hold one " +
			"connection per installation.\n\n" + gitHubConnectionPrerequisites,
		Attributes: attributes,
	}
}

func (s PlatformHubGitHubConnectionSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages Platform Hub's connection to a GitHub App installation, which lets Platform Hub use the " +
			"listed repositories without a personal access token. Platform Hub can hold one connection per " +
			"installation.\n\n" + gitHubConnectionPrerequisites,
		Attributes: gitHubConnectionResourceAttributes(),
	}
}

func gitHubConnectionResourceAttributes() map[string]resourceSchema.Attribute {
	return map[string]resourceSchema.Attribute{
		"id": GetIdResourceSchema(),
		"installation_id": resourceSchema.StringAttribute{
			Description: "The numeric ID of the GitHub App installation, as shown in the URL of the installation's " +
				"settings page on GitHub. Octopus parses it as a 64-bit integer and stores the normalized form, so an " +
				"ID with leading zeros or outside that range is refused. Changing it replaces the connection.",
			Required: true,
			Validators: []validator.String{
				GitHubInstallationIDValidator(),
			},
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"repository_ids": util.ResourceSet(types.StringType).
			Description("The numeric GitHub IDs of the repositories the connection gives access to. At least one is "+
				"required, and the installation must have access to each of them.").
			Required().
			Validators(
				setvalidator.SizeAtLeast(1),
				setvalidator.ValueStringsAre(stringvalidator.RegexMatches(gitHubNumericIDPattern, "must be the numeric ID of a GitHub repository")),
			).
			Build(),
		"status": resourceSchema.StringAttribute{
			Description: "The state of the connection as Octopus last saw it, such as `Connected`.",
			Computed:    true,
		},
		"status_message": resourceSchema.StringAttribute{
			Description: "Why the connection is not connected, when it is not.",
			Computed:    true,
		},
		"account_id": resourceSchema.StringAttribute{
			Description: "The GitHub ID of the user or organization the installation belongs to.",
			Computed:    true,
		},
		"account_login": resourceSchema.StringAttribute{
			Description: "The login of the user or organization the installation belongs to.",
			Computed:    true,
		},
		"account_type": resourceSchema.StringAttribute{
			Description: "Whether the installation belongs to a `User` or an `Organization`.",
			Computed:    true,
		},
		"all_repositories": resourceSchema.BoolAttribute{
			Description: "Whether the installation has access to every repository of its account.",
			Computed:    true,
		},
		"repositories": resourceSchema.ListNestedAttribute{
			Description: "The repositories of the connection that the installation can see, ordered by name.",
			Computed:    true,
			NestedObject: resourceSchema.NestedAttributeObject{
				Attributes: map[string]resourceSchema.Attribute{
					"repository_id":   resourceSchema.StringAttribute{Description: "The numeric GitHub ID of the repository.", Computed: true},
					"repository_name": resourceSchema.StringAttribute{Description: "The name of the repository.", Computed: true},
					"git_url":         resourceSchema.StringAttribute{Description: "The URL Octopus clones the repository from.", Computed: true},
					"default_branch":  resourceSchema.StringAttribute{Description: "The default branch of the repository.", Computed: true},
					"is_private":      resourceSchema.BoolAttribute{Description: "Whether the repository is private.", Computed: true},
				},
			},
		},
	}
}

// GitHubConnectionRepositoryObjectType is the attribute type of one element of
// the repositories list.
func GitHubConnectionRepositoryObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"repository_id":   types.StringType,
		"repository_name": types.StringType,
		"git_url":         types.StringType,
		"default_branch":  types.StringType,
		"is_private":      types.BoolType,
	}
}

func (s GitHubConnectionSchema) GetDatasourceSchema() datasourceSchema.Schema {
	attributes := gitHubConnectionDatasourceFilterAttributes()
	attributes["space_id"] = datasourceSchema.StringAttribute{
		Description: "The space to search. Defaults to the space the provider is configured with.",
		Optional:    true,
	}
	attributes["github_connections"] = gitHubConnectionDatasourceListAttribute("The GitHub connections of the space that match the filters.")

	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(GitHubConnectionResourceDescription + "s"),
		Attributes:  attributes,
	}
}

func (s PlatformHubGitHubConnectionSchema) GetDatasourceSchema() datasourceSchema.Schema {
	attributes := gitHubConnectionDatasourceFilterAttributes()
	attributes["github_connections"] = gitHubConnectionDatasourceListAttribute("The Platform Hub GitHub connections that match the filters.")

	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(PlatformHubGitHubConnectionResourceDescription + "s"),
		Attributes:  attributes,
	}
}

func gitHubConnectionDatasourceFilterAttributes() map[string]datasourceSchema.Attribute {
	return map[string]datasourceSchema.Attribute{
		"id":   GetIdDatasourceSchema(true),
		"ids":  GetQueryIDsDatasourceSchema(),
		"skip": GetQuerySkipDatasourceSchema(),
		"take": GetQueryTakeDatasourceSchema(),
	}
}

func gitHubConnectionDatasourceListAttribute(description string) datasourceSchema.ListNestedAttribute {
	return datasourceSchema.ListNestedAttribute{
		Description: description + " Repository lists are not included; read a connection with its resource for those.",
		Computed:    true,
		NestedObject: datasourceSchema.NestedAttributeObject{
			Attributes: map[string]datasourceSchema.Attribute{
				"id":               GetIdDatasourceSchema(true),
				"installation_id":  util.DataSourceString().Computed().Description("The numeric ID of the GitHub App installation.").Build(),
				"status":           util.DataSourceString().Computed().Description("The state of the connection as Octopus last saw it.").Build(),
				"account_id":       util.DataSourceString().Computed().Description("The GitHub ID of the account the installation belongs to.").Build(),
				"account_login":    util.DataSourceString().Computed().Description("The login of the account the installation belongs to.").Build(),
				"account_type":     util.DataSourceString().Computed().Description("Whether the installation belongs to a `User` or an `Organization`.").Build(),
				"all_repositories": datasourceSchema.BoolAttribute{Description: "Whether the installation has access to every repository of its account.", Computed: true},
			},
		},
	}
}

// GitHubConnectionObjectType is the attribute type of one element of a data
// source's github_connections list.
func GitHubConnectionObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":               types.StringType,
		"installation_id":  types.StringType,
		"status":           types.StringType,
		"account_id":       types.StringType,
		"account_login":    types.StringType,
		"account_type":     types.StringType,
		"all_repositories": types.BoolType,
	}
}
