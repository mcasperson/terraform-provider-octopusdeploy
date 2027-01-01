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

const pyPiFeedDescription = "PyPI feed"

type PyPiFeedSchema struct{}

func (p PyPiFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages a PyPI feed in Octopus Deploy, which downloads packages from a " +
			"PyPI index. Octopus authenticates with the username and password of the feed as Basic " +
			"authentication. Octopus fixes the package acquisition locations of this feed type to `Server` " +
			"and `ExecutionTarget`, so `package_acquisition_location_options` should be left out.",
		Attributes: map[string]resourceSchema.Attribute{
			"download_attempts":              GetDownloadAttemptsResourceSchema(),
			"download_retry_backoff_seconds": GetDownloadRetryBackoffSecondsResourceSchema(),
			"feed_uri": resourceSchema.StringAttribute{
				Description: "The URL of the root of the PyPI index, such as `https://pypi.example.org/simple`. " +
					"Octopus trims it and requests the simple index under it, so it must not carry a query, a " +
					"fragment or credentials. The plan warns about an address with another scheme, which Octopus " +
					"can never request.",
				Required:   true,
				Validators: []validator.String{pyPiFeedURIValidator{}},
			},
			"id": GetIdResourceSchema(),
			"name": resourceSchema.StringAttribute{
				Description: "The name of this resource. Octopus caps it at 44 characters, counts them in UTF-16 " +
					"code units, validates it as a path segment, and requires it to be unique in the space " +
					"(`A feed with this name already exists. Please choose a different name.`).",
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
				Validators:    []validator.List{fixedAcquisitionLocationsValidator{feed: "a PyPI feed", locations: []string{"Server", "ExecutionTarget"}}},
				PlanModifiers: []planmodifier.List{listplanmodifier.UseNonNullStateForUnknown()},
			},
			"password": resourceSchema.StringAttribute{
				Description: "The password Octopus authenticates with. It is write-only: Octopus never answers " +
					"it, so an imported feed cannot show it, and an update that names none keeps the one Octopus holds.",
				Sensitive: true,
				Optional:  true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					octopusDateSecretValidator{},
				},
			},
			"space_id": GetFeedSpaceIdResourceSchema(pyPiFeedDescription),
			"username": resourceSchema.StringAttribute{
				Description: "The username Octopus authenticates with. Octopus sends it, with the password, as " +
					"Basic authentication. The plan warns about a username without a password and about " +
					"credentials with characters outside ASCII.",
				Sensitive: true,
				Optional:  true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					octopusDateSecretValidator{},
				},
			},
		},
	}
}

func (p PyPiFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

var _ EntitySchema = PyPiFeedSchema{}

type PyPiFeedTypeResourceModel struct {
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
