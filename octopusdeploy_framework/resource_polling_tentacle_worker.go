package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type pollingTentacleWorkerResource struct {
	*Config
}

func NewPollingTentacleWorkerResource() resource.Resource {
	return &pollingTentacleWorkerResource{}
}

var _ resource.ResourceWithImportState = &pollingTentacleWorkerResource{}

func (r *pollingTentacleWorkerResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PollingTentacleWorkerResourceName)
}

func (r *pollingTentacleWorkerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PollingTentacleWorkerSchema{}.GetResourceSchema()
}

func (r *pollingTentacleWorkerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *pollingTentacleWorkerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.PollingTentacleWorkerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	worker, diags := expandPollingTentacleWorker(ctx, data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating polling tentacle worker: %s", data.Name.ValueString()))

	createdWorker, err := workers.Add(r.Config.Client, worker)
	if err != nil {
		resp.Diagnostics.AddError("unable to create polling tentacle worker", err.Error())
		return
	}

	resp.Diagnostics.Append(flattenPollingTentacleWorker(ctx, data, data.SpaceID.ValueString(), createdWorker)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("polling tentacle worker created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *pollingTentacleWorkerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.PollingTentacleWorkerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading polling tentacle worker (%s)", data.ID))

	worker, err := workers.GetByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "polling tentacle worker"); err != nil {
			resp.Diagnostics.AddError("unable to load polling tentacle worker", err.Error())
		}
		return
	}

	resp.Diagnostics.Append(flattenPollingTentacleWorker(ctx, data, data.SpaceID.ValueString(), worker)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("polling tentacle worker read (%s)", worker.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *pollingTentacleWorkerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.PollingTentacleWorkerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	worker, diags := expandPollingTentacleWorker(ctx, data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	worker.ID = state.ID.ValueString()

	tflog.Info(ctx, fmt.Sprintf("updating polling tentacle worker (%s)", worker.ID))

	updatedWorker, err := workers.Update(r.Config.Client, worker)
	if err != nil {
		if errors.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("unable to update polling tentacle worker", err.Error())
		return
	}

	resp.Diagnostics.Append(flattenPollingTentacleWorker(ctx, data, state.SpaceID.ValueString(), updatedWorker)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("polling tentacle worker updated (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *pollingTentacleWorkerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.PollingTentacleWorkerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := workers.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete polling tentacle worker", err.Error())
		return
	}
}

var pollingTentacleWorkerIDPattern = regexp.MustCompile(`^Workers-\d+$`)

func (*pollingTentacleWorkerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !pollingTentacleWorkerIDPattern.MatchString(req.ID) {
		resp.Diagnostics.AddError("invalid polling tentacle worker ID", fmt.Sprintf("import ID %q is not a worker ID such as Workers-1", req.ID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func expandPollingTentacleWorker(ctx context.Context, data *schemas.PollingTentacleWorkerResourceModel) (*machines.Worker, diag.Diagnostics) {
	var diags diag.Diagnostics

	uri, err := url.Parse(strings.TrimSpace(data.Uri.ValueString()))
	if err != nil {
		diags.AddAttributeError(path.Root("uri"), "invalid polling tentacle URI", err.Error())
		return nil, diags
	}

	endpoint := machines.NewPollingTentacleEndpoint(uri, strings.TrimSpace(data.Thumbprint.ValueString()))

	worker := machines.NewWorker(data.Name.ValueString(), endpoint)
	worker.SpaceID = data.SpaceID.ValueString()
	worker.IsDisabled = data.IsDisabled.ValueBool()
	worker.MachinePolicyID = data.MachinePolicyID.ValueString()

	if !data.WorkerPoolIDs.IsNull() && !data.WorkerPoolIDs.IsUnknown() {
		var workerPools []string
		diags.Append(data.WorkerPoolIDs.ElementsAs(ctx, &workerPools, false)...)
		worker.WorkerPoolIDs = workerPools
	}

	return worker, diags
}

// flattenPollingTentacleWorker copies a worker answered by Octopus into the model. Octopus stores the subscription
// URI as a .NET Uri (PollingTentacleEndpointMapper: new Uri(source.Uri.Trim()), answered with Uri.ToString()), which
// lowercases the scheme and host and appends a trailing slash, and it trims the thumbprint. A configured value that
// only differs from the answer in those ways is kept as written, so a plan never shows a diff Octopus introduced.
func flattenPollingTentacleWorker(ctx context.Context, data *schemas.PollingTentacleWorkerResourceModel, spaceID string, worker *machines.Worker) diag.Diagnostics {
	var diags diag.Diagnostics

	endpoint, err := internal.AsEndpoint[*machines.PollingTentacleEndpoint](worker.GetID(), worker.Endpoint)
	if err != nil {
		diags.AddError("unable to load polling tentacle worker", err.Error())
		return diags
	}

	data.ID = types.StringValue(worker.GetID())
	if worker.SpaceID != "" {
		data.SpaceID = types.StringValue(worker.SpaceID)
	} else {
		data.SpaceID = types.StringValue(spaceID)
	}
	data.Name = types.StringValue(worker.Name)
	data.IsDisabled = types.BoolValue(worker.IsDisabled)
	data.MachinePolicyID = types.StringValue(worker.MachinePolicyID)

	workerPoolIDs, poolDiags := types.SetValueFrom(ctx, types.StringType, worker.WorkerPoolIDs)
	diags.Append(poolDiags...)
	data.WorkerPoolIDs = workerPoolIDs

	answeredUri := ""
	if endpoint.URI != nil {
		answeredUri = endpoint.URI.String()
	}
	if !pollingTentacleUrisEquivalent(data.Uri.ValueString(), answeredUri) {
		data.Uri = types.StringValue(answeredUri)
	}

	if strings.TrimSpace(data.Thumbprint.ValueString()) != endpoint.Thumbprint {
		data.Thumbprint = types.StringValue(endpoint.Thumbprint)
	}

	return diags
}

// pollingTentacleUrisEquivalent reports whether a configured URI and the one Octopus answered name the same
// subscription, ignoring surrounding whitespace, the case of the scheme and host, and a trailing slash.
func pollingTentacleUrisEquivalent(configured string, answered string) bool {
	normalise := func(value string) string {
		value = strings.TrimSpace(value)
		if parsed, err := url.Parse(value); err == nil && parsed.Host != "" {
			parsed.Scheme = strings.ToLower(parsed.Scheme)
			parsed.Host = strings.ToLower(parsed.Host)
			value = parsed.String()
		}
		return strings.TrimSuffix(value, "/")
	}

	if strings.TrimSpace(configured) == "" {
		return answered == ""
	}
	return normalise(configured) == normalise(answered)
}
