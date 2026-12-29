package schemas

import (
	"fmt"

	stringvalidator "github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const ociRegistryFeedDescription = "OCI registry feed"

// MaximumOCIRegistryFeedNameLength is what Octopus allows for the name of a feed.
// It counts UTF-16 code units, so a name holding a character outside the basic
// multilingual plane reaches it sooner than its rune count suggests.
const MaximumOCIRegistryFeedNameLength = 44

type OCIRegistryFeedSchema struct{}

func (m OCIRegistryFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages an OCI registry feed in Octopus Deploy, which reads images and Helm charts " +
			"out of a registry that speaks the OCI distribution API. Octopus does not contact the registry while the " +
			"feed is saved, so an address or credentials that do not work only show when the feed is used. The plan " +
			"warns about values Octopus stores and that cannot work. Octopus fixes the package acquisition locations of " +
			"this feed type to `Server` and `ExecutionTarget`.",
		Attributes: map[string]resourceSchema.Attribute{
			"feed_uri": resourceSchema.StringAttribute{
				Description: "The `oci://` address of the registry, such as `oci://registry.example.org`. Octopus trims " +
					"it and requires that `oci://` prefix, refusing another scheme. It then ignores the scheme when it " +
					"builds the request URL, and requests the address over **HTTPS** unless the host is the literal " +
					"`localhost`, so a registry served without TLS on a loopback address has to be written as " +
					"`oci://localhost:<port>`. A path is inserted *after* `/v2`, which is not where a registry behind a " +
					"proxy prefix answers, so leave it out unless it starts with `v2`. Octopus drops a query, a fragment " +
					"and any credentials in the address, and stores a credential in the clear; the plan refuses those.",
				Required:   true,
				Validators: []validator.String{ociRegistryFeedURIValidator{}},
			},
			"id": GetIdResourceSchema(),
			"name": resourceSchema.StringAttribute{
				Description: "The name of this feed. Octopus caps it at " + fmt.Sprint(MaximumOCIRegistryFeedNameLength) +
					" characters, counted in UTF-16 code units (`The field Name must be a string with a maximum length " +
					"of 44.`), and requires it to be unique in the space, ignoring case " +
					"(`A feed with this name already exists. Please choose a different name.`). It stores the name as it " +
					"is written, without trimming it, and refuses one that is blank or made only of periods. The other " +
					"characters it refuses depend on the operating system the server runs on.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					maxUTF16LengthValidator{maximum: MaximumOCIRegistryFeedNameLength, what: "name"},
				},
			},
			"password": resourceSchema.StringAttribute{
				Description: "The password Octopus authenticates with, sent as Basic authentication together with " +
					"`username`, or on its own with an empty user name when there is none. Octopus encodes the pair as " +
					"ASCII, so a character it does not know reaches the registry as a question mark. It is write-only: " +
					"Octopus never answers it, so an imported feed cannot show it, an update that names none keeps the " +
					"one Octopus holds, and one removed from the configuration is cleared.",
				Optional:  true,
				Sensitive: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					octopusDateSecretValidator{},
				},
			},
			"space_id": GetFeedSpaceIdResourceSchema(ociRegistryFeedDescription),
			"username": resourceSchema.StringAttribute{
				Description: "The user name Octopus authenticates with. Octopus stores it exactly as it is written - it " +
					"does not trim it for this feed type - and sends it as Basic authentication, with an empty password " +
					"when the feed has none, so a registry that requires authentication refuses the feed. The plan warns " +
					"about surrounding white space and about characters outside ASCII.",
				Optional:  true,
				Sensitive: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					octopusDateValidator{},
				},
			},
		},
	}
}

func (m OCIRegistryFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

var _ EntitySchema = OCIRegistryFeedSchema{}

type OCIRegistryFeedTypeResourceModel struct {
	FeedUri  types.String `tfsdk:"feed_uri"`
	Name     types.String `tfsdk:"name"`
	Password types.String `tfsdk:"password"`
	SpaceID  types.String `tfsdk:"space_id"`
	Username types.String `tfsdk:"username"`

	ResourceModel
}
