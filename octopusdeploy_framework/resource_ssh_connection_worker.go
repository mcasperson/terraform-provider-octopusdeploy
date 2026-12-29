package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type sshConnectionWorkerResource struct {
	*Config
}

func NewSSHConnectionWorkerResource() resource.Resource {
	return &sshConnectionWorkerResource{}
}

var _ resource.ResourceWithImportState = &sshConnectionWorkerResource{}

func (r *sshConnectionWorkerResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("ssh_connection_worker")
}

func (r *sshConnectionWorkerResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.SSHConnectionWorkerSchema{}.GetResourceSchema()
}

func (r *sshConnectionWorkerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *sshConnectionWorkerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.SSHConnectionWorkerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	worker := createSSHConnectionWorkerResource(ctx, data)

	tflog.Info(ctx, fmt.Sprintf("creating SSH connection worker: %s", data.Name.ValueString()))

	client := r.Config.Client
	createdWorker, err := workers.Add(client, worker)
	if err != nil {
		resp.Diagnostics.AddError("unable to create SSH connection worker", err.Error())
		return
	}

	if err := updateDataFromSSHConnectionWorker(ctx, data, data.SpaceID.ValueString(), createdWorker); err != nil {
		resp.Diagnostics.AddError("unable to load SSH connection worker", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("SSH connection worker created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *sshConnectionWorkerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.SSHConnectionWorkerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading SSH connection worker (%s)", data.ID))

	client := r.Config.Client
	worker, err := workers.GetByID(client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "SSH connection worker"); err != nil {
			resp.Diagnostics.AddError("unable to load SSH connection worker", err.Error())
		}
		return
	}

	if err := updateDataFromSSHConnectionWorker(ctx, data, data.SpaceID.ValueString(), worker); err != nil {
		resp.Diagnostics.AddError("unable to load SSH connection worker", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("SSH connection worker read (%s)", worker.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *sshConnectionWorkerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.SSHConnectionWorkerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating SSH connection worker '%s'", data.ID.ValueString()))

	worker := createSSHConnectionWorkerResource(ctx, data)
	worker.ID = state.ID.ValueString()

	tflog.Info(ctx, fmt.Sprintf("updating SSH connection worker (%s)", data.ID))

	client := r.Config.Client
	updatedWorker, err := workers.Update(client, worker)
	if err != nil {
		resp.Diagnostics.AddError("unable to update SSH connection worker", err.Error())
		return
	}

	if err := updateDataFromSSHConnectionWorker(ctx, data, state.SpaceID.ValueString(), updatedWorker); err != nil {
		resp.Diagnostics.AddError("unable to load SSH connection worker", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("SSH connection worker updated (%s)", data.ID))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *sshConnectionWorkerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.SSHConnectionWorkerResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := workers.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete SSH connection worker", err.Error())
		return
	}
}

func createSSHConnectionWorkerResource(ctx context.Context, data *schemas.SSHConnectionWorkerResourceModel) *machines.Worker {
	endpoint := internal.NewSSHEndpoint(data.Host.ValueString(), int(data.Port.ValueInt64()), data.Fingerprint.ValueString())
	endpoint.AccountID = data.AccountId.ValueString()
	endpoint.DotNetCorePlatform = data.DotnetPlatform.ValueString()
	endpoint.ProxyID = data.ProxyID.ValueString()

	worker := machines.NewWorker(data.Name.ValueString(), endpoint)
	worker.SpaceID = data.SpaceID.ValueString()
	worker.IsDisabled = data.IsDisabled.ValueBool()
	worker.MachinePolicyID = data.MachinePolicyID.ValueString()

	if !data.WorkerPoolIDs.IsNull() {
		workerPools := util.StringElements(data.WorkerPoolIDs)
		worker.WorkerPoolIDs = workerPools
	}

	return worker
}

func updateDataFromSSHConnectionWorker(ctx context.Context, data *schemas.SSHConnectionWorkerResourceModel, spaceId string, worker *machines.Worker) error {
	endpoint, err := internal.AsEndpoint[*machines.SSHEndpoint](worker.GetID(), worker.Endpoint)
	if err != nil {
		return err
	}

	data.ID = types.StringValue(worker.ID)
	// Octopus answers the space the worker actually lives in, and canonicalises
	// the space, machine policy and pool IDs it is given. Storing the answered
	// values when the configuration only differs in case would make every
	// later plan replace or change the worker, so keep the configured spelling
	// whenever it names the same ID, and use the answered space when none was
	// configured (for example after an import).
	if worker.SpaceID != "" {
		data.SpaceID = preserveConfiguredID(data.SpaceID, worker.SpaceID)
	} else {
		data.SpaceID = types.StringValue(spaceId)
	}
	data.Name = types.StringValue(worker.Name)
	data.IsDisabled = types.BoolValue(worker.IsDisabled)
	data.MachinePolicyID = preserveConfiguredID(data.MachinePolicyID, worker.MachinePolicyID)
	data.WorkerPoolIDs = preserveConfiguredIDs(ctx, data.WorkerPoolIDs, worker.WorkerPoolIDs)

	data.AccountId = preserveConfiguredID(data.AccountId, endpoint.AccountID)
	data.Host = types.StringValue(endpoint.Host)
	data.Port = types.Int64Value(int64(endpoint.Port))
	data.Fingerprint = types.StringValue(endpoint.Fingerprint)
	data.DotnetPlatform = types.StringValue(endpoint.DotNetCorePlatform)
	// Always write the proxy Octopus holds: keeping the previous value when
	// Octopus has none hid a proxy removed out of band.
	data.ProxyID = util.StringOrNull(endpoint.ProxyID)
	return nil
}

// preserveConfiguredID keeps the spelling already in state or the plan when it
// names the same ID as the one Octopus answered, and takes the answered ID
// otherwise (including when nothing was configured).
func preserveConfiguredID(configured types.String, answered string) types.String {
	if !configured.IsNull() && !configured.IsUnknown() && configured.ValueString() != "" && strings.EqualFold(configured.ValueString(), answered) {
		return configured
	}
	return types.StringValue(answered)
}

func preserveConfiguredIDs(ctx context.Context, configured types.Set, answered []string) types.Set {
	if !configured.IsNull() && !configured.IsUnknown() {
		var existing []string
		if diags := configured.ElementsAs(ctx, &existing, false); !diags.HasError() {
			kept := make([]string, 0, len(answered))
			for _, id := range answered {
				keptID := id
				for _, candidate := range existing {
					if strings.EqualFold(candidate, id) {
						keptID = candidate
						break
					}
				}
				kept = append(kept, keptID)
			}
			if set, diags := types.SetValueFrom(ctx, types.StringType, kept); !diags.HasError() {
				return set
			}
		}
	}
	set, _ := types.SetValueFrom(ctx, types.StringType, answered)
	return set
}

func (*sshConnectionWorkerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
