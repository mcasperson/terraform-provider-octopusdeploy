package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const MaintenanceConfigurationResourceDescription = "maintenance configuration"

const (
	MaintenanceConfigurationResourceName   = "maintenance_configuration"
	MaintenanceConfigurationDataSourceName = "maintenance_configuration"
)

// Octopus keeps one maintenance configuration per instance and addresses it by
// its route rather than by an ID it allocates - the document it stores is
// reported under the fixed ID its singleton carries - so this resource gives that
// document the same ID in every state it holds.
const MaintenanceConfigurationID = "maintenance"

type MaintenanceConfigurationResourceModel struct {
	IsInMaintenanceMode types.Bool `tfsdk:"is_in_maintenance_mode"`

	ResourceModel
}

type MaintenanceConfigurationDataSourceModel struct {
	ID                  types.String `tfsdk:"id"`
	IsInMaintenanceMode types.Bool   `tfsdk:"is_in_maintenance_mode"`
}

type MaintenanceConfigurationSchema struct{}

var _ EntitySchema = MaintenanceConfigurationSchema{}

func (s MaintenanceConfigurationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(MaintenanceConfigurationResourceDescription) + " There is one maintenance configuration per Octopus Deploy instance and it is system wide, so it belongs to no space, and it holds the single setting of whether the instance treats itself as being under maintenance. Destroying this resource changes nothing: Octopus offers no way of removing the configuration, so the instance stays in whatever mode was last written to it, which is why a configuration of this type is destroyed leaving the instance in maintenance mode if that is where it was left.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": resourceSchema.StringAttribute{
				Description: "The ID this resource gives the maintenance configuration of the instance. Octopus addresses that configuration by its route and reports only the fixed ID its singleton carries rather than one it allocated for it, so this attribute, and the ID this resource is imported by, is the same for every instance.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"is_in_maintenance_mode": resourceSchema.BoolAttribute{
				Description: "Whether this Octopus Deploy instance treats itself as being under maintenance, which is the setting the instance reports of itself wherever its status is asked for and the one its web interface turns into a notice to everyone using it. While the instance is in maintenance mode it refuses changes asked for by anyone who cannot administer the instance, telling them the server is undergoing maintenance; everything everyone can still do is read, and the routes needed to get the instance out of maintenance again - the maintenance configuration itself, signing in and signing out, and the callback URLs of the sign-in providers the instance has - stay open to everyone, and an administrator - and an API key of one - can keep making changes whatever mode the instance is in. The mode changes nothing else about the instance: the tasks it has already been asked to run keep running, its triggers keep firing, and nothing about it is paused or stopped by this setting being turned on. Octopus requires a value for this with every request it accepts, so the provider always writes one: leaving this attribute out keeps the mode the instance already holds, which is what a configuration naming nothing, or one imported onto an instance already in maintenance mode, is left with. An instance is installed not being in maintenance mode.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseNonNullStateForUnknown(),
				},
			},
		},
	}
}

func (s MaintenanceConfigurationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(MaintenanceConfigurationResourceDescription + ". There is one maintenance configuration per Octopus Deploy instance, it is system wide, so it belongs to no space and a space does not narrow it, and Octopus answers with it whether or not anything has ever written to it, an instance installed being one that is not in maintenance mode"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id": datasourceSchema.StringAttribute{
				Description: "The ID the instance is addressed by for its maintenance configuration, which is the fixed ID of its singleton rather than one Octopus allocated, so it is the same for every instance.",
				Computed:    true,
			},
			"is_in_maintenance_mode": datasourceSchema.BoolAttribute{
				Description: "Whether this Octopus Deploy instance currently treats itself as being under maintenance, which is how its status says it is, how its web interface says so to everyone using it, and whether changes are being refused for anyone who cannot administer the instance. This is the mode the instance holds rather than the mode a configuration asked for: the instance keeps whatever was last written to it, including a mode entered or left from its own web interface.",
				Computed:    true,
			},
		},
	}
}
