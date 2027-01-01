package schemas

import (
	"math"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const RetentionDefaultConfigurationResourceDescription = "retention default configuration"

const (
	RetentionDefaultConfigurationResourceName   = "retention_default_configuration"
	RetentionDefaultConfigurationDataSourceName = "retention_default_configuration"
)

// Octopus keeps one retention default configuration per instance and addresses it
// by its route rather than by an ID it allocates - the document it stores is
// reported under the fixed ID its singleton carries - so this resource gives that
// document the same ID in every state it holds.
const RetentionDefaultConfigurationID = "retention-default"

// The smallest number of days Octopus accepts for the default retention policy of
// the instance, which it enforces itself and refuses anything below.
const RetentionDefaultConfigurationMinimumDays = 0

// The largest number of days Octopus stores for the default retention policy of
// the instance: it keeps the count as a C# int, so a count above this is refused
// with a JSON conversion error rather than stored.
const RetentionDefaultConfigurationMaximumDays = math.MaxInt32

type RetentionDefaultConfigurationResourceModel struct {
	RetentionDays types.Int64 `tfsdk:"retention_days"`

	ResourceModel
}

type RetentionDefaultConfigurationDataSourceModel struct {
	ID            types.String `tfsdk:"id"`
	RetentionDays types.Int64  `tfsdk:"retention_days"`
}

type RetentionDefaultConfigurationSchema struct{}

var _ EntitySchema = RetentionDefaultConfigurationSchema{}

func (s RetentionDefaultConfigurationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(RetentionDefaultConfigurationResourceDescription) + " There is one retention default configuration per Octopus Deploy instance and it is system wide, so it belongs to no space, and it holds the retention policy Octopus falls back on for everything on the instance that names none of its own. Destroying this resource changes nothing: Octopus offers no way of removing the configuration, so the instance keeps what was written here until something else writes it.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": resourceSchema.StringAttribute{
				Description: "The ID this resource gives the retention default configuration of the instance. Octopus addresses that configuration by its route and reports only the fixed ID its singleton carries rather than one it allocated for it, so this attribute, and the ID this resource is imported by, is the same for every instance.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"retention_days": resourceSchema.Int64Attribute{
				Description: "How many days Octopus keeps the things it retires for anything on the instance that names no retention policy of its own, which is the policy a lifecycle, a project or a space leaving retention unset falls back on. Octopus reports no default for an instance holding none, which is where it keeps everything forever, and refuses a negative count as well as a count above the limit the licence of the instance allows - a limit the provider cannot read for itself, so an instance licensed to keep less than this is refused by Octopus. Octopus replaces the whole configuration with every request it accepts and this configuration holds no setting besides this one, so leaving this attribute out is how the default is cleared rather than how the value the instance holds is kept: a default set in the web interface is adopted by naming it here.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(RetentionDefaultConfigurationMinimumDays, RetentionDefaultConfigurationMaximumDays),
				},
			},
		},
	}
}

func (s RetentionDefaultConfigurationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(RetentionDefaultConfigurationResourceDescription + "s. There is one retention default configuration per Octopus Deploy instance, it is system wide, so it belongs to no space and a space does not narrow it, and Octopus answers with it whether or not anything has ever set a default on the instance"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id": datasourceSchema.StringAttribute{
				Description: "The ID the instance is addressed by for its retention default configuration, which Octopus reports as the fixed ID of its singleton, so it is the same for every instance.",
				Computed:    true,
			},
			"retention_days": datasourceSchema.Int64Attribute{
				Description: "How many days Octopus keeps the things it retires for anything on the instance that names no retention policy of its own, or null when the instance holds no default and keeps everything forever.",
				Computed:    true,
			},
		},
	}
}
