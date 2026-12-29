package schemas

import (
	stringvalidator "github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const mavenFeedDescription = "maven feed"

type MavenFeedSchema struct{}

func (m MavenFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages a Maven feed in Octopus Deploy, which downloads packages from a Maven " +
			"repository. Octopus fetches the metadata of a package and downloads its artifacts from the repository, " +
			"authenticating with the username and password of the feed. Octopus fixes the package acquisition " +
			"locations of this feed type to `Server` and `ExecutionTarget`, so " +
			"`package_acquisition_location_options` should be left out.",
		Attributes: map[string]resourceSchema.Attribute{
			"download_attempts":                    GetDownloadAttemptsResourceSchema(),
			"download_retry_backoff_seconds":       GetDownloadRetryBackoffSecondsResourceSchema(),
			"feed_uri": resourceSchema.StringAttribute{
				Description: "The URL of the root of the Maven repository, such as `https://repo.example.org/maven2`. " +
					"Octopus trims it and appends the path of each package's artifacts to it when it reads the " +
					"repository, so it must not carry a query, a fragment or credentials. The plan warns about an " +
					"address with another scheme, which Octopus can never request.",
				Required:   true,
				Validators: []validator.String{mavenFeedURIValidator{}},
			},
			"id": GetIdResourceSchema(),
			"name": resourceSchema.StringAttribute{
				Description: "The name of this resource. Octopus caps it at 44 characters, counts them in UTF-16 code " +
					"units, validates it as a path segment, and requires it to be unique in the space (`A feed with " +
					"this name already exists. Please choose a different name.`).",
				Required: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					mavenFeedNameValidator{},
				},
			},
			"package_acquisition_location_options": resourceSchema.ListAttribute{
				Description: "Where Octopus acquires the packages of this feed. Octopus fixes this to `Server` and " +
					"`ExecutionTarget`, and ignores what is sent, so any other value is refused. Leave this out.",
				Computed:      true,
				ElementType:   types.StringType,
				Optional:      true,
				Validators:    []validator.List{fixedAcquisitionLocationsValidator{feed: "a Maven feed", locations: []string{"Server", "ExecutionTarget"}}},
				PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
			},
			"password": resourceSchema.StringAttribute{
				Description: "The password Octopus authenticates with. Octopus sends it, with the username, as Basic " +
					"authentication, and ignores it entirely when the feed has no username, so the feed reaches the " +
					"repository anonymously. It is write-only: Octopus never answers it, so an imported feed cannot " +
					"show it, and an update that names none keeps the one Octopus holds.",
				Sensitive: true,
				Optional:  true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"space_id": GetFeedSpaceIdResourceSchema(mavenFeedDescription),
			"username": resourceSchema.StringAttribute{
				Description: "The username Octopus authenticates with. Octopus sends it, with the password, as Basic " +
					"authentication; with no password it authenticates with an empty one, and a repository that " +
					"requires authentication refuses the feed.",
				Sensitive: true,
				Optional:  true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
		},
	}
}

func (m MavenFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

var _ EntitySchema = MavenFeedSchema{}

type MavenFeedTypeResourceModel struct {
	DownloadAttempts                  types.Int64  `tfsdk:"download_attempts"`
	DownloadRetryBackoffSeconds       types.Int64  `tfsdk:"download_retry_backoff_seconds"`
	FeedUri                           types.String `tfsdk:"feed_uri"`
	Name                              types.String `tfsdk:"name"`
	PackageAcquisitionLocationOptions types.List   `tfsdk:"package_acquisition_location_options"`
	Password                          types.String `tfsdk:"password"`
	SpaceID                           types.String `tfsdk:"space_id"`
	Username                          types.String `tfsdk:"username"`

	ResourceModel
}