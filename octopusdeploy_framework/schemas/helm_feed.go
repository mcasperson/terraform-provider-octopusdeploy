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

const helmFeedDescription = "helm feed"

type HelmFeedSchema struct{}

func (h HelmFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

var _ EntitySchema = HelmFeedSchema{}

func (h HelmFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages a Helm Feed in Octopus Deploy, which serves charts out of a Helm " +
			"repository. Octopus fetches the repository's `index.yaml` and downloads the chart packages it lists, " +
			"authenticating with the username and password of the feed. Octopus fixes the package acquisition " +
			"locations of this feed type to `ExecutionTarget`, `Server` and `NotAcquired`, so " +
			"`package_acquisition_location_options` should be left out.",
		Attributes: map[string]resourceSchema.Attribute{
			"feed_uri": resourceSchema.StringAttribute{
				Description: "The URL of the root of the Helm repository, such as `https://charts.example.org/stable`. " +
					"Octopus trims it and appends `index.yaml` to it when it reads the repository, so it must not name " +
					"a YAML file, and must not carry a query, a fragment or credentials. The plan warns about an address " +
					"with another scheme, which Octopus can never request.",
				Required:   true,
				Validators: []validator.String{helmFeedURIValidator{}},
			},
			"id": GetIdResourceSchema(),
			"name": resourceSchema.StringAttribute{
				Description: "The name of this resource. Octopus caps it at 44 characters and requires it to be unique " +
					"in the space (`A feed with this name already exists. Please choose a different name.`). Names can " +
					"only contain letters, numbers, periods, commas, dashes, underscores or hashes.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.LengthAtMost(44),
				},
			},
			"package_acquisition_location_options": resourceSchema.ListAttribute{
				Description: "Where Octopus acquires the packages of this feed. Octopus fixes this to `ExecutionTarget`, " +
					"`Server` and `NotAcquired`, and ignores what is sent, so any other value is refused. Leave this out.",
				Computed:      true,
				ElementType:   types.StringType,
				Optional:      true,
				Validators:    []validator.List{fixedAcquisitionLocationsValidator{feed: "a Helm feed", locations: []string{"ExecutionTarget", "Server", "NotAcquired"}}},
				PlanModifiers: []planmodifier.List{listplanmodifier.UseNonNullStateForUnknown()},
			},
			"password": resourceSchema.StringAttribute{
				Description: "The password Octopus authenticates with. Octopus sends it as Basic authentication when the " +
					"feed also has a username, and as an `Authorization: Token` header when it does not, which Helm " +
					"repositories do not understand. It is write-only: Octopus never answers it, so an imported feed " +
					"cannot show it, and an update that names none keeps the one Octopus holds.",
				Sensitive: true,
				Optional:  true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"space_id": GetFeedSpaceIdResourceSchema(helmFeedDescription),
			"username": resourceSchema.StringAttribute{
				Description: "The username Octopus authenticates with. Octopus sends it, with an empty password when the " +
					"feed has none, as Basic authentication for the index request, and downloads the charts it lists " +
					"without any credential, so a repository that requires authentication refuses the feed.",
				Sensitive: true,
				Optional:  true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
		},
	}
}

type HelmFeedTypeResourceModel struct {
	FeedUri                           types.String `tfsdk:"feed_uri"`
	Name                              types.String `tfsdk:"name"`
	PackageAcquisitionLocationOptions types.List   `tfsdk:"package_acquisition_location_options"`
	Password                          types.String `tfsdk:"password"`
	SpaceID                           types.String `tfsdk:"space_id"`
	Username                          types.String `tfsdk:"username"`

	ResourceModel
}
