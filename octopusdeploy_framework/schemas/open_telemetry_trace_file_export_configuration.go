package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const OpenTelemetryTraceFileExportConfigurationResourceDescription = "OpenTelemetry trace file export configuration"

const (
	OpenTelemetryTraceFileExportConfigurationResourceName   = "open_telemetry_trace_file_export_configuration"
	OpenTelemetryTraceFileExportConfigurationDataSourceName = "open_telemetry_trace_file_export_configuration"
)

// Octopus keeps one OpenTelemetry trace file export configuration per instance
// and addresses it by its route rather than by an ID it allocates - the document
// it stores is reported under the fixed ID its singleton carries, though the
// configuration it answers with names no ID at all - so this resource gives that
// document the same ID in every state it holds.
const OpenTelemetryTraceFileExportConfigurationID = "opentelemetry-trace-file-export"

// The smallest storage budget Octopus accepts for the trace files of the instance.
//
// Octopus refuses anything smaller rather than accepting it and enforcing it, and
// it does so with an error of the request rather than with a configuration saying
// so, which is why the provider refuses one before asking: the limit is a floor on
// how much of the disk of the instance the traces are allowed to take, and a
// budget below it would leave the exporter with less than the few files it rolls
// over at 50 MB apiece.
const OpenTelemetryTraceFileExportConfigurationMinimumStorageSizeMegabytes = 250

// The smallest age Octopus accepts for the trace files of the instance, which is
// the age that turns age-based cleanup off rather than the age that cleans
// everything up: Octopus keeps whatever it writes until the storage budget of the
// configuration runs out, and refuses an age below this one.
const OpenTelemetryTraceFileExportConfigurationMinimumRetentionDays = 0

type OpenTelemetryTraceFileExportConfigurationResourceModel struct {
	Enabled                 types.Bool  `tfsdk:"enabled"`
	MaxStorageSizeMegabytes types.Int64 `tfsdk:"max_storage_size_megabytes"`
	RetentionDays           types.Int64 `tfsdk:"retention_days"`

	ResourceModel
}

type OpenTelemetryTraceFileExportConfigurationDataSourceModel struct {
	Enabled                 types.Bool   `tfsdk:"enabled"`
	ID                      types.String `tfsdk:"id"`
	MaxStorageSizeMegabytes types.Int64  `tfsdk:"max_storage_size_megabytes"`
	RetentionDays           types.Int64  `tfsdk:"retention_days"`
}

type OpenTelemetryTraceFileExportConfigurationSchema struct{}

var _ EntitySchema = OpenTelemetryTraceFileExportConfigurationSchema{}

func (s OpenTelemetryTraceFileExportConfigurationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(OpenTelemetryTraceFileExportConfigurationResourceDescription) + " There is one OpenTelemetry trace file export configuration per Octopus Deploy instance and it is system wide, so it belongs to no space, and it decides whether the instance writes the traces it collects to files on the disk of the server, how much of that disk those files may take, and how long they are kept. Destroying this resource changes nothing: Octopus offers no way of removing the configuration, so the export written here is what the instance keeps until something else writes it, and the trace files it has already written are left where they are.",
		Attributes: map[string]resourceSchema.Attribute{
			"enabled": resourceSchema.BoolAttribute{
				Description: "Whether the instance writes the OpenTelemetry traces it collects to files on the disk of the server. Octopus requires a value for this with every request it accepts, so the provider always writes one: leaving this attribute out keeps the value the instance already holds, which is what a configuration naming only the size or only the age, or one imported onto an instance with export already switched on, is left with. An instance running under an Octopus Cloud licence refuses this being turned on - Cloud has no disk of its own for the traces to pile up on - unless the instance is started with `OCTOPUS__OpenTelemetryTraceFileExport__AllowInOctopusCloud` set, and the instance refuses such a request rather than accepting it.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"id": resourceSchema.StringAttribute{
				Description: "The ID this resource gives the OpenTelemetry trace file export configuration of the instance. Octopus addresses that configuration by its route, and reports no ID of it at all beyond the fixed ID its singleton carries internally, so this attribute, and the ID this resource is imported by, is the same for every instance.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"max_storage_size_megabytes": resourceSchema.Int64Attribute{
				Description: "How much of the disk of the server the trace files of the instance are allowed to take between them, which is the budget Octopus keeps the export inside by deleting the oldest trace files once the total goes over it. Octopus rolls each trace file over at 50 MB, keeps a like-sized gap under this limit so new traces have somewhere to land, and refuses a budget below 250 MB rather than accepting one, so an instance with a smaller disk is better served by leaving export off than by naming a small budget here. Octopus requires a value for this with every request it accepts, so the provider always writes one: leaving this attribute out keeps the budget the instance already holds rather than settling on a budget of the provider's own.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
				Validators: []validator.Int64{
					int64validator.AtLeast(OpenTelemetryTraceFileExportConfigurationMinimumStorageSizeMegabytes),
				},
			},
			"retention_days": resourceSchema.Int64Attribute{
				Description: "How many days trace files are kept for, counted from when each file was written, with the oldest going first when the storage budget runs out whatever this says. `0` switches the age-based cleanup off and leaves only the storage budget cleaning up, which is how the traces of an instance are kept until its disk is needed for them; it is not how everything is thrown away, and Octopus refuses an age below it. Octopus requires a value for this with every request it accepts, so the provider always writes one: leaving this attribute out keeps the age the instance already holds rather than settling on an age of the provider's own.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
				Validators: []validator.Int64{
					int64validator.AtLeast(OpenTelemetryTraceFileExportConfigurationMinimumRetentionDays),
				},
			},
		},
	}
}

func (s OpenTelemetryTraceFileExportConfigurationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(OpenTelemetryTraceFileExportConfigurationResourceDescription + ". There is one OpenTelemetry trace file export configuration per Octopus Deploy instance, it is system wide, so it belongs to no space and a space does not narrow it, and Octopus answers with the export it installed - traces not written anywhere, a storage budget of 500 MB and no age limit - whether or not anything has ever written to it"),
		Attributes: map[string]datasourceSchema.Attribute{
			"enabled": datasourceSchema.BoolAttribute{
				Description: "Whether the instance writes the OpenTelemetry traces it collects to files on the disk of the server, which is what says whether the traces of an instance are readable at all when nothing collects them over the network.",
				Computed:    true,
			},
			"id": datasourceSchema.StringAttribute{
				Description: "The ID the instance is addressed by for its OpenTelemetry trace file export configuration, which is the fixed ID of its singleton rather than one Octopus allocated, so it is the same for every instance.",
				Computed:    true,
			},
			"max_storage_size_megabytes": datasourceSchema.Int64Attribute{
				Description: "How much of the disk of the server the trace files of the instance may take between them before Octopus starts deleting the oldest of them, which is also how much of the disk is expected to be free: Octopus deletes down to a 50 MB gap under this budget rather than to the budget itself.",
				Computed:    true,
			},
			"retention_days": datasourceSchema.Int64Attribute{
				Description: "How many days trace files are kept for, `0` meaning Octopus keeps them until the storage budget of the instance needs the disk for them rather than keeping them for no days at all.",
				Computed:    true,
			},
		},
	}
}
