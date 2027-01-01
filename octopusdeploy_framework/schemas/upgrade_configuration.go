package schemas

import (
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const UpgradeConfigurationResourceDescription = "upgrade configuration"

const (
	UpgradeConfigurationResourceName   = "upgrade_configuration"
	UpgradeConfigurationDataSourceName = "upgrade_configuration"
)

// Octopus keeps one upgrade configuration per instance and addresses it by its
// route rather than by an ID it allocates - the document it stores is reported
// under the fixed ID its singleton carries - so this resource gives that
// document the same ID in every state it holds.
const UpgradeConfigurationID = "upgrades"

// UpgradeConfigurationNotificationModes are the notification modes Octopus
// accepts, which it refuses any spelling of outside these, and answers in the
// casing written here.
var UpgradeConfigurationNotificationModes = []string{"AlwaysShow", "ShowOnlyMajorMinor", "NeverShow"}

// CanonicalUpgradeNotificationMode returns the spelling Octopus answers for a
// mode it accepts. Octopus parses the enum case-insensitively and trims the
// value, so "alwaysShow" and " AlwaysShow " are stored and answered as
// "AlwaysShow"; anything else, including the numeric spellings its JSON
// converter also accepts, has no canonical name here and returns "".
func CanonicalUpgradeNotificationMode(value string) string {
	for _, mode := range UpgradeConfigurationNotificationModes {
		if strings.EqualFold(strings.TrimSpace(value), mode) {
			return mode
		}
	}
	return ""
}

// The validator below requires the exact canonical spelling even though
// Octopus parses the mode case-insensitively and trims it: Terraform core
// rejects a plan whose value differs from a known config value, so a
// non-canonical spelling could never be planned into the canonical one
// Octopus answers, and would fail the apply as an inconsistent result.

type UpgradeConfigurationResourceModel struct {
	AllowChecking     types.Bool   `tfsdk:"allow_checking"`
	IncludeStatistics types.Bool   `tfsdk:"include_statistics"`
	NotificationMode  types.String `tfsdk:"notification_mode"`

	ResourceModel
}

type UpgradeConfigurationDataSourceModel struct {
	AllowChecking     types.Bool   `tfsdk:"allow_checking"`
	ID                types.String `tfsdk:"id"`
	IncludeStatistics types.Bool   `tfsdk:"include_statistics"`
	NotificationMode  types.String `tfsdk:"notification_mode"`
}

type UpgradeConfigurationSchema struct{}

var _ EntitySchema = UpgradeConfigurationSchema{}

func (s UpgradeConfigurationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(UpgradeConfigurationResourceDescription) + " There is one upgrade configuration per Octopus Deploy instance and it is system wide, so it belongs to no space, and it governs whether the instance asks octopus.com whether a newer version of itself is available and which of the notifications that check produces the web portal shows. Destroying this resource changes nothing: Octopus offers no way of removing the configuration, so the instance keeps what was written here until something else writes it.",
		Attributes: map[string]resourceSchema.Attribute{
			"allow_checking": resourceSchema.BoolAttribute{
				Description: "Whether Octopus asks octopus.com whether a newer version of the instance is available, which is where every upgrade notification it has to show comes from, so an instance not asking has nothing for the notification mode to select between. Octopus requires a value for this with every request it accepts, so the provider always writes one: leaving this attribute out keeps the value the instance already holds, which is what a configuration naming only the other attributes, or one imported onto an instance holding a value of its own, is left with.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"id": resourceSchema.StringAttribute{
				Description: "The ID this resource gives the upgrade configuration of the instance. Octopus addresses that configuration by its route and reports only the fixed ID its singleton carries rather than one it allocated for it, so this attribute, and the ID this resource is imported by, is the same for every instance.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"include_statistics": resourceSchema.BoolAttribute{
				Description: "Whether Octopus sends usage statistics along with the upgrade check it performs. Octopus marks this deprecated in favour of the telemetry configuration of the instance and still requires a value for it with every request it accepts, so the provider always writes one: leaving this attribute out keeps the value the instance already holds rather than settling on either one.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"notification_mode": resourceSchema.StringAttribute{
				Description: "Which of the upgrade notifications the web portal shows: `AlwaysShow` shows every notification the instance has, `ShowOnlyMajorMinor` shows those announcing a major or a minor version and hides those announcing a patch, and `NeverShow` hides them all without stopping the check that produced them, which leaves the version of itself the instance thinks is newest on record. Octopus refuses a mode outside those three, and requires one with every request it accepts, so the provider always writes one: leaving this attribute out keeps the mode the instance already holds rather than settling on a mode of the provider's own.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf(UpgradeConfigurationNotificationModes...),
				},
			},
		},
	}
}

func (s UpgradeConfigurationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(UpgradeConfigurationResourceDescription + ". There is one upgrade configuration per Octopus Deploy instance, it is system wide, so it belongs to no space and a space does not narrow it, and Octopus answers with it whether or not the instance has ever checked for a newer version of itself"),
		Attributes: map[string]datasourceSchema.Attribute{
			"allow_checking": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus asks octopus.com whether a newer version of the instance is available.",
				Computed:    true,
			},
			"id": datasourceSchema.StringAttribute{
				Description: "The ID the instance is addressed by for its upgrade configuration, which Octopus reports as the fixed ID of its singleton, so it is the same for every instance.",
				Computed:    true,
			},
			"include_statistics": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus sends usage statistics along with the upgrade check it performs, which Octopus marks deprecated in favour of the telemetry configuration of the instance.",
				Computed:    true,
			},
			"notification_mode": datasourceSchema.StringAttribute{
				Description: "Which of the upgrade notifications the web portal shows, one of `AlwaysShow`, `ShowOnlyMajorMinor` or `NeverShow`.",
				Computed:    true,
			},
		},
	}
}
