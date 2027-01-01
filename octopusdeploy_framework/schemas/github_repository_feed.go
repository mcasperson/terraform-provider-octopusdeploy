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

const gitHubRepositoryFeedDescription = "github repository feed"

type GitHubRepositoryFeedSchema struct{}

var _ EntitySchema = GitHubRepositoryFeedSchema{}

func (g GitHubRepositoryFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages a GitHub repository feed in Octopus Deploy, which serves packages out of a " +
			"GitHub repository. Octopus fixes the package acquisition locations of this feed type to `Server` and " +
			"`ExecutionTarget`, so `package_acquisition_location_options` should be left out.",
		Attributes: map[string]resourceSchema.Attribute{
			"download_attempts":              GetDownloadAttemptsResourceSchema(),
			"download_retry_backoff_seconds": GetDownloadRetryBackoffSecondsResourceSchema(),
			"feed_uri": resourceSchema.StringAttribute{
				Description: "The URL of the GitHub API the feed reads packages from, such as `https://api.github.com` " +
					"or `https://ghe.example.com/api/v3` for a GitHub Enterprise Server instance. Octopus appends " +
					"`repos/...` to it, so it must not carry a query, a fragment or credentials. The plan warns about " +
					"an address with another scheme, which Octopus can never request.",
				Required:   true,
				Validators: []validator.String{gitHubFeedURIValidator{}},
			},
			"id": GetIdResourceSchema(),
			"name": resourceSchema.StringAttribute{
				Description: "The name of this resource. Octopus caps it at 44 characters (`The field Name must be " +
					"a string with a maximum length of 44.`) and requires it to be unique in the space (`A feed " +
					"with this name already exists. Please choose a different name.`).",
				Required: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.LengthAtMost(44),
				},
			},
			"package_acquisition_location_options": resourceSchema.ListAttribute{
				Description: "Where Octopus acquires the packages of this feed. Octopus fixes this to `Server` and " +
					"`ExecutionTarget`, and any other value is refused. Leave this out.",
				Computed:      true,
				ElementType:   types.StringType,
				Optional:      true,
				Validators:    []validator.List{fixedAcquisitionLocationsValidator{feed: "a GitHub repository feed", locations: []string{"Server", "ExecutionTarget"}}},
				PlanModifiers: []planmodifier.List{listplanmodifier.UseNonNullStateForUnknown()},
			},
			"password": GetPasswordResourceSchema(false),
			"space_id": GetFeedSpaceIdResourceSchema(gitHubRepositoryFeedDescription),
			"username": GetUsernameResourceSchema(false),
		},
	}
}

func (g GitHubRepositoryFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

type GitHubRepositoryFeedTypeResourceModel struct {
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
