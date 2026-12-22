package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type ExternalFeedCreateReleaseTriggerSchema struct{}

var _ EntitySchema = ExternalFeedCreateReleaseTriggerSchema{}

const ExternalFeedCreateReleaseTriggersDataSourceName = "external_feed_create_release_triggers"

type ExternalFeedCreateReleaseTriggersDataSourceModel struct {
	ID           types.String `tfsdk:"id"`
	IDs          types.List   `tfsdk:"ids"`
	Name         types.String `tfsdk:"name"`
	PartialName  types.String `tfsdk:"partial_name"`
	ProjectID    types.String `tfsdk:"project_id"`
	Skip         types.Int64  `tfsdk:"skip"`
	SpaceID      types.String `tfsdk:"space_id"`
	Take         types.Int64  `tfsdk:"take"`
	FeedTriggers types.List   `tfsdk:"external_feed_create_release_triggers"`
}

// GetResourceSchema is empty because external feed create release triggers are
// managed by the octopusdeploy_external_feed_create_release_trigger resource of
// the legacy provider; only the read side is offered here.
func (e ExternalFeedCreateReleaseTriggerSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{}
}

func (e ExternalFeedCreateReleaseTriggerSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "This data source reads the external feed create release triggers of a project.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":           GetIdDatasourceSchema(true),
			"ids":          GetQueryIDsDatasourceSchema(),
			"name":         GetQueryNameDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"project_id": datasourceSchema.StringAttribute{
				Description: "The ID of the project whose external feed create release triggers are read. These triggers are attached to a project, so this is required.",
				Required:    true,
			},
			"skip":     GetQuerySkipDatasourceSchema(),
			"space_id": GetSpaceIdDatasourceSchema("external feed create release trigger", false),
			"take":     GetQueryTakeDatasourceSchema(),
			"external_feed_create_release_triggers": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about the external feed create release triggers of the project.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":          GetIdDatasourceSchema(true),
						"name":        GetReadonlyNameDatasourceSchema(),
						"description": GetReadonlyDescriptionDatasourceSchema("external feed create release trigger"),
						"space_id":    GetSpaceIdDatasourceSchema("external feed create release trigger", true),
						"project_id": datasourceSchema.StringAttribute{
							Description: "The ID of the project the trigger is attached to.",
							Computed:    true,
						},
						"is_disabled": datasourceSchema.BoolAttribute{
							Description: "Indicates that the trigger is disabled and will not run.",
							Computed:    true,
						},
						"channel_id": datasourceSchema.StringAttribute{
							Description: "The ID of the channel in which the release is created when the trigger fires.",
							Computed:    true,
						},
						"package": datasourceSchema.ListNestedAttribute{
							Description: "The referenced packages whose new versions start the trigger.",
							Computed:    true,
							NestedObject: datasourceSchema.NestedAttributeObject{
								Attributes: map[string]datasourceSchema.Attribute{
									"deployment_action_slug": datasourceSchema.StringAttribute{
										Description: "The deployment action that acquires the package.",
										Computed:    true,
									},
									"package_reference": datasourceSchema.StringAttribute{
										Description: "The reference of the package watched by the trigger.",
										Computed:    true,
									},
								},
							},
						},
						"primary_package": datasourceSchema.ListNestedAttribute{
							Description: "The deployment actions whose primary package's new versions start the trigger.",
							Computed:    true,
							NestedObject: datasourceSchema.NestedAttributeObject{
								Attributes: map[string]datasourceSchema.Attribute{
									"deployment_action_slug": datasourceSchema.StringAttribute{
										Description: "The deployment action whose primary package is watched.",
										Computed:    true,
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

// ExternalFeedCreateReleaseTriggerObjectType is the attribute type of a single
// element of the external_feed_create_release_triggers list.
func ExternalFeedCreateReleaseTriggerObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":              types.StringType,
		"name":            types.StringType,
		"description":     types.StringType,
		"space_id":        types.StringType,
		"project_id":      types.StringType,
		"is_disabled":     types.BoolType,
		"channel_id":      types.StringType,
		"package":         types.ListType{ElemType: types.ObjectType{AttrTypes: ExternalFeedPackageObjectType()}},
		"primary_package": types.ListType{ElemType: types.ObjectType{AttrTypes: ExternalFeedPrimaryPackageObjectType()}},
	}
}

// ExternalFeedPackageObjectType is the attribute type of one referenced package
// of an external feed create release trigger.
func ExternalFeedPackageObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"deployment_action_slug": types.StringType,
		"package_reference":      types.StringType,
	}
}

// ExternalFeedPrimaryPackageObjectType is the attribute type of one deployment
// action whose primary package starts an external feed create release trigger.
// It carries no package reference because the primary package is not referenced
// by name.
func ExternalFeedPrimaryPackageObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"deployment_action_slug": types.StringType,
	}
}
