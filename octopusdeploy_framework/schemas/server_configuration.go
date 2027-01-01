package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const ServerConfigurationResourceDescription = "server configuration"

const (
	ServerConfigurationResourceName   = "server_configuration"
	ServerConfigurationDataSourceName = "server_configuration"
)

// Octopus keeps one server configuration per instance and addresses it by its
// route rather than by an ID it allocates - the document it stores is reported
// under the fixed ID its singleton carries - so this resource gives that
// document the same ID in every state it holds.
const ServerConfigurationID = "serverconfig"

type ServerConfigurationResourceModel struct {
	ServerUri types.String `tfsdk:"server_uri"`

	ResourceModel
}

type ServerConfigurationDataSourceModel struct {
	ID        types.String `tfsdk:"id"`
	ServerUri types.String `tfsdk:"server_uri"`
}

type ServerConfigurationSchema struct{}

var _ EntitySchema = ServerConfigurationSchema{}

func (s ServerConfigurationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(ServerConfigurationResourceDescription) + " There is one server configuration per Octopus Deploy instance and it is system wide, so it belongs to no space, and it holds the single setting of the URI at which the instance is reached from outside itself. Destroying this resource changes nothing: Octopus offers no way of removing the configuration, so the instance keeps what was written here until something else writes it.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": resourceSchema.StringAttribute{
				Description: "The ID this resource gives the server configuration of the instance. Octopus addresses that configuration by its route and reports only the fixed ID its singleton carries rather than one it allocated for it, so this attribute, and the ID this resource is imported by, is the same for every instance.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"server_uri": resourceSchema.StringAttribute{
				Description: "The URI at which this Octopus Deploy instance is reached from outside itself, which is the address the instance puts in front of the links it hands out, and the one external services are pointed at when they are told where the instance is. An instance installed without one holds nothing, and Octopus then answers wherever that URI is needed with the first of its own listen prefixes instead - the localhost one when it listens on localhost alone. Octopus requires a value with every request it accepts and refuses a name it cannot read as a URI, which leaves the URI of the instance alone; it stores what it is given trimmed of surrounding whitespace and of any trailing slash, so a URI named with a trailing slash is held by this resource as it was named and the trimmed URI is what the instance reports, which is what the data source of the configuration answers. Leaving this attribute out keeps the URI the instance already holds, which is what a configuration naming nothing, or one imported onto an instance already holding a URI, is left with; naming an empty string is how the URI is cleared, which is the state an instance is installed holding.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					serverURIValidator{},
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
		},
	}
}

func (s ServerConfigurationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(ServerConfigurationResourceDescription + ". There is one server configuration per Octopus Deploy instance, it is system wide, so it belongs to no space and a space does not narrow it, and Octopus answers with it whether or not anything has ever named a URI on the instance"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id": datasourceSchema.StringAttribute{
				Description: "The ID the instance is addressed by for its server configuration, which Octopus reports as the fixed ID of its singleton, so it is the same for every instance.",
				Computed:    true,
			},
			"server_uri": datasourceSchema.StringAttribute{
				Description: "The URI at which this Octopus Deploy instance is reached from outside itself, as the instance stores it, which is trimmed of surrounding whitespace and of any trailing slash. An instance that has never been given one answers with nothing at all, which is where it falls back on its own listen prefixes wherever a URI is needed.",
				Computed:    true,
			},
		},
	}
}
