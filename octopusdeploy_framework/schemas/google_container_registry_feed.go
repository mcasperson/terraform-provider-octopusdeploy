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
				Description: "The registry that deployments pull the images from, when that is not the host of `feed_uri`. It is " +
					"**not a path inside the registry**: Octopus pulls `<registry_path>/<package>:<version>` and sends the " +
					"credentials there, such as `gcr.io/example-project` for the image `gcr.io/example-project/hello-world`. " +
					"It has to start with a host name, without `https://` and without a slash at the end. Docker takes a value " +
					"without a host, such as `example-project/example-image`, as a repository on Docker Hub, so the deployment " +
					"would pull somebody else's image. Octopus stores it exactly as it is written.",
				Optional: true,
			},
			"oidc_authentication": resourceSchema.SingleNestedAttribute{
				Description: "Authenticate with an OpenID Connect token instead of a `username` and `password`. The two " +
					"cannot be combined, because Octopus authenticates with the password whenever the feed has one, and " +
					"drops this block from such a feed.",
				Optional:   true,
				Validators: []validator.Object{objectvalidator.ConflictsWith(path.MatchRoot("username"))},
				Attributes: map[string]resourceSchema.Attribute{
					"audience": resourceSchema.StringAttribute{
						Description: "Audience representing the intended recipient of the OIDC token. Octopus exchanges the " +
							"token for a Google access token at deployment time, and that exchange needs an audience, so a " +
							"feed without one can never download an image.",
						Optional: true,
						Computed: true,
						Default:  stringdefault.StaticString(""),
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
