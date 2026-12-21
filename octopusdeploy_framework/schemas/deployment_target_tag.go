package schemas

import (
	"regexp"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const DeploymentTargetTagResourceDescription = "deployment target tag"

const (
	DeploymentTargetTagResourceName   = "deployment_target_tag"
	DeploymentTargetTagDataSourceName = "deployment_target_tags"
)

// DeploymentTargetTagMaxLength is the longest tag Octopus accepts.
const DeploymentTargetTagMaxLength = 200

// deploymentTargetTagPattern rejects the forward slash. Octopus stores a tag
// containing one, but the read and delete routes address the tag as a single
// path segment and the server does not decode an escaped slash, so such a tag
// could be created but never refreshed or deleted.
var deploymentTargetTagPattern = regexp.MustCompile(`^[^/]+$`)

type DeploymentTargetTagResourceModel struct {
	SpaceID types.String `tfsdk:"space_id"`
	Tag     types.String `tfsdk:"tag"`

	ResourceModel
}

type DeploymentTargetTagsDataSourceModel struct {
	ID                   types.String `tfsdk:"id"`
	IDs                  types.List   `tfsdk:"ids"`
	MachineIDs           types.List   `tfsdk:"machine_ids"`
	Name                 types.String `tfsdk:"name"`
	PartialName          types.String `tfsdk:"partial_name"`
	Skip                 types.Int64  `tfsdk:"skip"`
	SpaceID              types.String `tfsdk:"space_id"`
	Take                 types.Int64  `tfsdk:"take"`
	DeploymentTargetTags types.List   `tfsdk:"deployment_target_tags"`
}

type DeploymentTargetTagSchema struct{}

var _ EntitySchema = DeploymentTargetTagSchema{}

func (d DeploymentTargetTagSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(DeploymentTargetTagResourceDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"space_id": resourceSchema.StringAttribute{
				Description: "The space ID associated with this " + DeploymentTargetTagResourceDescription + ".",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"tag": resourceSchema.StringAttribute{
				Description: "The tag to register in the space. Octopus compares tags case-insensitively, and a tag may not contain a forward slash. Every attribute of a tag is immutable, so changing it replaces the tag.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, DeploymentTargetTagMaxLength),
					stringvalidator.RegexMatches(deploymentTargetTagPattern, "cannot contain a forward slash"),
				},
			},
		},
	}
}

func (d DeploymentTargetTagSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(DeploymentTargetTagResourceDescription + "s"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id":           GetIdDatasourceSchema(true),
			"ids":          GetQueryIDsDatasourceSchema(),
			"name":         GetQueryNameDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"skip":         GetQuerySkipDatasourceSchema(),
			"space_id":     GetSpaceIdDatasourceSchema(DeploymentTargetTagResourceDescription, false),
			"take":         GetQueryTakeDatasourceSchema(),
			"machine_ids": datasourceSchema.ListAttribute{
				Description: "A filter to search by a list of deployment target IDs, returning only the tags those targets carry.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"deployment_target_tags": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about existing deployment target tags.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id": GetIdDatasourceSchema(true),
						"space_id": datasourceSchema.StringAttribute{
							Description: "The space ID associated with this " + DeploymentTargetTagResourceDescription + ".",
							Computed:    true,
						},
						"tag": datasourceSchema.StringAttribute{
							Description: "The tag itself, which is also its ID.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

// DeploymentTargetTagObjectType is the attribute type of a single element of
// the deployment_target_tags list exposed by the data source.
func DeploymentTargetTagObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":       types.StringType,
		"space_id": types.StringType,
		"tag":      types.StringType,
	}
}
