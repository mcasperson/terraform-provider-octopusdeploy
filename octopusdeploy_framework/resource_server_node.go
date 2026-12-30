package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type serverNode struct {
	ID                  string `json:"Id,omitempty"`
	Name                string `json:"Name,omitempty"`
	MaxConcurrentTasks  int64  `json:"MaxConcurrentTasks"`
	IsInMaintenanceMode bool   `json:"IsInMaintenanceMode"`
}

// serverNodeModify is the PUT body. Octopus leaves a null property unchanged
// and ignores the name.
type serverNodeModify struct {
	ID                  string `json:"Id"`
	MaxConcurrentTasks  *int64 `json:"MaxConcurrentTasks"`
	IsInMaintenanceMode *bool  `json:"IsInMaintenanceMode"`
}

type serverNodeResourceModel struct {
	ID                  types.String `tfsdk:"id"`
	Name                types.String `tfsdk:"name"`
	MaxConcurrentTasks  types.Int64  `tfsdk:"max_concurrent_tasks"`
	IsInMaintenanceMode types.Bool   `tfsdk:"is_in_maintenance_mode"`
}

type serverNodeResource struct {
	*Config
}

var _ resource.ResourceWithImportState = &serverNodeResource{}

func NewServerNodeResource() resource.Resource {
	return &serverNodeResource{}
}

func (r *serverNodeResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ServerNodeResourceName)
}

func (r *serverNodeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.ServerNodeResourceSchema()
}

func (r *serverNodeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState accepts either the node ID or the node name.
func (r *serverNodeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	node, err := findServerNode(r.Client, req.ID)
	if err != nil {
		resp.Diagnostics.AddError("unable to import server node", err.Error())
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), resource.ImportStateRequest{ID: node.ID}, resp)
}

func (r *serverNodeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan serverNodeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	util.Create(ctx, "server node", plan.Name.ValueString())

	node, err := findServerNode(r.Client, plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to adopt server node", err.Error())
		return
	}

	written, err := modifyServerNode(r.Client, node.ID, plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to update server node", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, flattenServerNode(written))...)
}

func (r *serverNodeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state serverNodeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	node, err := getServerNode(r.Client, state.ID.ValueString())
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("unable to read server node", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, flattenServerNode(node))...)
}

func (r *serverNodeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state serverNodeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	util.Update(ctx, "server node", plan.Name.ValueString())

	written, err := modifyServerNode(r.Client, state.ID.ValueString(), plan)
	if err != nil {
		resp.Diagnostics.AddError("unable to update server node", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, flattenServerNode(written))...)
}

// Delete only forgets the node. Deleting the registration of a running node
// would not stop it (it registers itself again), and it is not something a
// configuration change should do.
func (r *serverNodeResource) Delete(ctx context.Context, req resource.DeleteRequest, _ *resource.DeleteResponse) {
	util.Delete(ctx, "server node")
}

func getServerNode(client newclient.Client, id string) (*serverNode, error) {
	return newclient.Get[serverNode](client.HttpSession(), "/api/octopusservernodes/"+url.PathEscape(id))
}

func listServerNodes(client newclient.Client, ids []string, partialName string) ([]serverNode, error) {
	query := url.Values{}
	query.Set("take", "2147483647")
	if len(ids) > 0 {
		query.Set("ids", strings.Join(ids, ","))
	}
	page, err := newclient.Get[struct {
		Items []serverNode `json:"Items"`
	}](client.HttpSession(), "/api/octopusservernodes?"+query.Encode())
	if err != nil {
		return nil, err
	}
	if partialName == "" {
		return page.Items, nil
	}
	// Octopus filters by partialName but then fails to build the page links
	// ("Parameter count mismatch."), so the name is matched here instead, the
	// same way the server would: case-insensitively, anywhere in the name.
	matched := make([]serverNode, 0, len(page.Items))
	for _, node := range page.Items {
		if strings.Contains(strings.ToLower(node.Name), strings.ToLower(partialName)) {
			matched = append(matched, node)
		}
	}
	return matched, nil
}

// findServerNode finds a node by its exact name or ID.
func findServerNode(client newclient.Client, nameOrID string) (*serverNode, error) {
	nodes, err := listServerNodes(client, nil, "")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(nodes))
	for i := range nodes {
		// Octopus answers GET /octopusservernodes/{id} case-insensitively,
		// and the list filter is case-insensitive too.
		if strings.EqualFold(nodes[i].Name, nameOrID) || strings.EqualFold(nodes[i].ID, nameOrID) {
			return &nodes[i], nil
		}
		names = append(names, nodes[i].Name)
	}
	return nil, fmt.Errorf("no Octopus Server node named %q is registered; the registered nodes are %s", nameOrID, strings.Join(names, ", "))
}

func modifyServerNode(client newclient.Client, id string, plan serverNodeResourceModel) (*serverNode, error) {
	body := serverNodeModify{ID: id}
	if !plan.MaxConcurrentTasks.IsNull() && !plan.MaxConcurrentTasks.IsUnknown() {
		value := plan.MaxConcurrentTasks.ValueInt64()
		body.MaxConcurrentTasks = &value
	}
	if !plan.IsInMaintenanceMode.IsNull() && !plan.IsInMaintenanceMode.IsUnknown() {
		value := plan.IsInMaintenanceMode.ValueBool()
		body.IsInMaintenanceMode = &value
	}
	if _, err := newclient.Put[serverNode](client.HttpSession(), "/api/octopusservernodes/"+url.PathEscape(id), body); err != nil {
		return nil, err
	}
	return getServerNode(client, id)
}

func flattenServerNode(node *serverNode) serverNodeResourceModel {
	return serverNodeResourceModel{
		ID:                  types.StringValue(node.ID),
		Name:                types.StringValue(node.Name),
		MaxConcurrentTasks:  types.Int64Value(node.MaxConcurrentTasks),
		IsInMaintenanceMode: types.BoolValue(node.IsInMaintenanceMode),
	}
}
