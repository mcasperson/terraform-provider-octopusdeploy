package schemas

import (
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type WorkersSchema struct{}

var _ EntitySchema = WorkersSchema{}

func (f WorkersSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{}
}

func (f WorkersSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Provides information about existing workers.",
		Attributes: map[string]datasourceSchema.Attribute{
			// Octopus drops an empty or null element of these filters, and a list holding
			// nothing but empty elements removes the filter altogether, answering every
			// worker in the space. The validators refuse such a list instead.
			"ids": datasourceSchema.ListAttribute{
				Description: "A filter to search by a list of IDs.",
				ElementType: types.StringType,
				Optional:    true,
				Validators: []validator.List{
					noNullListElementsValidator{},
					listvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
				},
			},
			"name":         GetNameDatasourceSchema(false),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"skip": datasourceSchema.Int64Attribute{
				Description: "A filter to specify the number of items to skip in the response. Leave it out, together with take, to receive every worker that matches the filters.",
				Optional:    true,
				// The server refuses a negative skip, and one past Int32.MaxValue.
				Validators: []validator.Int64{int64validator.Between(0, 2147483647)},
			},
			"take": datasourceSchema.Int64Attribute{
				Description: "A filter to specify the number of items to take (or return) in the response. Leave it out, together with skip, to receive every worker that matches the filters.",
				Optional:    true,
				// The server refuses a negative take, and one past Int32.MaxValue.
				Validators: []validator.Int64{int64validator.Between(0, 2147483647)},
			},
			"space_id": GetSpaceIdDatasourceSchema("workers", false),
			"communication_styles": datasourceSchema.ListAttribute{
				Description: "A filter to search by communication styles. An empty list leaves the filter out.",
				ElementType: types.StringType,
				Optional:    true,
				Validators: []validator.List{
					noNullListElementsValidator{},
					listvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
				},
			},
			"health_statuses": datasourceSchema.ListAttribute{
				Description: "A filter to search by health statuses. An empty list leaves the filter out.",
				ElementType: types.StringType,
				Optional:    true,
				Validators: []validator.List{
					noNullListElementsValidator{},
					listvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
				},
			},
			"is_disabled": datasourceSchema.BoolAttribute{
				Description: "A filter to search by disabled state. Leave it out to search workers in either state; false returns only the workers that are enabled, and true only the workers that are disabled.",
				Optional:    true,
				Computed:    true,
			},

			// response
			"id": GetIdDatasourceSchema(true),
			"workers": datasourceSchema.ListNestedAttribute{
				Description: "Every worker that matches the filters, in the order the server answers them. The order is not guaranteed to be stable between reads.",
				Computed:    true,
				Optional:    false,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":       GetIdDatasourceSchema(true),
						"space_id": GetSpaceIdDatasourceSchema("workers", true),
						"name":     GetReadonlyNameDatasourceSchema(),
						"is_disabled": datasourceSchema.BoolAttribute{
							Computed: true,
						},
						"machine_policy_id": datasourceSchema.StringAttribute{
							Computed: true,
						},
						"worker_pool_ids": datasourceSchema.ListAttribute{
							ElementType: types.StringType,
							Computed:    true,
						},
						"communication_style": datasourceSchema.StringAttribute{
							Computed: true,
						},
						"health_status": datasourceSchema.StringAttribute{
							Computed: true,
						},
						"proxy_id": datasourceSchema.StringAttribute{
							Computed: true,
						},
						"uri": datasourceSchema.StringAttribute{
							Computed: true,
						},
						"thumbprint": datasourceSchema.StringAttribute{
							Computed: true,
						},
						"account_id": datasourceSchema.StringAttribute{
							Computed: true,
						},
						"host": datasourceSchema.StringAttribute{
							Computed: true,
						},
						"port": datasourceSchema.Int64Attribute{
							Computed: true,
						},
						"fingerprint": datasourceSchema.StringAttribute{
							Computed: true,
						},
						"dotnet_platform": datasourceSchema.StringAttribute{
							Computed: true,
						},
					},
				},
			},
		},
	}
}

type WorkersDataSourceModel struct {
	ID                 types.String `tfsdk:"id"`
	IDs                types.List   `tfsdk:"ids"`
	Name               types.String `tfsdk:"name"`
	PartialName        types.String `tfsdk:"partial_name"`
	Skip               types.Int64  `tfsdk:"skip"`
	Take               types.Int64  `tfsdk:"take"`
	SpaceID            types.String `tfsdk:"space_id"`
	CommunicationStyle types.List   `tfsdk:"communication_styles"`
	HealthStatuses     types.List   `tfsdk:"health_statuses"`
	IsDisabled         types.Bool   `tfsdk:"is_disabled"`
	Workers            types.List   `tfsdk:"workers"`
}

func FlattenWorker(worker *machines.Worker) attr.Value {
	proxyId := types.StringNull()
	uri := types.StringNull()
	thumbprint := types.StringNull()
	accountId := types.StringNull()
	host := types.StringNull()
	port := types.Int64Null()
	fingerprint := types.StringNull()
	dotnetPlatform := types.StringNull()

	// The client leaves the endpoint out when it does not know the communication style.
	communicationStyle := types.StringNull()
	if worker.Endpoint != nil {
		communicationStyle = types.StringValue(worker.Endpoint.GetCommunicationStyle())
	}

	switch endpoint := worker.Endpoint.(type) {
	case *machines.ListeningTentacleEndpoint:
		proxyId = util.StringOrNull(endpoint.ProxyID)
		if endpoint.URI != nil {
			uri = util.StringOrNull(endpoint.URI.String())
		}
		thumbprint = util.StringOrNull(endpoint.Thumbprint)
	case *machines.PollingTentacleEndpoint:
		if endpoint.URI != nil {
			uri = util.StringOrNull(endpoint.URI.String())
		}
		thumbprint = util.StringOrNull(endpoint.Thumbprint)
	case *machines.SSHEndpoint:
		proxyId = util.StringOrNull(endpoint.ProxyID)
		accountId = util.StringOrNull(endpoint.AccountID)
		host = util.StringOrNull(endpoint.Host)
		port = types.Int64Value(int64(endpoint.Port))
		fingerprint = util.StringOrNull(endpoint.Fingerprint)
		dotnetPlatform = util.StringOrNull(endpoint.DotNetCorePlatform)
	}

	return util.ObjectValue(WorkerObjectType(), map[string]attr.Value{
		"id":                  types.StringValue(worker.GetID()),
		"space_id":            types.StringValue(worker.SpaceID),
		"name":                types.StringValue(worker.Name),
		"is_disabled":         types.BoolValue(worker.IsDisabled),
		"communication_style": communicationStyle,
		"health_status":       types.StringValue(worker.HealthStatus),
		"machine_policy_id":   types.StringValue(worker.MachinePolicyID),
		"worker_pool_ids":     types.ListValueMust(types.StringType, util.ToValueSlice(worker.WorkerPoolIDs)),
		"proxy_id":            proxyId,
		"uri":                 uri,
		"thumbprint":          thumbprint,
		"account_id":          accountId,
		"host":                host,
		"port":                port,
		"fingerprint":         fingerprint,
		"dotnet_platform":     dotnetPlatform,
	})
}

func WorkerObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                  types.StringType,
		"space_id":            types.StringType,
		"name":                types.StringType,
		"is_disabled":         types.BoolType,
		"communication_style": types.StringType,
		"health_status":       types.StringType,
		"machine_policy_id":   types.StringType,
		"worker_pool_ids":     types.ListType{ElemType: types.StringType},
		"proxy_id":            types.StringType,
		"uri":                 types.StringType,
		"thumbprint":          types.StringType,
		"account_id":          types.StringType,
		"host":                types.StringType,
		"port":                types.Int64Type,
		"fingerprint":         types.StringType,
		"dotnet_platform":     types.StringType,
	}
}
