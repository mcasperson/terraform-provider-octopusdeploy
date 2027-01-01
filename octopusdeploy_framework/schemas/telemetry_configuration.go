package schemas

import (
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

const TelemetryConfigurationResourceDescription = "telemetry configuration"

const (
	TelemetryConfigurationResourceName   = "telemetry_configuration"
	TelemetryConfigurationDataSourceName = "telemetry_configuration"
)

// Octopus keeps one telemetry configuration per instance and addresses it by its
// route rather than by an ID it allocates - the document it stores is reported
// under the fixed ID its singleton carries - so this resource gives that
// document the same ID in every state it holds.
const TelemetryConfigurationID = "telemetry"

// TelemetryConfigurationModes are the telemetry modes Octopus answers in the
// casing written here.
//
// Octopus does not refuse a spelling outside these: it parses the mode
// case-insensitively, accepts numeric spellings ("0" for All, "1" for
// UsageOnly), and reads an unknown, padded or missing mode as the mode the
// configuration already held, answering the canonical spelling for all of
// them. A non-canonical spelling cannot be planned into the canonical one
// (Terraform core rejects a plan differing from a known config value), so the
// provider refuses one at plan time rather than writing it and failing the
// apply as an inconsistent result.
var TelemetryConfigurationModes = []string{"All", "UsageOnly"}

type TelemetryConfigurationResourceModel struct {
	Enabled             types.Bool   `tfsdk:"enabled"`
	IsTelemetryEnforced types.Bool   `tfsdk:"is_telemetry_enforced"`
	Mode                types.String `tfsdk:"mode"`
	ShowAsNewUntil      types.String `tfsdk:"show_as_new_until"`

	ResourceModel
}

type TelemetryConfigurationDataSourceModel struct {
	Enabled             types.Bool   `tfsdk:"enabled"`
	ID                  types.String `tfsdk:"id"`
	IsTelemetryEnforced types.Bool   `tfsdk:"is_telemetry_enforced"`
	Mode                types.String `tfsdk:"mode"`
	ShowAsNewUntil      types.String `tfsdk:"show_as_new_until"`
}

type TelemetryConfigurationSchema struct{}

var _ EntitySchema = TelemetryConfigurationSchema{}

func (s TelemetryConfigurationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(TelemetryConfigurationResourceDescription) + " There is one telemetry configuration per Octopus Deploy instance and it is system wide, so it belongs to no space, and it governs whether the instance reports how it is used to octopus.com and how much of that reporting it makes. Destroying this resource changes nothing: Octopus offers no way of removing the configuration, so the reporting written here is what the instance keeps until something else writes it.",
		Attributes: map[string]resourceSchema.Attribute{
			"enabled": resourceSchema.BoolAttribute{
				Description: "Whether the instance reports how it is used at all. Octopus reads a request naming no value for this as asking for false rather than as asking to keep what it holds, so the provider always writes one: leaving this attribute out keeps the value the instance already holds, which is what a configuration naming only the mode, or one imported onto an instance holding a value of its own, is left with. A licence that enforces telemetry refuses an instance not reporting, which the instance refuses rather than accepting.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"id": resourceSchema.StringAttribute{
				Description: "The ID this resource gives the telemetry configuration of the instance. Octopus addresses that configuration by its route and reports only the fixed ID its singleton carries rather than one it allocated for it, so this attribute, and the ID this resource is imported by, is the same for every instance.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"is_telemetry_enforced": resourceSchema.BoolAttribute{
				Description: "Whether the licence the instance is running under obliges it to report telemetry, which Octopus answers from that licence rather than from anything this resource or the web portal writes, so it is reported rather than set. An enforced licence refuses a request turning reporting off, or naming a mode short of `All`.",
				Computed:    true,
			},
			"mode": resourceSchema.StringAttribute{
				Description: "How much the instance reports while it reports: `All` reports everything Octopus collects, and `UsageOnly` reports how the instance is used while withholding the content of what it holds. Octopus parses the mode case-insensitively, accepts numeric spellings, and reads an unknown or missing mode as the mode the configuration already holds, so only the two spellings written here are accepted: a plan cannot be rewritten into the canonical spelling Octopus answers. The provider always writes one, so leaving this attribute out keeps the mode the instance already holds rather than settling on a mode of the provider's own.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf(TelemetryConfigurationModes...),
				},
			},
			"show_as_new_until": resourceSchema.StringAttribute{
				Description: "When Octopus stopped presenting the telemetry configuration as new in the web portal, in the RFC3339 form Octopus reports it in. The instance holds this of its own: Octopus moves it back to the moment a write of the configuration lands whenever it is dated later than that, and reads nothing for it from a request, so it is reported rather than set.",
				Computed:    true,
			},
		},
	}
}

func (s TelemetryConfigurationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(TelemetryConfigurationResourceDescription + ". There is one telemetry configuration per Octopus Deploy instance, it is system wide, so it belongs to no space and a space does not narrow it, and Octopus answers with the configuration it installed whether or not anything has ever written to it"),
		Attributes: map[string]datasourceSchema.Attribute{
			"enabled": datasourceSchema.BoolAttribute{
				Description: "Whether the instance reports how it is used to octopus.com.",
				Computed:    true,
			},
			"id": datasourceSchema.StringAttribute{
				Description: "The ID the instance is addressed by for its telemetry configuration, which Octopus reports as the fixed ID of its singleton, so it is the same for every instance.",
				Computed:    true,
			},
			"is_telemetry_enforced": datasourceSchema.BoolAttribute{
				Description: "Whether the licence the instance runs under obliges it to report telemetry, which is why an instance whose reporting this reports as off may not be switchable at all.",
				Computed:    true,
			},
			"mode": datasourceSchema.StringAttribute{
				Description: "How much the instance reports while it reports, one of `All` or `UsageOnly`.",
				Computed:    true,
			},
			"show_as_new_until": datasourceSchema.StringAttribute{
				Description: "When Octopus stopped presenting the telemetry configuration as new in its web portal, which Octopus moves back to the present whenever the configuration is written while it is still dated in the future.",
				Computed:    true,
			},
		},
	}
}
