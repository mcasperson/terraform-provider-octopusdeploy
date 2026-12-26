package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type AzureContainerRegistryFeedSchema struct{}

var _ EntitySchema = AzureContainerRegistryFeedSchema{}

func (d AzureContainerRegistryFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages an Azure Container Registry feed in Octopus Deploy. It authenticates either with " +
			"`username` and `password` or with `oidc_authentication`. A registry without credentials can be created, but Octopus " +
			"cannot use it: it then tries OpenID Connect without a client, so every search and version lookup fails. Use " +
			"`octopusdeploy_docker_container_registry` for a registry that allows anonymous pulls.",
		Attributes: map[string]resourceSchema.Attribute{
			"api_version": resourceSchema.StringAttribute{
				Description: "The registry API version, `v1` or `v2` in lower case. Octopus stores any other value and then fails " +
					"with `Unrecognised Docker API Version` each time it uses the feed; the plan warns about it. Leave this out " +
					"to let Octopus detect the version. An Azure Container Registry uses `v2`, and `oidc_authentication` works " +
					"only with that.",
				Optional:   true,
				Validators: []validator.String{containerRegistryAPIVersionWarning},
			},
			"download_attempts": resourceSchema.Int64Attribute{
				Default: int64default.StaticInt64(5),
				Description: "The number of times a deployment should attempt to download a package from this " +
					"feed before failing. Octopus accepts 1 to 5 inclusive, and refuses anything else with " +
					"`The field DownloadAttempts must be between 1 and 5.` It defaults to 5.",
				Optional: true,
				Computed: true,
				Validators: []validator.Int64{
					int64validator.Between(1, 5),
				},
			},
			"download_retry_backoff_seconds": resourceSchema.Int64Attribute{
				Default: int64default.StaticInt64(10),
				Description: "The number of seconds to apply as a linear back off between download attempts. " +
					"Octopus accepts 0 to 3600 inclusive, and refuses anything else with `The field " +
					"DownloadRetryBackoffSeconds must be between 0 and 3600.` It defaults to 10.",
				Optional: true,
				Computed: true,
				Validators: []validator.Int64{
					int64validator.Between(0, 3600),
				},
			},
			"feed_uri": resourceSchema.StringAttribute{
				Required: true,
				Description: "The URL of the registry, such as `https://example.azurecr.io`. It has to start with `http://` or " +
					"`https://`, and must not contain a user name, password, query or fragment. Surrounding white space is " +
					"removed. With `oidc_authentication`, leave out any path and the slash at the end, because Octopus adds the " +
					"path of the token service to this text. Nothing contacts the registry while the feed is saved. Changing " +
					"this for a feed with `oidc_authentication` can make Octopus use the token of the old registry until it " +
					"expires.",
				Validators: []validator.String{containerRegistryURLValidator{}},
			},
			"id":   GetIdResourceSchema(),
			"name": GetAzureContainerRegistryNameResourceSchema(),
			"password": resourceSchema.StringAttribute{
				Description: "The password of the registry user named by `username`; one is required with the other. Octopus never " +
					"returns it, so a password that was changed in Octopus is not shown in a plan, but one that was removed is. " +
					"The first apply after an import writes this value. With `ignore_changes`, an update keeps the password " +
					"Octopus holds, as long as `username` and the servers in `feed_uri` and `registry_path` stay the same. " +
					"Octopus stores it exactly as it is written, so a line break at the end, as `file()` returns it, makes it " +
					"useless; the plan warns about surrounding white space. With `oidc_authentication` this is not sent to Octopus.",
				Optional:  true,
				Sensitive: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(amazonWebServicesNotBlank, "must not be blank"),
					surroundingWhiteSpaceWarning{},
				},
			},
			"space_id": GetFeedSpaceIdResourceSchema("Azure container registry feed"),
			"username": resourceSchema.StringAttribute{
				Description: "The username used to authenticate with the registry, always named with `password`. Octopus uses " +
					"`oidc_authentication` only for a registry without a username, so the two cannot both be configured. " +
					"Surrounding white space is removed.",
				Optional:  true,
				Sensitive: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(amazonWebServicesNotBlank, "must not be blank"),
				},
			},
			"registry_path": resourceSchema.StringAttribute{
				Description: "The registry that deployments pull the images from, when that is not the host of `feed_uri`. It is " +
					"**not a path inside the registry**: Octopus pulls `<registry_path>/<package>:<version>` and sends the " +
					"credentials there. It has to start with a host name, such as `example.azurecr.io`, without `https://` and " +
					"without a slash at the end. Docker takes a value without a host, such as `team/example-image`, as a " +
					"repository on Docker Hub, so the deployment would pull somebody else's image; the plan warns about it. " +
					"Most configurations leave this out.",
				Optional:   true,
				Validators: []validator.String{containerRegistryPathWarning},
			},
			"oidc_authentication": resourceSchema.SingleNestedAttribute{
				Description: "Authenticate with the OpenID Connect token Octopus issues. This conflicts with `username`; to switch a " +
					"registry from one to the other, remove the attributes of the old one in the same apply. The federated " +
					"credential in Azure has to accept the subject `space:<slug of the space>:feed:<slug of the feed>`. Octopus " +
					"derives the slug of the feed from the name it is created with, and keeps it when the feed is renamed.",
				Optional: true,
				Validators: []validator.Object{
					objectvalidator.ConflictsWith(path.MatchRoot("username")),
				},
				Attributes: map[string]resourceSchema.Attribute{
					"client_id": resourceSchema.StringAttribute{
						Description: "The client ID of the Azure application that trusts the token. Octopus needs this, but stores any " +
							"value without checking it; the plan warns about one that is missing or not a GUID.",
						Optional:   true,
						Computed:   true,
						Default:    stringdefault.StaticString(""),
						Validators: []validator.String{containerRegistryClientWarning},
					},
					"tenant_id": resourceSchema.StringAttribute{
						Description: "The ID or the domain of the Azure tenant of the application. Octopus needs this, but stores any " +
							"value without checking it; the plan warns about one that is missing or has another form.",
						Optional:   true,
						Computed:   true,
						Default:    stringdefault.StaticString(""),
						Validators: []validator.String{containerRegistryTenantWarning},
					},
					"audience": resourceSchema.StringAttribute{
						Description: "The audience of the token, usually `api://AzureADTokenExchange`. It has to match the federated " +
							"credential in Azure. When this is left out or empty, Octopus uses its own host name.",
						Optional: true,
						Computed: true,
						Default:  stringdefault.StaticString(""),
					},
					"subject_keys": GetAzureContainerRegistryOidcSubjectKeysSchema(),
				},
			},
		},
	}
}

// GetAzureContainerRegistryNameResourceSchema declares the name of an Azure
// Container Registry. Octopus caps feed names at 44 characters and keeps them
// unique within a space.
func GetAzureContainerRegistryNameResourceSchema() resourceSchema.Attribute {
	return resourceSchema.StringAttribute{
		Description: "The name of this resource. Octopus caps it at 44 characters (`The field Name must be " +
			"a string with a maximum length of 44.`) and requires it to be unique in the space (`A feed " +
			"with this name already exists. Please choose a different name.`).",
		Required: true,
		Validators: []validator.String{
			stringvalidator.LengthAtLeast(1),
		},
	}
}

// GetAzureContainerRegistryOidcSubjectKeysSchema declares the subject keys of an
// Azure Container Registry. The read path always answers a list - never null -
// so the attribute has to be Computed for a configuration that leaves it out to
// plan empty rather than fail with "was null, but now cty.ListValEmpty".
func GetAzureContainerRegistryOidcSubjectKeysSchema() resourceSchema.Attribute {
	return resourceSchema.ListAttribute{
		Optional:    true,
		Computed:    true,
		ElementType: types.StringType,
		Description: "What the subject of the token names: `space`, `feed` or both, in lower case. Octopus ignores any other key, " +
			"and uses both when the list is empty or has no valid key. The plan warns about keys that are ignored. The order is " +
			"not significant for the token.",
		Validators: []validator.List{noNullListElementsValidator{}, feedSubjectKeysWarning{trust: "the federated credential in Azure"}},
		Default:    emptyStringListDefault(),
	}
}

func (d AzureContainerRegistryFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

type AzureContainerRegistryFeedTypeResourceModel struct {
	APIVersion                  types.String                                           `tfsdk:"api_version"`
	DownloadAttempts            types.Int64                                            `tfsdk:"download_attempts"`
	DownloadRetryBackoffSeconds types.Int64                                            `tfsdk:"download_retry_backoff_seconds"`
	FeedUri                     types.String                                           `tfsdk:"feed_uri"`
	Name                        types.String                                           `tfsdk:"name"`
	Password                    types.String                                           `tfsdk:"password"`
	SpaceID                     types.String                                           `tfsdk:"space_id"`
	Username                    types.String                                           `tfsdk:"username"`
	RegistryPath                types.String                                           `tfsdk:"registry_path"`
	OidcAuthentication          *AzureContainerRegistryOidcAuthenticationResourceModel `tfsdk:"oidc_authentication"`

	ResourceModel
}

type AzureContainerRegistryOidcAuthenticationResourceModel struct {
	ClientId   types.String `tfsdk:"client_id"`
	TenantId   types.String `tfsdk:"tenant_id"`
	Audience   types.String `tfsdk:"audience"`
	SubjectKey types.List   `tfsdk:"subject_keys"`
}
