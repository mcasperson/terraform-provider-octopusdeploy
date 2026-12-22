package schemas

import (
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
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
			"`package_acquisition_location_options` cannot be set.",
		Attributes: map[string]resourceSchema.Attribute{
			"feed_uri": resourceSchema.StringAttribute{
				Description: "The URI of the Artifactory instance holding the packages, such as " +
					"`https://artifactory.example.org/artifactory`. This must be a valid URI, and Octopus " +
					"trims a trailing slash from it, so write the URI without one.",
				Required: true,
			},
			"id":                                   GetIdResourceSchema(),
			"name":                                 GetNameResourceSchema(true),
			"package_acquisition_location_options": GetPackageAcquisitionLocationOptionsResourceSchema(),
			"password":                             GetPasswordResourceSchema(false),
			"space_id":                             GetSpaceIdResourceSchema(artifactoryGenericFeedDescription),
			"username":                             GetUsernameResourceSchema(false),
			"repository": resourceSchema.StringAttribute{
				Description: "The key of the Artifactory generic repository the packages are read from, such as " +
					"`generic-local`.",
				Required: true,
			},
			"layout_regex": resourceSchema.StringAttribute{
				Description: "A regular expression which reads a package name, version and extension out of each " +
					"artifact path in the repository, using named groups such as `(?<module>[^/]+)`. Octopus " +
					"validates the pattern when the feed is saved and rejects a malformed one. When this is " +
					"omitted, Octopus matches paths with its own Maven-style layout.",
				Optional: true,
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
