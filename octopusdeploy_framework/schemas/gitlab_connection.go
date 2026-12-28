package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	GitLabConnectionResourceDescription = "GitLab connection"
	GitLabConnectionResourceName        = "gitlab_connection"
	GitLabConnectionDataSourceName      = "gitlab_connections"

	// GitLabIntegrationFeatureToggle is the slug of the Octopus feature toggle
	// that gates every GitLab connection endpoint.
	GitLabIntegrationFeatureToggle = "gitlab-integration"
)

type GitLabConnectionResourceModel struct {
	DisplayName            types.String `tfsdk:"display_name"`
	BaseURL                types.String `tfsdk:"base_url"`
	ApplicationID          types.String `tfsdk:"application_id"`
	ApplicationSecret      types.String `tfsdk:"application_secret"`
	ReadToken              types.String `tfsdk:"read_token"`
	IsEnabled              types.Bool   `tfsdk:"is_enabled"`
	AvailableToAllSpaces   types.Bool   `tfsdk:"available_to_all_spaces"`
	AvailableToSpaceIDs    types.Set    `tfsdk:"available_to_space_ids"`
	AvailableToPlatformHub types.Bool   `tfsdk:"available_to_platform_hub"`
	ReadTokenScopes        types.Set    `tfsdk:"read_token_scopes"`
	ReadTokenExpiresAt     types.String `tfsdk:"read_token_expires_at"`

	ResourceModel
}

type GitLabConnectionsDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	IDs         types.List   `tfsdk:"ids"`
	PartialName types.String `tfsdk:"partial_name"`
	SpaceID     types.String `tfsdk:"space_id"`
	Skip        types.Int64  `tfsdk:"skip"`
	Take        types.Int64  `tfsdk:"take"`
	Connections types.List   `tfsdk:"gitlab_connections"`
}

type GitLabConnectionSchema struct{}

var _ EntitySchema = GitLabConnectionSchema{}

func (s GitLabConnectionSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "Manages a connection between Octopus Deploy and a GitLab instance, which Config as Code " +
			"projects and Platform Hub use to reach GitLab repositories.\n\n" +
			"A GitLab connection belongs to the Octopus instance rather than to a space; its scope decides which " +
			"spaces, and whether Platform Hub, can use it. Octopus checks the read token against GitLab whenever it " +
			"is created or changed, so the GitLab instance must be reachable from the Octopus Server.\n\n" +
			"Requires the `" + GitLabIntegrationFeatureToggle + "` feature toggle.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"display_name": util.ResourceString().
				Required().
				Validators(gitLabTrimmedTextValidator{}).
				Description("The name Octopus shows for this connection. Octopus trims it and stores at most " +
					"200 characters; a name that differs from the stored one only that way is not reported as a change.").
				Build(),
			"base_url": util.ResourceString().
				Required().
				Validators(gitLabBaseURLValidator{}).
				Description("The URL of the GitLab instance, such as `https://gitlab.com/` or " +
					"`https://gitlab.example.com/`. Octopus stores it without a query string and with a trailing slash; " +
					"a value that differs from the stored one only that way is not reported as a change. A user name or " +
					"password in the URL is refused, because Octopus would store and show it in plain text.").
				Build(),
			"application_id": util.ResourceString().
				Required().
				Validators(gitLabTrimmedTextValidator{}).
				Description("The application ID of the GitLab OAuth application users authorize Octopus through. " +
					"Octopus trims it and stores at most 200 characters; a value that differs from the stored one only " +
					"that way is not reported as a change.").
				Build(),
			"application_secret": resourceSchema.StringAttribute{
				Description: "The secret of the GitLab OAuth application. Octopus never returns it, so a secret changed " +
					"outside Terraform is not detected.",
				Required:   true,
				Sensitive:  true,
				Validators: []validator.String{gitLabNonBlankTextValidator{}},
			},
			"read_token": resourceSchema.StringAttribute{
				Description: "A GitLab access token with at least the `read_api` scope, which Octopus uses to read " +
					"repository details without a user's authorization. Octopus never returns it, so a token changed " +
					"outside Terraform is not detected.",
				Required:   true,
				Sensitive:  true,
				Validators: []validator.String{gitLabNonBlankTextValidator{}},
			},
			"is_enabled": resourceSchema.BoolAttribute{
				Description: "Whether the connection can be used. Defaults to `true`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"available_to_all_spaces": resourceSchema.BoolAttribute{
				Description: "Whether every space, including spaces created later, can use this connection. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"available_to_space_ids": resourceSchema.SetAttribute{
				Description: "The IDs of the spaces that can use this connection, when it is not available to all spaces. " +
					"Every space must exist. Octopus stores each ID in its canonical form and lists a space once, so a " +
					"configuration that spells an ID differently is not reported as a change, and one that names the same " +
					"space twice in different cases is refused.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{})),
				Validators:  []validator.Set{setvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1))},
			},
			"available_to_platform_hub": resourceSchema.BoolAttribute{
				Description: "Whether Platform Hub can use this connection. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"read_token_scopes": resourceSchema.SetAttribute{
				Description: "The scopes GitLab reports for the read token.",
				ElementType: types.StringType,
				Computed:    true,
			},
			"read_token_expires_at": resourceSchema.StringAttribute{
				Description: "When the read token expires, as GitLab reports it, or empty when it does not expire.",
				Computed:    true,
			},
		},
	}
}

func (s GitLabConnectionSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Provides information about existing GitLab connections. GitLab connections belong to the Octopus " +
			"instance, not to a space. Requires the `" + GitLabIntegrationFeatureToggle + "` feature toggle.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":   GetIdDatasourceSchema(true),
			"ids":  GetQueryIDsDatasourceSchema(),
			"skip": datasourceSchema.Int64Attribute{
				Description: "A filter to specify the number of connections to skip in the response. Leave it out, together with take, to receive every connection that matches the filters.",
				Optional:    true,
				// The server refuses a negative skip, and one past Int32.MaxValue.
				Validators: []validator.Int64{int64validator.Between(0, 2147483647)},
			},
			"take": datasourceSchema.Int64Attribute{
				Description: "A filter to specify the number of connections to take (or return) in the response. Leave it out, together with skip, to receive every connection that matches the filters.",
				Optional:    true,
				// The server refuses a negative take, and one past Int32.MaxValue.
				Validators: []validator.Int64{int64validator.Between(0, 2147483647)},
			},
			"partial_name": datasourceSchema.StringAttribute{
				Description: "A filter to search by part of the display name, compared without regard to case.",
				Optional:    true,
			},
			"space_id": datasourceSchema.StringAttribute{
				Description: "A filter that keeps only the connections the given space can use, either because the " +
					"connection is available to all spaces or because it lists the space. A disabled connection is " +
					"available to nothing, so it is never kept.",
				Optional: true,
			},
			"gitlab_connections": datasourceSchema.ListNestedAttribute{
				Description: "The GitLab connections that match the filters. Secrets are never included.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":                        GetIdDatasourceSchema(true),
						"display_name":              util.DataSourceString().Computed().Description("The name Octopus shows for this connection.").Build(),
						"base_url":                  util.DataSourceString().Computed().Description("The URL of the GitLab instance.").Build(),
						"application_id":            util.DataSourceString().Computed().Description("The application ID of the GitLab OAuth application.").Build(),
						"is_enabled":                datasourceSchema.BoolAttribute{Description: "Whether the connection can be used.", Computed: true},
						"available_to_all_spaces":   datasourceSchema.BoolAttribute{Description: "Whether every space can use this connection.", Computed: true},
						"available_to_space_ids":    datasourceSchema.ListAttribute{Description: "The IDs of the spaces that can use this connection.", ElementType: types.StringType, Computed: true},
						"available_to_platform_hub": datasourceSchema.BoolAttribute{Description: "Whether Platform Hub can use this connection.", Computed: true},
						"read_token_scopes":         datasourceSchema.ListAttribute{Description: "The scopes GitLab reports for the read token.", ElementType: types.StringType, Computed: true},
						"read_token_expires_at":     util.DataSourceString().Computed().Description("When the read token expires, or empty when it does not expire.").Build(),
					},
				},
			},
		},
	}
}

// GitLabConnectionObjectType is the attribute type of one element of the data
// source's gitlab_connections list.
func GitLabConnectionObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                        types.StringType,
		"display_name":              types.StringType,
		"base_url":                  types.StringType,
		"application_id":            types.StringType,
		"is_enabled":                types.BoolType,
		"available_to_all_spaces":   types.BoolType,
		"available_to_space_ids":    types.ListType{ElemType: types.StringType},
		"available_to_platform_hub": types.BoolType,
		"read_token_scopes":         types.ListType{ElemType: types.StringType},
		"read_token_expires_at":     types.StringType,
	}
}
