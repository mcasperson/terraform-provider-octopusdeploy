package schemas

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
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

// DeploymentTargetTagMaxLength is the longest tag Octopus accepts, in UTF-16 units.
const DeploymentTargetTagMaxLength = 200

// DeploymentTargetTagProblem reports why the provider cannot manage a tag. Octopus stores a tag with a slash, and the tags
// "." and "..", but its read and delete routes take the tag as one part of the path and cannot reach them. An empty result
// means that there is no problem.
func DeploymentTargetTagProblem(tag string) string {
	switch {
	case strings.TrimSpace(tag) == "":
		return "it must not be blank"
	case len(utf16.Encode([]rune(tag))) > DeploymentTargetTagMaxLength:
		return fmt.Sprintf("it must not be longer than %d characters", DeploymentTargetTagMaxLength)
	case strings.Contains(tag, "/"):
		return "it cannot contain a forward slash, because Octopus could not read or delete the tag afterwards"
	case tag == "." || tag == "..":
		return "it cannot be `.` or `..`, because Octopus could not read or delete the tag afterwards"
	case strings.ContainsFunc(tag, func(r rune) bool { return unicode.IsControl(r) && r != '\t' }):
		return "it cannot contain a line break or another control character"
	}
	return ""
}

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
		Description: util.GetResourceSchemaDescription(DeploymentTargetTagResourceDescription) + " These tags have no effect on deployment targets, steps or deployments: Octopus keeps them in a separate list that nothing else reads. To define a tag that deployment targets can use, add an `octopusdeploy_tag` to the tag set `Default Target Tags`.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"space_id": resourceSchema.StringAttribute{
				Description:   "The ID of the space that holds the tag. Defaults to the space of the provider. Changing this replaces the tag.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{buildInformationTextValidator{"must be a space ID", spaceIDProblem}},
				PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
			},
			"tag": resourceSchema.StringAttribute{
				Description: "The tag to register in the space, with at most 200 characters. It cannot contain a forward slash or a line break, or be `.` or `..`. Octopus ignores the case and spaces at the end when it looks for a duplicate. Changing this replaces the tag.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					buildInformationTextValidator{"must be a tag that Octopus can store, read and delete", DeploymentTargetTagProblem},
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
				Description: "A filter to search by a list of deployment target IDs, returning only the tags those targets carry. Octopus no longer records which targets carry a tag, so this returns nothing.",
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
