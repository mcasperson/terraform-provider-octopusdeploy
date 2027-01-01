package schemas

import (
	stringvalidator "github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const nugetFeedDescription = "nuget feed"

type NugetFeedSchema struct{}

var _ EntitySchema = NugetFeedSchema{}

func (n NugetFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages a NuGet feed in Octopus Deploy, which downloads packages from a NuGet " +
			"server. Octopus fetches the metadata of a package and downloads its package file over HTTP, " +
			"authenticating with the username and password of the feed: with a username it sends the pair as Basic " +
			"authentication. An address that does not start with `http://` or `https://` is treated as a local or " +
			"SMB path, which the server only allows for feeds when it is configured to, and which never carries " +
			"credentials. Octopus fixes the package acquisition locations of this feed type to `Server` and " +
			"`ExecutionTarget`, so `package_acquisition_location_options` should be left out.",
		Attributes: map[string]resourceSchema.Attribute{
			"download_attempts":              GetDownloadAttemptsResourceSchema(),
			"download_retry_backoff_seconds": GetDownloadRetryBackoffSecondsResourceSchema(),
			"feed_uri": resourceSchema.StringAttribute{
				Description: "The address of the NuGet feed, such as `https://api.nuget.org/v3/index.json`. Octopus " +
					"requests an address that starts with `http://` or `https://` over HTTP and appends the v2 or v3 " +
					"paths it uses for discovery to it, so it must not carry a query, a fragment, credentials or " +
					"surrounding white space. Any other address is treated as a local or SMB path, which the server " +
					"only allows for feeds when it is configured to, and which never carries credentials. The plan " +
					"warns about both.",
				Required:   true,
				Validators: []validator.String{nugetFeedURIValidator{}},
			},
			"id": GetIdResourceSchema(),
			"is_enhanced_mode": resourceSchema.BoolAttribute{
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "This will improve performance of the NuGet feed but may not be supported by some older feeds. Disable if the operation, Create Release does not return the latest version for a package.",
				Optional:    true,
			},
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
				Validators:    []validator.List{fixedAcquisitionLocationsValidator{feed: "a NuGet feed", locations: []string{"Server", "ExecutionTarget"}}},
				PlanModifiers: []planmodifier.List{listplanmodifier.UseNonNullStateForUnknown()},
			},
			"password": resourceSchema.StringAttribute{
				Description: "The password Octopus authenticates with. With a username, Octopus sends the pair as " +
					"Basic authentication; without one it ignores the password and authenticates with the credentials " +
					"of the account the server runs as, so the plan warns about a password that has no username. It " +
					"is write-only: Octopus never answers it, so an imported feed cannot show it, and an update that " +
					"names none keeps the one Octopus holds. Octopus does not accept credentials with an address " +
					"that is not an HTTP address.",
				Sensitive: true,
				Optional:  true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					nugetFeedSecretDateValidator{},
				},
			},
			"space_id": GetFeedSpaceIdResourceSchema(nugetFeedDescription),
			"username": resourceSchema.StringAttribute{
				Description: "The username Octopus authenticates with. Octopus sends it, with the password, as Basic " +
					"authentication; a username of only white space is ignored when it authenticates, and the " +
					"password with it, so the plan warns about both. Octopus does not accept credentials with an " +
					"address that is not an HTTP address.",
				Sensitive: true,
				Optional:  true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					nugetFeedSecretDateValidator{},
				},
			},
		},
	}
}

func (n NugetFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

type NugetFeedTypeResourceModel struct {
	DownloadAttempts                  types.Int64  `tfsdk:"download_attempts"`
	DownloadRetryBackoffSeconds       types.Int64  `tfsdk:"download_retry_backoff_seconds"`
	FeedUri                           types.String `tfsdk:"feed_uri"`
	IsEnhancedMode                    types.Bool   `tfsdk:"is_enhanced_mode"`
	Name                              types.String `tfsdk:"name"`
	PackageAcquisitionLocationOptions types.List   `tfsdk:"package_acquisition_location_options"`
	Password                          types.String `tfsdk:"password"`
	SpaceID                           types.String `tfsdk:"space_id"`
	Username                          types.String `tfsdk:"username"`

	ResourceModel
}