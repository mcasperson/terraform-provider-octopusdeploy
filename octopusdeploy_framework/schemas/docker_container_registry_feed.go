package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const dockerContainerRegistryFeedDescription = "docker container registry feed"

type DockerContainerRegistryFeedSchema struct{}

var _ EntitySchema = DockerContainerRegistryFeedSchema{}

func (d DockerContainerRegistryFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages a Docker container registry feed in Octopus Deploy. Octopus does not contact the registry " +
			"while the feed is saved, so an address or credentials that do not work only show when the feed is used. The plan warns " +
			"about values that Octopus stores and that cannot work.",
		Attributes: map[string]resourceSchema.Attribute{
			"api_version": resourceSchema.StringAttribute{
				Description: "The registry API version, `v1` or `v2` in lower case. Octopus stores any other value and then fails " +
					"with `Unrecognised Docker API Version` when it uses the feed; the plan warns about it. Leave this out to let " +
					"Octopus detect the version when it first uses the registry.",
				Optional: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(emptyOrNotBlank, "must not be only white space"),
					containerRegistryAPIVersionWarning,
				},
			},
			"download_attempts":              GetContainerRegistryDownloadAttemptsResourceSchema(),
			"download_retry_backoff_seconds": GetContainerRegistryDownloadRetryBackoffSecondsResourceSchema(),
			"feed_uri": resourceSchema.StringAttribute{
				Required: true,
				Description: "The URL of the registry API, such as `https://registry.example.org`. It has to start with `http://` or " +
					"`https://`, and must not contain a user name, password, query or fragment. Surrounding white space is removed. " +
					"Leave out `/v1` and `/v2`, because Octopus adds them. When the API needs a path, as for a repository in " +
					"Artifactory, set `registry_path` as well: deployments otherwise pull the images from this URL with its path, " +
					"and the plan warns about that. With `http://`, Octopus sends the credentials unencrypted.",
				Validators: []validator.String{containerRegistryURLValidator{}},
			},
			"id":   GetIdResourceSchema(),
			"name": GetAzureContainerRegistryNameResourceSchema(),
			"package_acquisition_location_options": resourceSchema.ListAttribute{
				Computed:    true,
				Optional:    true,
				ElementType: types.StringType,
				Description: "Where Octopus acquires the images of this feed. Octopus fixes this to `ExecutionTarget` and " +
					"`NotAcquired`, because a container image cannot be staged on the server, and any other value is " +
					"refused. Leave this out.",
				Validators: []validator.List{
					fixedAcquisitionLocationsValidator{feed: "a Docker container registry", locations: []string{"ExecutionTarget", "NotAcquired"}},
				},
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"password": resourceSchema.StringAttribute{
				Description: "The password of the registry user named by `username`. Set both or neither: a deployment fails when the " +
					"username has no password, and does not log in when the password has no username. Octopus never returns the " +
					"password, so one that was changed in Octopus is not shown in a plan, but one that was removed is. The first " +
					"apply after an import writes this value. When neither the configuration nor the state has a password, or with " +
					"`ignore_changes`, an update keeps the one Octopus holds, as long as `username` and the servers in `feed_uri` " +
					"and `registry_path` stay the same. Octopus stores it exactly as it is written, so use `trimspace()` around " +
					"`file()`.",
				Optional:  true,
				Sensitive: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(amazonWebServicesNotBlank, "must not be blank"),
					octopusDateSecretValidator{},
					surroundingWhiteSpaceWarning{},
					containerRegistryPasswordWarning,
				},
			},
			"space_id": GetFeedSpaceIdResourceSchema(dockerContainerRegistryFeedDescription),
			"username": resourceSchema.StringAttribute{
				Description: "The username used to authenticate with the registry, set together with `password`. Leave both out for a " +
					"registry that allows anonymous pulls. Surrounding white space is removed. The plan warns about characters that " +
					"the registry or the login script of a deployment cannot use.",
				Optional:  true,
				Sensitive: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(amazonWebServicesNotBlank, "must not be blank"),
					octopusDateSecretValidator{},
					containerRegistryUsernameWarning,
				},
			},
			"registry_path": resourceSchema.StringAttribute{
				Description: "The registry that deployments pull the images from, when that is not `feed_uri`. It is **not a path inside " +
					"the registry**: deployments pull `<registry_path>/<package>:<version>` and send the credentials there. It has to " +
					"start with a host name, such as `registry.example.org` or `example.jfrog.io/docker-local`, without `https://` " +
					"and without a slash at the end. Docker takes a value without a host, such as `library/hello-world`, as a " +
					"repository on Docker Hub, so the deployment would pull somebody else's image; the plan warns about it. Most " +
					"configurations leave this out.",
				Optional: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(emptyOrNotBlank, "must not be only white space"),
					octopusDateValidator{},
					dockerRegistryPathWarning,
					dockerRegistryPathProtocolWarning,
				},
			},
		},
	}
}

func (d DockerContainerRegistryFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

type DockerContainerRegistryFeedTypeResourceModel struct {
	APIVersion                        types.String `tfsdk:"api_version"`
	DownloadAttempts                  types.Int64  `tfsdk:"download_attempts"`
	DownloadRetryBackoffSeconds       types.Int64  `tfsdk:"download_retry_backoff_seconds"`
	FeedUri                           types.String `tfsdk:"feed_uri"`
	Name                              types.String `tfsdk:"name"`
	PackageAcquisitionLocationOptions types.List   `tfsdk:"package_acquisition_location_options"`
	Password                          types.String `tfsdk:"password"`
	SpaceID                           types.String `tfsdk:"space_id"`
	Username                          types.String `tfsdk:"username"`
	RegistryPath                      types.String `tfsdk:"registry_path"`

	ResourceModel
}

// DownloadAttemptsOrDefault returns 5 if downloadAttempts is zero.
// Handles backward compatibility with pre-2025.4 servers that don't return this field.
// Zero indicates missing field (old server), not user-set value (valid range: 1-5).
func DownloadAttemptsOrDefault(downloadAttempts int) int {
	if downloadAttempts == 0 {
		return 5
	}
	return downloadAttempts
}

// DownloadRetryBackoffSecondsOrDefault returns 10 if downloadRetryBackoffSeconds is zero.
// Handles backward compatibility with pre-2025.4 servers that don't return this field.
// Zero indicates missing field (old server), not user-set value.
func DownloadRetryBackoffSecondsOrDefault(downloadRetryBackoffSeconds int) int {
	if downloadRetryBackoffSeconds == 0 {
		return 10
	}
	return downloadRetryBackoffSeconds
}
