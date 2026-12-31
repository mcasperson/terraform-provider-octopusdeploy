package schemas

import (
	"regexp"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	pollingTentacleMachinePolicyIDPattern = regexp.MustCompile(`(?i)^MachinePolicies-\d+$`)
	pollingTentacleWorkerPoolIDPattern    = regexp.MustCompile(`(?i)^WorkerPools-\d+$`)
)

const (
	PollingTentacleWorkerResourceName    = "polling_tentacle_worker"
	PollingTentacleWorkersDataSourceName = "polling_tentacle_workers"

	// PollingTentacleCommunicationStyle is the communication style Octopus records for a polling Tentacle.
	PollingTentacleCommunicationStyle = "TentacleActive"
)

type PollingTentacleWorkerSchema struct{}

var _ EntitySchema = PollingTentacleWorkerSchema{}

func (m PollingTentacleWorkerSchema) GetResourceSchema() resourceSchema.Schema {
	name := GetNameResourceSchema(true).(resourceSchema.StringAttribute)
	name.Description = "The name of this resource. Octopus trims the surrounding whitespace from it and refuses a blank, over-long or reserved (`all`) name, and names are unique within a space ignoring case, so the provider refuses a padded, blank, over-long or reserved name while planning."
	name.Validators = append(name.Validators, listeningTentacleWorkerNameValidator{})

	spaceID := GetSpaceIdResourceSchema("Polling tentacle worker").(resourceSchema.StringAttribute)
	spaceID.Description = "The space ID associated with this polling tentacle worker. Octopus cannot move a worker to another space, so changing it replaces the worker."
	spaceID.PlanModifiers = append(spaceID.PlanModifiers, stringplanmodifier.RequiresReplace())

	machinePolicyID := GetRequiredStringResourceSchema("Select the machine policy")
	machinePolicyID.Validators = append(machinePolicyID.Validators, stringvalidator.RegexMatches(pollingTentacleMachinePolicyIDPattern, "machine_policy_id must be a machine policy ID, such as MachinePolicies-1"))

	uri := GetRequiredStringResourceSchema("The subscription URI the polling Tentacle uses to identify itself to the Octopus Server, for example `poll://abcdefghij0123456789/`. Octopus answers it in its normalised form (lowercase host, trailing slash); a configured value that only differs in that way is kept as written.")
	uri.Validators = []validator.String{pollingTentacleURIValidator{}}

	thumbprint := GetRequiredStringResourceSchema("The X509 certificate thumbprint that securely identifies the Tentacle")
	thumbprint.Description = "The X509 certificate thumbprint that securely identifies the Tentacle. Octopus requires a non-empty value of hexadecimal characters, checked before it trims the value, so surrounding whitespace is refused as well."
	thumbprint.Validators = append(thumbprint.Validators, listeningTentacleThumbprintValidator{})

	return resourceSchema.Schema{
		Description: "This resource manages a polling tentacle worker in Octopus Deploy.",
		Attributes: map[string]resourceSchema.Attribute{
			"id":                GetIdResourceSchema(),
			"name":              name,
			"space_id":          spaceID,
			"is_disabled":       GetOptionalBooleanResourceAttribute("When disabled, worker will not be included in any deployments", false),
			"machine_policy_id": machinePolicyID,
			"uri":               uri,
			"thumbprint":        thumbprint,
			"worker_pool_ids": resourceSchema.SetAttribute{
				ElementType: types.StringType,
				Description: "Select at least one worker pool for the worker",
				Required:    true,
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					noNullElementsValidator{},
					setvalidator.ValueStringsAre(stringvalidator.RegexMatches(pollingTentacleWorkerPoolIDPattern, "worker_pool_ids must be worker pool IDs, such as WorkerPools-1")),
				},
			},
		},
	}
}

func (m PollingTentacleWorkerSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Provides information about existing polling tentacle workers.",
		Attributes: map[string]datasourceSchema.Attribute{
			"ids":          GetQueryIDsDatasourceSchema(),
			"name":         GetNameDatasourceSchema(false),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"skip":         GetQuerySkipDatasourceSchema(),
			"take":         GetQueryTakeDatasourceSchema(),
			"space_id":     GetSpaceIdDatasourceSchema("polling tentacle workers", false),
			"health_statuses": datasourceSchema.ListAttribute{
				Description: "A filter to search by health statuses",
				ElementType: types.StringType,
				Optional:    true,
			},
			"shell_names": datasourceSchema.ListAttribute{
				Description: "A filter to search by shell names",
				ElementType: types.StringType,
				Optional:    true,
			},
			"thumbprint": datasourceSchema.StringAttribute{
				Description: "A filter to search by thumbprint",
				Optional:    true,
			},
			"is_disabled": GetBooleanDatasourceAttribute("A filter to search by the disabled status of a worker", true),

			// response
			"id": GetIdDatasourceSchema(true),
			"polling_tentacle_workers": datasourceSchema.ListNestedAttribute{
				Description: "A list of polling tentacle workers that match the filter(s).",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":                GetIdDatasourceSchema(true),
						"space_id":          GetSpaceIdDatasourceSchema("polling tentacle workers", true),
						"name":              GetReadonlyNameDatasourceSchema(),
						"is_disabled":       datasourceSchema.BoolAttribute{Computed: true},
						"machine_policy_id": datasourceSchema.StringAttribute{Computed: true},
						"worker_pool_ids": datasourceSchema.ListAttribute{
							ElementType: types.StringType,
							Computed:    true,
						},
						"health_status": datasourceSchema.StringAttribute{Computed: true},
						"uri":           datasourceSchema.StringAttribute{Computed: true},
						"thumbprint":    datasourceSchema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

type PollingTentacleWorkerResourceModel struct {
	Name            types.String `tfsdk:"name"`
	SpaceID         types.String `tfsdk:"space_id"`
	IsDisabled      types.Bool   `tfsdk:"is_disabled"`
	WorkerPoolIDs   types.Set    `tfsdk:"worker_pool_ids"`
	MachinePolicyID types.String `tfsdk:"machine_policy_id"`
	Uri             types.String `tfsdk:"uri"`
	Thumbprint      types.String `tfsdk:"thumbprint"`

	ResourceModel
}

type PollingTentacleWorkersDataSourceModel struct {
	ID                     types.String `tfsdk:"id"`
	IDs                    types.List   `tfsdk:"ids"`
	Name                   types.String `tfsdk:"name"`
	PartialName            types.String `tfsdk:"partial_name"`
	Skip                   types.Int64  `tfsdk:"skip"`
	Take                   types.Int64  `tfsdk:"take"`
	SpaceID                types.String `tfsdk:"space_id"`
	HealthStatuses         types.List   `tfsdk:"health_statuses"`
	ShellNames             types.List   `tfsdk:"shell_names"`
	Thumbprint             types.String `tfsdk:"thumbprint"`
	IsDisabled             types.Bool   `tfsdk:"is_disabled"`
	PollingTentacleWorkers types.List   `tfsdk:"polling_tentacle_workers"`
}

func PollingTentacleWorkerObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                types.StringType,
		"space_id":          types.StringType,
		"name":              types.StringType,
		"is_disabled":       types.BoolType,
		"machine_policy_id": types.StringType,
		"worker_pool_ids":   types.ListType{ElemType: types.StringType},
		"health_status":     types.StringType,
		"uri":               types.StringType,
		"thumbprint":        types.StringType,
	}
}

// FlattenPollingTentacleWorker turns a worker into a data source element. It answers ok=false for any worker that
// is not a polling Tentacle, so callers can skip it rather than report a half-empty element.
func FlattenPollingTentacleWorker(worker *machines.Worker) (attr.Value, bool) {
	if worker == nil {
		return nil, false
	}
	endpoint, ok := worker.Endpoint.(*machines.PollingTentacleEndpoint)
	if !ok || endpoint == nil {
		return nil, false
	}

	uri := types.StringNull()
	if endpoint.URI != nil {
		uri = util.StringOrNull(endpoint.URI.String())
	}

	return util.ObjectValue(PollingTentacleWorkerObjectType(), map[string]attr.Value{
		"id":                types.StringValue(worker.GetID()),
		"space_id":          types.StringValue(worker.SpaceID),
		"name":              types.StringValue(worker.Name),
		"is_disabled":       types.BoolValue(worker.IsDisabled),
		"machine_policy_id": types.StringValue(worker.MachinePolicyID),
		"worker_pool_ids":   types.ListValueMust(types.StringType, util.ToValueSlice(worker.WorkerPoolIDs)),
		"health_status":     types.StringValue(worker.HealthStatus),
		"uri":               uri,
		"thumbprint":        util.StringOrNull(endpoint.Thumbprint),
	}), true
}
