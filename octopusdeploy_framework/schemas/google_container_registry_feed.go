package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type GoogleContainerRegistryFeedSchema struct{}

var _ EntitySchema = GoogleContainerRegistryFeedSchema{}

func (d GoogleContainerRegistryFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages a Google Container Registry feed in Octopus Deploy (alias of Docker Container Registry feed)",
		Attributes: map[string]resourceSchema.Attribute{
			"api_version": resourceSchema.StringAttribute{
				Description: "The registry API version, such as `v2`. Leave this out to let Octopus detect it when it first uses the registry.",
				Optional:    true,
			},
			"download_attempts":              GetContainerRegistryDownloadAttemptsResourceSchema(),
			"download_retry_backoff_seconds": GetContainerRegistryDownloadRetryBackoffSecondsResourceSchema(),
			"feed_uri":                       GetFeedUriResourceSchema(),
			"id":                             GetIdResourceSchema(),
			"name":                           GetNameResourceSchema(true),
			"password":                       GetPasswordResourceSchema(false),
			"space_id":                       GetFeedSpaceIdResourceSchema("Google container registry feed"),
			"username":                       GetUsernameResourceSchema(false),
			"registry_path": resourceSchema.StringAttribute{
				Optional: true,
			},
			"oidc_authentication": resourceSchema.SingleNestedAttribute{
				Description: "Authenticate with an OpenID Connect token instead of a `username` and `password`. The two " +
					"cannot be combined, because Octopus drops this block from a feed that has a username.",
				Optional:   true,
				Validators: []validator.Object{objectvalidator.ConflictsWith(path.MatchRoot("username"))},
				Attributes: map[string]resourceSchema.Attribute{
					"audience": resourceSchema.StringAttribute{
						Description: "Audience representing the intended recipient of the OIDC token",
						Optional:    true,
						Computed:    true,
						Default:     stringdefault.StaticString(""),
					},
					"subject_keys": getFeedOidcSubjectKeysSchema("Keys to include in a deployment or runbook. Valid options are `space`, `feed`."),
				},
			},
		},
	}
}

func (d GoogleContainerRegistryFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

type GoogleContainerRegistryFeedTypeResourceModel struct {
	APIVersion                  types.String                                            `tfsdk:"api_version"`
	DownloadAttempts            types.Int64                                             `tfsdk:"download_attempts"`
	DownloadRetryBackoffSeconds types.Int64                                             `tfsdk:"download_retry_backoff_seconds"`
	FeedUri                     types.String                                            `tfsdk:"feed_uri"`
	Name                        types.String                                            `tfsdk:"name"`
	Password                    types.String                                            `tfsdk:"password"`
	SpaceID                     types.String                                            `tfsdk:"space_id"`
	Username                    types.String                                            `tfsdk:"username"`
	RegistryPath                types.String                                            `tfsdk:"registry_path"`
	OidcAuthentication          *GoogleContainerRegistryOidcAuthenticationResourceModel `tfsdk:"oidc_authentication"`

	ResourceModel
}

type GoogleContainerRegistryOidcAuthenticationResourceModel struct {
	Audience   types.String `tfsdk:"audience"`
	SubjectKey types.List   `tfsdk:"subject_keys"`
}
