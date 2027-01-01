package schemas

import (
	"context"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/tenants"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// tenantTextValidator refuses blank or whitespace-padded text: Octopus trims
// tenant names and refuses padded tag lookups, so a padded value would not
// round-trip through state.
type tenantTextValidator struct{ label string }

func (v tenantTextValidator) Description(context.Context) string {
	return "must not be blank and must not start or end with whitespace"
}

func (v tenantTextValidator) MarkdownDescription(context.Context) string {
	return v.Description(context.Background())
}

func (v tenantTextValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if strings.TrimSpace(value) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Attribute Value", "tenant "+v.label+" must not be blank.")
	} else if value != strings.TrimSpace(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Attribute Value", "tenant "+v.label+" must not start or end with whitespace; Octopus trims it.")
	}
}

type TenantModel struct {
	ClonedFromTenantId types.String `tfsdk:"cloned_from_tenant_id"`
	Description        types.String `tfsdk:"description"`
	IsDisabled         types.Bool   `tfsdk:"is_disabled"`
	Name               types.String `tfsdk:"name"`
	SpaceID            types.String `tfsdk:"space_id"`
	TenantTags         types.Set    `tfsdk:"tenant_tags"`

	ResourceModel
}

type TenantsModel struct {
	ClonedFromTenantId types.String `tfsdk:"cloned_from_tenant_id"`
	ID                 types.String `tfsdk:"id"`
	IDs                types.List   `tfsdk:"ids"`
	IsClone            types.Bool   `tfsdk:"is_clone"`
	IsDisabled         types.Bool   `tfsdk:"is_disabled"`
	Name               types.String `tfsdk:"name"`
	PartialName        types.String `tfsdk:"partial_name"`
	ProjectId          types.String `tfsdk:"project_id"`
	Skip               types.Int64  `tfsdk:"skip"`
	Tags               types.List   `tfsdk:"tags"`
	SpaceID            types.String `tfsdk:"space_id"`
	Tenants            types.List   `tfsdk:"tenants"`
	Take               types.Int64  `tfsdk:"take"`
}

type TenantSchema struct{}

var _ EntitySchema = TenantSchema{}

func TenantObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"cloned_from_tenant_id": types.StringType,
		"description":           types.StringType,
		"id":                    types.StringType,
		"is_disabled":           types.BoolType,
		"name":                  types.StringType,
		"space_id":              types.StringType,
		"tenant_tags":           types.SetType{ElemType: types.StringType},
	}
}

func FlattenTenant(tenant *tenants.Tenant) attr.Value {
	tenantTags := make([]attr.Value, len(tenant.TenantTags))
	for i, value := range tenant.TenantTags {
		tenantTags[i] = types.StringValue(value)
	}
	var tenantTagsSet, _ = types.SetValue(types.StringType, tenantTags)

	return util.ObjectValue(TenantObjectType(), map[string]attr.Value{
		"cloned_from_tenant_id": types.StringValue(tenant.ClonedFromTenantID),
		"description":           types.StringValue(tenant.Description),
		"id":                    types.StringValue(tenant.GetID()),
		"is_disabled":           types.BoolValue(tenant.IsDisabled),
		"name":                  types.StringValue(tenant.Name),
		"space_id":              types.StringValue(tenant.SpaceID),
		"tenant_tags":           tenantTagsSet,
	})
}

func (t TenantSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Provides information about existing tenants.",
		Attributes: map[string]datasourceSchema.Attribute{
			"cloned_from_tenant_id": datasourceSchema.StringAttribute{
				Description: "A filter to search for a cloned tenant by its ID.",
				Optional:    true,
			},
			"id":  GetIdDatasourceSchema(true),
			"ids": GetQueryIDsDatasourceSchema(),
			"is_clone": datasourceSchema.BoolAttribute{
				Description: "A filter to search for cloned resources.",
				Optional:    true,
			},
			"is_disabled": datasourceSchema.BoolAttribute{
				Description: "A filter to search by the disabled status of a resource.",
				Optional:    true,
			},
			"name": datasourceSchema.StringAttribute{
				Description: "A filter to search by name.",
				Optional:    true,
			},
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"project_id": datasourceSchema.StringAttribute{
				Description: "A filter to search by a project ID.",
				Optional:    true,
			},
			"skip":     GetQuerySkipDatasourceSchema(),
			"tags":     GetQueryDatasourceTags(),
			"space_id": GetSpaceIdDatasourceSchema("tenants", false),
			"take":     GetQueryTakeDatasourceSchema(),
			"tenants": datasourceSchema.ListNestedAttribute{
				Computed: true,
				Optional: false,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"cloned_from_tenant_id": datasourceSchema.StringAttribute{
							Description: "The ID of the tenant from which this tenant was cloned.",
							Computed:    true,
						},
						"description": GetDescriptionDatasourceSchema("tenants"),
						"id":          GetIdDatasourceSchema(true),
						"is_disabled": datasourceSchema.BoolAttribute{
							Description: "The disabled status of this tenant.",
							Computed:    true,
						},
						"name":     GetReadonlyNameDatasourceSchema(),
						"space_id": GetSpaceIdDatasourceSchema("tenant", true),
						"tenant_tags": datasourceSchema.SetAttribute{
							Computed:    true,
							Description: "A list of tenant tags associated with this resource.",
							ElementType: types.StringType,
						},
					},
				},
			},
		},
	}
}

func (t TenantSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages tenants in Octopus Deploy.",
		Attributes: map[string]resourceSchema.Attribute{
			"cloned_from_tenant_id": resourceSchema.StringAttribute{
				Description: "The ID of an existing tenant to clone this tenant from. Can only be set at creation time; changing it destroys and recreates this tenant.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"description": resourceSchema.StringAttribute{
				Description: "The description of this tenant.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Validators: []validator.String{
					// ModifyTenantCommandHandler verifies the description is
					// shorter than 10240 characters.
					stringvalidator.LengthAtMost(10239),
				},
			},
			"id": GetIdResourceSchema(),
			"is_disabled": resourceSchema.BoolAttribute{
				Description: "The disabled status of this tenant.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name of this resource.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					tenantTextValidator{label: "name"},
				},
			},
			"space_id": resourceSchema.StringAttribute{
				Description: "The space ID associated with this tenant.",
				Computed:    true,
				Optional:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
					// A tenant is addressed by (space, id); an in-place space
					// change would load it from the wrong space and fail.
					stringplanmodifier.RequiresReplace(),
				},
			},
			"tenant_tags": resourceSchema.SetAttribute{
				Description: "A list of tenant tags associated with this resource.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(tenantTextValidator{label: "tag"}),
				},
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseNonNullStateForUnknown(),
				},
			},
		},
	}
}
