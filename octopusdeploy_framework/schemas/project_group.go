package schemas

import (
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const projectGroupDescription = "project group"

type ProjectGroupSchema struct{}

var _ EntitySchema = ProjectGroupSchema{}

func (p ProjectGroupSchema) GetDatasourceSchema() datasourceSchema.Schema {
	description := "project group"
	return datasourceSchema.Schema{
		Attributes: map[string]datasourceSchema.Attribute{
			// request
			"space_id":     GetSpaceIdDatasourceSchema(description, false),
			"ids":          GetQueryIDsDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"skip":         GetQuerySkipDatasourceSchema(),
			"take":         GetQueryTakeDatasourceSchema(),

			// response
			"id": GetIdDatasourceSchema(true),
			"project_groups": datasourceSchema.ListNestedAttribute{
				Computed:    true,
				Description: "A list of project groups that match the filter(s).",
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":          GetIdDatasourceSchema(true),
						"space_id":    GetSpaceIdDatasourceSchema(description, true),
						"name":        GetReadonlyNameDatasourceSchema(),
						"slug":        GetSlugDatasourceSchema(projectGroupDescription, true),
						"description": GetDescriptionDatasourceSchema(projectGroupDescription),
					},
				},
			},
		},
	}
}

func (p ProjectGroupSchema) GetResourceSchema() resourceSchema.Schema {
	name := GetNameResourceSchema(true).(resourceSchema.StringAttribute)
	name.Validators = append(name.Validators, projectGroupNameValidator{})
	description := GetDescriptionResourceSchema(projectGroupDescription).(resourceSchema.StringAttribute)
	description.Validators = []validator.String{projectGroupDescriptionValidator{}}
	spaceID := GetSpaceIdResourceSchema(projectGroupDescription).(resourceSchema.StringAttribute)
	spaceID.Validators = []validator.String{projectGroupSpaceIDValidator{}}
	return resourceSchema.Schema{
		Attributes: map[string]resourceSchema.Attribute{
			"id":          GetIdResourceSchema(),
			"slug":        GetSlugResourceSchema(projectGroupDescription),
			"space_id":    spaceID,
			"name":        name,
			"description": description,
		},
	}
}

type ProjectGroupTypeResourceModel struct {
	Name        types.String `tfsdk:"name"`
	Slug        types.String `tfsdk:"slug"`
	SpaceID     types.String `tfsdk:"space_id"`
	Description types.String `tfsdk:"description"`

	ResourceModel
}
