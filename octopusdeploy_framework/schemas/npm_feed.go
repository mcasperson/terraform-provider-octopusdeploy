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

const npmFeedDescription = "npm feed"

type NpmFeedSchema struct{}

func (n NpmFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages an NPM feed in Octopus Deploy, which downloads packages from an npm " +
			"registry. Octopus fetches the metadata of a package and downloads its tarball from the registry, " +
			"authenticating with the username and password of the feed: with a username it sends the pair as Basic " +
			"authentication, and with only a password it sends the password as a Bearer token, which npm registries " +
			"understand. Octopus fixes the package acquisition locations of this feed type to `Server` and " +
			"`ExecutionTarget`, so `package_acquisition_location_options` should be left out.",
		Attributes: map[string]resourceSchema.Attribute{
			"download_attempts":              GetDownloadAttemptsResourceSchema(),
			"download_retry_backoff_seconds": GetDownloadRetryBackoffSecondsResourceSchema(),
			"feed_uri": resourceSchema.StringAttribute{
				Description: "The URL of the root of the npm registry, such as `https://registry.example.com/npm`. " +
					"Octopus trims it and appends the path of each package to it when it downloads one, and appends " +
					"`/-/v1/search` when it looks up versions, so it must not carry a query, a fragment or " +
					"credentials. The plan warns about an address with another scheme, which Octopus can never " +
					"request.",
				Required:   true,
				Validators: []validator.String{npmFeedURIValidator{}},
			},
			"id": GetIdResourceSchema(),
			"name": resourceSchema.StringAttribute{
				Description: "The name of this resource. Octopus caps it at 44 characters, counts them in UTF-16 code " +
					"units, validates it as a path segment, and requires it to be unique in the space (`A feed with " +
					"this name already exists. Please choose a different name.`).",
				Required: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					feedNameValidator{},
				},
			},
			"package_acquisition_location_options": resourceSchema.ListAttribute{
				Description: "Where Octopus acquires the packages of this feed. Octopus fixes this to `Server` and " +
					"`ExecutionTarget`, and ignores what is sent, so any other value is refused. Leave this out.",
				Computed:      true,
				ElementType:   types.StringType,
				Optional:      true,
				Validators:    []validator.List{fixedAcquisitionLocationsValidator{feed: "an npm feed", locations: []string{"Server", "ExecutionTarget"}}},
				PlanModifiers: []planmodifier.List{listplanmodifier.UseNonNullStateForUnknown()},
			},
			"password": resourceSchema.StringAttribute{
				Description: "The password Octopus authenticates with. With a username, Octopus sends the pair as " +
					"Basic authentication; with no username, it sends the password as a Bearer token, which npm " +
					"registries understand, so a password alone is a valid credential. It is write-only: Octopus " +
					"never answers it, so an imported feed cannot show it, and an update that names none keeps the " +
					"one Octopus holds.",
				Sensitive: true,
				Optional:  true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					npmFeedSecretDateValidator{},
				},
			},
			"space_id": GetFeedSpaceIdResourceSchema(npmFeedDescription),
			"username": resourceSchema.StringAttribute{
				Description: "The username Octopus authenticates with. Octopus sends it, with the password, as Basic " +
					"authentication; a username of only white space is ignored when it authenticates, and one with " +
					"characters outside ASCII reaches the registry as question marks. The plan warns about both.",
				Sensitive: true,
				Optional:  true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					npmFeedSecretDateValidator{},
				},
			},
		},
	}
}

func (n NpmFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

var _ EntitySchema = NpmFeedSchema{}

type NpmFeedTypeResourceModel struct {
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
