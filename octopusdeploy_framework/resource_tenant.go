package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tagsets"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tenants"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const tenantCloneTemplate = "/api/{spaceId}/tenants{?clone}"

type tenantTypeResource struct {
	*Config
}

func NewTenantResource() resource.Resource {
	return &tenantTypeResource{}
}

var _ resource.ResourceWithImportState = &tenantTypeResource{}

func (r *tenantTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("tenant")
}

func (r *tenantTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.TenantSchema{}.GetResourceSchema()
}

func (r *tenantTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *tenantTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var data *schemas.TenantModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tenant, err := mapStateToTenant(ctx, data)
	if err != nil {
		resp.Diagnostics.AddError("unable to map to tenant", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating Tenant: %s", tenant.Name))

	var createdTenant *tenants.Tenant
	if data.ClonedFromTenantId.ValueString() != "" {
		createdTenant, err = r.cloneTenant(ctx, resp, data, tenant)
	} else {
		createdTenant, err = tenants.Add(r.Config.Client, tenant)
	}
	if err != nil {
		resp.Diagnostics.AddError("unable to create tenant", err.Error())
		return
	}

	mapTenantToState(ctx, r.Config.Client, data, createdTenant)

	tflog.Info(ctx, fmt.Sprintf("Tenant created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// cloneTenant clones an existing tenant, then applies the configured values the clone endpoint does not accept.
func (r *tenantTypeResource) cloneTenant(ctx context.Context, resp *resource.CreateResponse, data *schemas.TenantModel, tenant *tenants.Tenant) (*tenants.Tenant, error) {
	sourceID := data.ClonedFromTenantId.ValueString()
	tflog.Info(ctx, fmt.Sprintf("cloning Tenant from (%s)", sourceID))

	// The Clone function of the client only works in the space of the provider
	spaceID := tenant.SpaceID
	if spaceID == "" {
		spaceID = r.Config.Client.GetSpaceID()
	}
	clonePath, err := r.Config.Client.URITemplateCache().Expand(tenantCloneTemplate, map[string]any{"spaceId": spaceID, "clone": sourceID})
	if err != nil {
		return nil, err
	}

	clonedTenant, err := newclient.Post[tenants.Tenant](r.Config.Client.HttpSession(), clonePath, tenants.TenantCloneRequest{
		Name:        tenant.Name,
		Description: tenant.Description,
	})
	if err != nil {
		return nil, err
	}

	recordCreatedEntity(ctx, resp, clonedTenant.GetID(), clonedTenant.SpaceID)

	tenant.ID = clonedTenant.GetID()
	tenant.SpaceID = clonedTenant.SpaceID
	tenant.ProjectEnvironments = clonedTenant.ProjectEnvironments
	if data.TenantTags.IsUnknown() {
		tenant.TenantTags = clonedTenant.TenantTags
	}
	if data.IsDisabled.IsUnknown() {
		tenant.IsDisabled = clonedTenant.IsDisabled
	}

	return tenants.Update(r.Config.Client, tenant)
}

func (r *tenantTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.TenantModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading Tenant (%s)", data.ID))

	client := r.Config.Client
	tenant, err := tenants.GetByID(client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "tenant"); err != nil {
			resp.Diagnostics.AddError("unable to load tenant", err.Error())
		}
		return
	}

	mapTenantToState(ctx, r.Config.Client, data, tenant)

	tflog.Info(ctx, fmt.Sprintf("Tenant read (%s)", tenant.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *tenantTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var data, state *schemas.TenantModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating tenant '%s'", data.ID.ValueString()))

	tenantFromApi, err := tenants.GetByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load tenant", err.Error())
		return
	}

	tenant, err := mapStateToTenant(ctx, data)
	if err != nil {
		resp.Diagnostics.AddError("unable to map to tenant", err.Error())
		return
	}
	tenant.ID = state.ID.ValueString()

	tflog.Info(ctx, fmt.Sprintf("updating Tenant (%s)", data.ID))

	tenant.ProjectEnvironments = tenantFromApi.ProjectEnvironments
	updatedTenant, err := tenants.Update(r.Config.Client, tenant)
	if err != nil {
		resp.Diagnostics.AddError("unable to update tenant", err.Error())
		return
	}

	mapTenantToState(ctx, r.Config.Client, data, updatedTenant)

	tflog.Info(ctx, fmt.Sprintf("Tenant updated (%s)", data.ID))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *tenantTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var data schemas.TenantModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := errors.RetryDelete(ctx, "deleting tenant "+data.ID.ValueString(), func() error {
		return tenants.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
	})
	if err != nil {
		resp.Diagnostics.AddError("unable to delete tenant", err.Error())
		return
	}
}

func mapStateToTenant(ctx context.Context, data *schemas.TenantModel) (*tenants.Tenant, error) {
	tenant := tenants.NewTenant(data.Name.ValueString())
	tenant.ID = data.ID.ValueString()
	tenant.ClonedFromTenantID = data.ClonedFromTenantId.ValueString()
	tenant.Description = data.Description.ValueString()
	tenant.IsDisabled = data.IsDisabled.ValueBool()
	tenant.SpaceID = data.SpaceID.ValueString()

	convertedTenantTags, diags := util.SetToStringArray(ctx, data.TenantTags)
	if diags.HasError() {
		tflog.Error(ctx, fmt.Sprintf("Error converting tenant tags: %v\n", diags))
	}

	tenant.TenantTags = convertedTenantTags

	return tenant, nil
}

func mapTenantToState(ctx context.Context, client newclient.Client, data *schemas.TenantModel, tenant *tenants.Tenant) {
	data.ID = types.StringValue(tenant.ID)
	data.ClonedFromTenantId = types.StringValue(tenant.ClonedFromTenantID)
	data.Description = types.StringValue(tenant.Description)
	data.IsDisabled = types.BoolValue(tenant.IsDisabled)
	data.SpaceID = types.StringValue(tenant.SpaceID)
	data.Name = types.StringValue(tenant.Name)
	// Octopus answers tenant tags in canonical "TagSet/Name" form, but a
	// configuration may name the same tag by its "TagSets-N/Tags-M" ID.
	// Keep the spelling already in state/plan when it denotes the same
	// tags, or every apply reports an inconsistent result.
	data.TenantTags = keepTenantTagSpelling(ctx, client, data, tenant)
}

// keepTenantTagSpelling returns the incoming tenant_tags when it denotes the
// same tags as the API answer, resolved through the space's tag sets.
func keepTenantTagSpelling(ctx context.Context, client newclient.Client, data *schemas.TenantModel, tenant *tenants.Tenant) types.Set {
	if data.TenantTags.IsNull() || data.TenantTags.IsUnknown() || len(tenant.TenantTags) == 0 {
		if len(tenant.TenantTags) == 0 && !data.TenantTags.IsNull() && !data.TenantTags.IsUnknown() && len(data.TenantTags.Elements()) == 0 {
			return data.TenantTags
		}
		return basetypes.SetValue(util.FlattenStringList(tenant.TenantTags))
	}
	spaceID := tenant.SpaceID
	if spaceID == "" {
		spaceID = data.SpaceID.ValueString()
	}
	sets, err := tagsets.GetAll(client, spaceID)
	if err != nil {
		return basetypes.SetValue(util.FlattenStringList(tenant.TenantTags))
	}
	canonical := map[string]string{}
	for _, set := range sets {
		for _, tag := range set.Tags {
			if tag.CanonicalTagName == "" {
				continue
			}
			canonical[strings.ToLower(tag.ID)] = tag.CanonicalTagName
			canonical[tag.CanonicalTagName] = tag.CanonicalTagName
		}
	}
	resolve := func(values []string) (map[string]bool, bool) {
		out := map[string]bool{}
		for _, value := range values {
			key, ok := canonical[strings.ToLower(value)]
			if !ok {
				key, ok = canonical[value]
			}
			if !ok {
				return nil, false
			}
			out[key] = true
		}
		return out, true
	}
	current, okCurrent := resolve(util.ExpandStringSet(data.TenantTags))
	answered, okAnswered := resolve(tenant.TenantTags)
	if okCurrent && okAnswered && len(current) == len(answered) {
		equal := true
		for key := range answered {
			equal = equal && current[key]
		}
		if equal {
			return data.TenantTags
		}
	}
	return basetypes.SetValue(util.FlattenStringList(tenant.TenantTags))
}

func (*tenantTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Accept "Spaces-N:Tenants-M" as well as a bare tenant ID, which is
	// resolved in the provider's space. Without the space, Read would
	// fall back to the provider space and fail for other spaces.
	id := req.ID
	if spaceID, entityID, hasSpace := strings.Cut(req.ID, ":"); hasSpace {
		if spaceID == "" || entityID == "" || strings.Contains(entityID, ":") {
			resp.Diagnostics.AddError("Incorrect Import Identifier",
				fmt.Sprintf("Expected import identifier with format: Tenants-1 or Spaces-1:Tenants-1. Got: %q", req.ID))
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), spaceID)...)
		id = entityID
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}
