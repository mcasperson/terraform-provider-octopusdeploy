package schemas

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const artifactoryGenericFeedDescription = "artifactory generic feed"

type ArtifactoryGenericFeedSchema struct{}

var _ EntitySchema = ArtifactoryGenericFeedSchema{}

func (a ArtifactoryGenericFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages an Artifactory Generic feed in Octopus Deploy, which serves " +
			"packages out of a JFrog Artifactory generic repository. Octopus fixes the package acquisition " +
			"locations of this feed type to `Server` and `ExecutionTarget`, so " +
			"`package_acquisition_location_options` should be left out.",
		Attributes: map[string]resourceSchema.Attribute{
			"feed_uri": resourceSchema.StringAttribute{
				Description: "The URL of the Artifactory instance holding the packages, such as " +
					"`https://artifactory.example.org`. Leave out the `/artifactory` part, because Octopus adds " +
					"`/artifactory/api/search/aql` itself. It must be an `http` or `https` URL without a user name, " +
					"password, query or fragment.",
				Required:   true,
				Validators: []validator.String{artifactoryURLValidator{}},
			},
			"id":       GetIdResourceSchema(),
			"name":     GetNameResourceSchema(true),
			"space_id": GetFeedSpaceIdResourceSchema(artifactoryGenericFeedDescription),
			"package_acquisition_location_options": resourceSchema.ListAttribute{
				Description: "Where Octopus acquires the packages of this feed. Octopus fixes this to `Server` and " +
					"`ExecutionTarget`, and any other value is refused. Leave this out.",
				Computed:      true,
				ElementType:   types.StringType,
				Optional:      true,
				Validators:    []validator.List{fixedAcquisitionLocationsValidator{feed: "an Artifactory Generic feed", locations: []string{"Server", "ExecutionTarget"}}},
				PlanModifiers: []planmodifier.List{listplanmodifier.UseNonNullStateForUnknown()},
			},
			"password": resourceSchema.StringAttribute{
				Description: "The password or access token Octopus sends to Artifactory. Octopus never returns it, so an " +
					"imported feed starts without one. An update keeps a password that only Octopus knows, but it can't " +
					"follow the feed to another server or space: name it here to change `feed_uri` or `space_id`. " +
					"Removing a password from the configuration removes it from Octopus.",
				Optional:  true,
				Sensitive: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "must not be blank, because Octopus sends no credentials then"),
				},
			},
			"username": resourceSchema.StringAttribute{
				Description: "The username Octopus sends to Artifactory. Octopus sends it only together with a " +
					"`password`, and reads the repository anonymously otherwise.",
				Optional:   true,
				Sensitive:  true,
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"repository": resourceSchema.StringAttribute{
				Description: "The key of the Artifactory generic repository the packages are read from, such as " +
					"`generic-local`.",
				Required: true,
			},
			"layout_regex": resourceSchema.StringAttribute{
				Description: "A .NET regular expression which reads the package out of the path of each artifact in the " +
					"repository. The named group `module` holds the name of the package and `baseRev` its version, and " +
					"without them no version is found. `orgPath` and `ext` are optional. The name of the file has to " +
					"contain the `module`. Octopus refuses a malformed expression when the feed is saved. When this is " +
					"omitted, Octopus uses its own Maven-style layout.",
				Validators: []validator.String{artifactoryLayoutValidator{}},
				Optional:   true,
			},
		},
	}
}

func (a ArtifactoryGenericFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

type ArtifactoryGenericFeedTypeResourceModel struct {
	FeedUri                           types.String `tfsdk:"feed_uri"`
	Name                              types.String `tfsdk:"name"`
	PackageAcquisitionLocationOptions types.List   `tfsdk:"package_acquisition_location_options"`
	Password                          types.String `tfsdk:"password"`
	SpaceID                           types.String `tfsdk:"space_id"`
	Username                          types.String `tfsdk:"username"`
	Repository                        types.String `tfsdk:"repository"`
	LayoutRegex                       types.String `tfsdk:"layout_regex"`

	ResourceModel
}
