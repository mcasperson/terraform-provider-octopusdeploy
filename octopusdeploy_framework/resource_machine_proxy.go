package octopusdeploy_framework

import (
	"context"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/proxies"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &machineProxyResource{}
	_ resource.ResourceWithImportState = &machineProxyResource{}
)

type machineProxyResource struct {
	*Config
}

func NewMachineProxyResource() resource.Resource {
	return &machineProxyResource{}
}

func (r *machineProxyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.MachineProxyResourceName)
}

func (r *machineProxyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.MachineProxySchema{}.GetResourceSchema()
}

func (r *machineProxyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *machineProxyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan schemas.MachineProxyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	machineProxy := mapMachineProxyModelToRequest(&plan)
	createdProxy, err := proxies.Add(r.Client, machineProxy)
	if err != nil {
		resp.Diagnostics.AddError("Error creating machine proxy", err.Error())
		return
	}

	proxyModel := mapMachineProxyRequestToModel(createdProxy, &plan)

	diags := resp.State.Set(ctx, proxyModel)
	resp.Diagnostics.Append(diags...)
}

func (r *machineProxyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.MachineProxyResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	machineProxy, err := proxies.GetByID(r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "machine proxy"); err != nil {
			resp.Diagnostics.AddError("Error reading machine proxy", err.Error())
		}
		return
	}

	proxyModel := mapMachineProxyRequestToModel(machineProxy, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, proxyModel)...)
}

func (r *machineProxyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.MachineProxyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	existingProxy, err := proxies.GetByID(r.Client, plan.SpaceID.ValueString(), plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error retrieving machine proxy", err.Error())
		return
	}

	updatedProxy := mapMachineProxyModelToRequest(&plan)
	updatedProxy.ID = existingProxy.ID
	updatedProxy.Links = existingProxy.Links
	if plan.Password.IsUnknown() {
		// Octopus never returns the stored password, and a value the plan cannot
		// know would be sent as {"HasValue": false}, which clears the stored
		// password; ask Octopus to keep what it holds instead.
		updatedProxy.Password = &core.SensitiveValue{HasValue: true}
	}

	updatedProxy, err = proxies.Update(r.Client, updatedProxy)
	if err != nil {
		resp.Diagnostics.AddError("Error updating machine proxy", err.Error())
		return
	}

	proxyModel := mapMachineProxyRequestToModel(updatedProxy, &plan)

	diags := resp.State.Set(ctx, proxyModel)
	resp.Diagnostics.Append(diags...)
}

func (r *machineProxyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state schemas.MachineProxyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Octopus answers a 404 for a proxy that is already gone; a destroy must
	// still succeed so an out-of-band deletion does not block `terraform destroy`.
	err := proxies.DeleteByID(r.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting machine proxy", err.Error())
		return
	}

	resp.State.RemoveResource(ctx)
}

// ImportState accepts either a proxy ID, imported into the space the provider is
// configured with, or a `<space-id>:<proxy-id>` pair for a proxy in another
// space. Octopus never returns the password, so an import reads every attribute
// except it; the next apply writes the configured password back.
func (r *machineProxyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if strings.Contains(req.ID, ":") {
		parts, err := util.SplitCompositeId(req.ID, "SpaceID", "MachineProxyID")
		if err != nil {
			resp.Diagnostics.AddError("Incorrect import identifier", err.Error()+" (e.g. Spaces-1:Proxys-1)")
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), parts[0])...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
		return
	}

	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func mapMachineProxyModelToRequest(model *schemas.MachineProxyResourceModel) *proxies.Proxy {
	password := core.NewSensitiveValue(model.Password.ValueString())
	proxy := proxies.NewProxy(model.Name.ValueString(), model.Host.ValueString(), model.Username.ValueString(), password)
	proxy.SpaceID = model.SpaceID.ValueString()
	portNumber := model.Port.ValueInt32()
	proxy.Port = int(portNumber)
	return proxy
}

func mapMachineProxyRequestToModel(proxy *proxies.Proxy, state *schemas.MachineProxyResourceModel) *schemas.MachineProxyResourceModel {
	password := state.Password.ValueString()
	if password != "" && (proxy.Password == nil || !proxy.Password.HasValue) {
		// Octopus no longer stores a password - it was cleared out of band, or a
		// whitespace username took the credentials with it - so the one in the
		// state is stale. Octopus answers only whether a password is held, never
		// its value; forget the stale one so the next plan writes it again.
		password = ""
	}

	proxyModel := &schemas.MachineProxyResourceModel{
		// Octopus answers the canonical casing of a space and proxy ID whatever
		// casing the request used, so writing that casing into the state while the
		// plan holds the configured one fails every apply with an inconsistent
		// result; keep the configured spelling when the two differ only in case.
		SpaceID:  keepIDCase(state.SpaceID, proxy.SpaceID),
		Name:     types.StringValue(proxy.Name),
		Host:     types.StringValue(proxy.Host),
		Username: types.StringValue(proxy.Username),
		Password: types.StringValue(password),
		Port:     types.Int32Value(int32(proxy.Port)),
	}
	proxyModel.ID = keepIDCase(state.ID, proxy.ID)

	return proxyModel
}
