package octopusdeploy_framework

import (
	"context"
	"errors"
	"fmt"
	internalErrors "github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"net/http"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tenants"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type tenantProjectResource struct {
	*Config
}

var _ resource.Resource = &tenantProjectResource{}
var _ resource.ResourceWithImportState = &tenantProjectResource{}
var _ resource.ResourceWithConfigure = &tenantProjectResource{}
var _ resource.ResourceWithConfigValidators = &tenantProjectResource{}
var _ resource.ResourceWithModifyPlan = &tenantProjectResource{}

func (t *tenantProjectResource) ConfigValidators(ctx context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{TenantProjectValidator()}
}

func (t *tenantProjectResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		return
	}
	var plan, state schemas.TenantProjectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || plan.EnvironmentIDs.IsNull() || plan.EnvironmentIDs.IsUnknown() || state.EnvironmentIDs.IsNull() || state.EnvironmentIDs.IsUnknown() {
		return
	}
	planned := map[string]bool{}
	for _, e := range util.ExpandStringSet(plan.EnvironmentIDs) {
		planned[e] = true
	}
	for _, e := range util.ExpandStringSet(state.EnvironmentIDs) {
		if !planned[e] {
			// Octopus removes tenant variables scoped to an environment
			// when the environment is taken off the connection.
			resp.Diagnostics.AddWarning("Removing an environment deletes tenant variables", "Octopus deletes tenant variables scoped to an environment when it is removed from a tenant's connection to a project.")
			return
		}
	}
}

func NewTenantProjectResource() resource.Resource {
	return &tenantProjectResource{}
}

func (t *tenantProjectResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("tenant_project")
}

func (t *tenantProjectResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.TenantProjectsSchema{}.GetResourceSchema()
}

func (t *tenantProjectResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	t.Config = ResourceConfiguration(req, resp)
}

func (t *tenantProjectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var plan schemas.TenantProjectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceId := t.getSpaceId(plan)

	tflog.Info(ctx, fmt.Sprintf("connecting tenant (%s) to project (%s)", plan.TenantID, plan.ProjectID))

	tenant, err := tenants.GetByID(t.Client, spaceId, plan.TenantID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("cannot load tenant", err.Error())
		return
	}

	projectKey, connected := connectedProjectID(tenant, plan.ProjectID.ValueString())
	if connected {
		// A second resource for the same tenant and project would overwrite
		// the first one's environments, and destroying either would
		// disconnect both.
		resp.Diagnostics.AddError("Tenant already connected to project", fmt.Sprintf("Tenant %s is already connected to project %s; another resource manages this connection", plan.TenantID.ValueString(), plan.ProjectID.ValueString()))
		return
	}
	if tenant.ProjectEnvironments == nil {
		tenant.ProjectEnvironments = map[string][]string{}
	}
	tenant.ProjectEnvironments[projectKey] = expandTenantProjectEnvironmentIDs(plan.EnvironmentIDs)

	updated, err := tenants.Update(t.Client, tenant)
	if err != nil {
		resp.Diagnostics.AddError("cannot update tenant environment", err.Error())
		return
	}

	// Flatten from what Octopus stored, not from the request: it may
	// normalise the spelling or drop entries.
	updatedKey, _ := connectedProjectID(updated, plan.ProjectID.ValueString())
	plan.ID = types.StringValue(util.BuildCompositeId(spaceId, plan.TenantID.ValueString(), plan.ProjectID.ValueString()))
	plan.SpaceID = types.StringValue(spaceId)
	plan.EnvironmentIDs = flattenTenantProjectEnvironmentIDs(updated.ProjectEnvironments[updatedKey], plan.EnvironmentIDs)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Info(ctx, fmt.Sprintf("tenant (%s) connected to project (%#v)", plan.TenantID.ValueString(), plan.ProjectID.ValueString()))
}

func (t *tenantProjectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data schemas.TenantProjectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bits, err := util.SplitCompositeId(data.ID.ValueString(), tenantProjectIDParts...)
	if err != nil {
		resp.Diagnostics.AddError("unable to load tenant project", err.Error())
		return
	}
	spaceID := bits[0]
	tenantID := bits[1]
	projectID := bits[2]

	tenant, err := tenants.GetByID(t.Client, spaceID, tenantID)
	if err != nil {
		if err := internalErrors.ProcessApiErrorV2(ctx, resp, data, err, "tenant"); err != nil {
			resp.Diagnostics.AddError("unable to load tenant", err.Error())
		}
		return
	}

	projectKey, connected := connectedProjectID(tenant, projectID)
	if !connected {
		tflog.Info(ctx, fmt.Sprintf("tenant (%s) is no longer connected to project (%s); deleting from state", tenantID, projectID))
		resp.State.RemoveResource(ctx)
		return
	}

	// The tenant and project are the two halves of the composite ID. An import only knows the ID, so both must be written
	// back or the plan replaces the resource. It can name them in another case, so take them as Octopus spells them.
	if data.TenantID.IsNull() {
		spaceID, tenantID, projectID = tenant.SpaceID, tenant.ID, projectKey
		data.ID = types.StringValue(util.BuildCompositeId(spaceID, tenantID, projectID))
	}
	data.TenantID = types.StringValue(tenantID)
	data.ProjectID = types.StringValue(projectID)
	data.EnvironmentIDs = flattenTenantProjectEnvironmentIDs(tenant.ProjectEnvironments[projectKey], data.EnvironmentIDs)
	data.SpaceID = types.StringValue(spaceID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (t *tenantProjectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	// read plan and state
	var plan, state schemas.TenantProjectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceId := t.getSpaceId(plan)

	tenant, err := tenants.GetByID(t.Client, spaceId, plan.TenantID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("cannot load tenant", err.Error())
		return
	}

	projectKey, _ := connectedProjectID(tenant, plan.ProjectID.ValueString())
	if tenant.ProjectEnvironments == nil {
		tenant.ProjectEnvironments = map[string][]string{}
	}
	tenant.ProjectEnvironments[projectKey] = expandTenantProjectEnvironmentIDs(plan.EnvironmentIDs)

	updated, err := tenants.Update(t.Client, tenant)
	if err != nil {
		resp.Diagnostics.AddError("cannot update tenant environment", err.Error())
		return
	}

	updatedKey, _ := connectedProjectID(updated, plan.ProjectID.ValueString())
	plan.ID = types.StringValue(util.BuildCompositeId(spaceId, plan.TenantID.ValueString(), plan.ProjectID.ValueString()))
	plan.SpaceID = types.StringValue(spaceId)
	plan.EnvironmentIDs = flattenTenantProjectEnvironmentIDs(updated.ProjectEnvironments[updatedKey], plan.EnvironmentIDs)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Info(ctx, fmt.Sprintf("updated tenant (%s) connection to project (%#v)", plan.TenantID.ValueString(), plan.ProjectID.ValueString()))
}

var tenantProjectIDParts = []string{"SpaceID", "TenantID", "ProjectID"}

// connectedProjectID finds the project among those the tenant is connected to, and answers its ID as Octopus spells it.
// Octopus accepts an ID in any case. A project that is not connected keeps the given spelling.
func connectedProjectID(tenant *tenants.Tenant, projectID string) (string, bool) {
	for connected := range tenant.ProjectEnvironments {
		if strings.EqualFold(connected, projectID) {
			return connected, true
		}
	}
	return projectID, false
}

func (t *tenantProjectResource) getSpaceId(plan schemas.TenantProjectResourceModel) string {
	spaceId := plan.SpaceID.ValueString()
	if spaceId == "" {
		spaceId = t.Client.GetSpaceID()
	}
	return spaceId
}

// expandTenantProjectEnvironmentIDs flattens the configured set into the list of
// IDs the tenant endpoint expects. An unset attribute clears the project's
// environments rather than leaving them untouched.
func expandTenantProjectEnvironmentIDs(environmentIDs types.Set) []string {
	if environmentIDs.IsNull() || environmentIDs.IsUnknown() {
		return []string{}
	}

	if values := util.ExpandStringSet(environmentIDs); values != nil {
		return values
	}

	return []string{}
}

// flattenTenantProjectEnvironmentIDs answers with the environments Octopus holds
// for the project. Octopus keeps them in a relational collection and answers them
// in an order of its own, which is why the attribute is a set; the value stays
// null only when the author left the attribute out.
func flattenTenantProjectEnvironmentIDs(environmentIDs []string, prior types.Set) types.Set {
	if len(environmentIDs) == 0 && prior.IsNull() {
		return types.SetNull(types.StringType)
	}

	elements := make([]attr.Value, 0, len(environmentIDs))
	for _, environmentID := range environmentIDs {
		elements = append(elements, types.StringValue(environmentID))
	}

	return types.SetValueMust(types.StringType, elements)
}

func (t *tenantProjectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()
	var data schemas.TenantProjectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("removing tenant (%s) from project (%s)", data.TenantID.ValueString(), data.ProjectID.ValueString()))

	// Take the space from the composite ID, as Read does; falling back to
	// the client's default space would load the wrong tenant when the
	// connection lives in another space.
	spaceId := t.getSpaceId(data)
	if bits, err := util.SplitCompositeId(data.ID.ValueString(), tenantProjectIDParts...); err == nil {
		spaceId = bits[0]
	}

	tenant, err := tenants.GetByID(t.Client, spaceId, data.TenantID.ValueString())
	if err != nil {
		var apiError *core.APIError
		if errors.As(err, &apiError) && apiError.StatusCode == http.StatusNotFound {
			tflog.Info(ctx, fmt.Sprintf("tenant (%s) no longer exists", data.TenantID.ValueString()))
			return
		}
		resp.Diagnostics.AddError("cannot load tenant", err.Error())
		return
	}

	projectKey, connected := connectedProjectID(tenant, data.ProjectID.ValueString())
	if !connected {
		return
	}
	// Octopus deletes the tenant's variables for this project when the
	// connection is removed.
	resp.Diagnostics.AddWarning("Disconnecting tenant from project deletes its variables", fmt.Sprintf("Removing the connection between tenant %s and project %s also deletes the tenant variables for that project in Octopus.", data.TenantID.ValueString(), data.ProjectID.ValueString()))
	delete(tenant.ProjectEnvironments, projectKey)
	_, err = tenants.Update(t.Client, tenant)
	if err != nil {
		resp.Diagnostics.AddError("cannot remove tenant environment", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("tenant (%s) disconnected from project (%s)", data.TenantID.ValueString(), data.ProjectID.ValueString()))
}

func (t *tenantProjectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if _, err := util.SplitCompositeId(req.ID, tenantProjectIDParts...); err != nil {
		resp.Diagnostics.AddError("Incorrect import identifier", err.Error()+" (e.g. Spaces-1:Tenants-1:Projects-1)")
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
