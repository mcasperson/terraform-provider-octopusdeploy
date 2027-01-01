package schemas

import (
	"regexp"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	ds "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	rs "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	CommunityStepTemplateResourceType          = "community step template"
	CommunityStepTemplateResourceDescription   = "community_step_template"
	CommunityStepTemplateDatasourceDescription = "community_step_template"
)

// CommunityStepTemplateTypeDataSourceModel represents the data source defined in the Terraform configuration.
type CommunityStepTemplateTypeDataSourceModel struct {
	ID      types.String `tfsdk:"id"`
	Website types.String `tfsdk:"website"`
	Name    types.String `tfsdk:"name"`
	Steps   types.List   `tfsdk:"steps"` // Steps used the type CommunityStepTemplateTypeObjectType()
}

// CommunityStepTemplateTypeObjectType returns the type mapping used to define the Steps attribute in the CommunityStepTemplateTypeDataSourceModel.
func CommunityStepTemplateTypeObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":          types.StringType,
		"author":      types.StringType,
		"type":        types.StringType,
		"name":        types.StringType,
		"description": types.StringType,
		"website":     types.StringType,
		"history_url": types.StringType,
		"version":     types.Int32Type,
		"parameters": types.ListType{
			ElemType: types.ObjectType{AttrTypes: ParametersObjectType()},
		},
		"properties": types.MapType{ElemType: types.StringType},
		"packages": types.ListType{
			ElemType: types.ObjectType{AttrTypes: PackagesObjectType()},
		},
	}
}

// ParametersObjectType returns the type mapping used to define the parameters attribute in the CommunityStepTemplateTypeObjectType function
func ParametersObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                      types.StringType,
		"default_value":           types.StringType,
		"display_settings":        types.MapType{ElemType: types.StringType},
		"default_sensitive_value": types.StringType,
		"help_text":               types.StringType,
		"label":                   types.StringType,
		"name":                    types.StringType,
	}
}

// PackagesObjectType returns the type mapping used to define the packages attribute in the CommunityStepTemplateTypeObjectType function
func PackagesObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"acquisition_location": types.StringType,
		"feed_id":              types.StringType,
		"id":                   types.StringType,
		"name":                 types.StringType,
		"package_id":           types.StringType,
		"version":              types.StringType,
		"properties": types.ObjectType{
			AttrTypes: map[string]attr.Type{
				"extract":                types.StringType,
				"package_parameter_name": types.StringType,
				"purpose":                types.StringType,
				"selection_mode":         types.StringType,
			},
		},
	}
}

// CommunityStepTemplateTypeResourceModel is the resource model for the community step template type. This only returned
// by the data source.
type CommunityStepTemplateTypeResourceModel struct {
	Type        types.String `tfsdk:"type"`
	Name        types.String `tfsdk:"name"`
	Author      types.String `tfsdk:"author"`
	Description types.String `tfsdk:"description"`
	Website     types.String `tfsdk:"website"`
	HistoryUrl  types.String `tfsdk:"history_url"`
	Version     types.Int32  `tfsdk:"version"`
	Packages    types.List   `tfsdk:"packages"`
	Parameters  types.List   `tfsdk:"parameters"`
	Properties  types.Map    `tfsdk:"properties"`

	ResourceModel
}

// StepTemplateFromCommunityStepTemplateTypeResourceModel represents a step template generated from a community step template.
// Notably, it does not include the git dependencies, as these are not exposed on community step templates.
type StepTemplateFromCommunityStepTemplateTypeResourceModel struct {
	ActionType                types.String `tfsdk:"action_type"`
	SpaceID                   types.String `tfsdk:"space_id"`
	CommunityActionTemplateId types.String `tfsdk:"community_action_template_id"`
	Name                      types.String `tfsdk:"name"`
	Description               types.String `tfsdk:"description"`
	Packages                  types.List   `tfsdk:"packages"`
	Parameters                types.List   `tfsdk:"parameters"`
	Properties                types.Map    `tfsdk:"properties"`
	Version                   types.Int32  `tfsdk:"version"`

	ResourceModel
}

type CommunityStepTemplateSchema struct{}

var _ EntitySchema = CommunityStepTemplateSchema{}

func (s CommunityStepTemplateSchema) GetDatasourceSchema() ds.Schema {
	return ds.Schema{
		Description: util.GetDataSourceDescription(CommunityStepTemplateDatasourceDescription),
		Attributes: map[string]ds.Attribute{
			"id": util.ResourceString().
				Description("Filter by the identifier Octopus gives this entry in its own copy of the library, for example `CommunityActionTemplates-12`. This is a filter only: the data source replaces it with an identifier for the result set, so read the entry's id from `steps[*].id`.").
				Optional().
				Build(),
			"name": util.ResourceString().
				Description("Filter by the exact name of the community step template. The name is matched character for character, so an entry whose name differs only in case or that only starts with this text is not returned.").
				Optional().
				Build(),
			"website": util.ResourceString().
				Description("Filter by the address of the entry's page in the community library, for example `https://library.octopus.com/step-templates/04a74a00-967d-496a-a966-1acd17fededf`. The address is compared exactly with the one Octopus holds for the entry.").
				Optional().
				Build(),
			"steps": ds.ListNestedAttribute{
				Description: "The entries in the copy of the community step template library held by this instance that match the filters. With no filter, every entry the instance holds is read.",
				Computed:    true,
				NestedObject: ds.NestedAttributeObject{
					Attributes: s.GetDataSourceStepsAttributes(),
				},
			},
		},
	}
}

func (s CommunityStepTemplateSchema) GetDataSourceStepsAttributes() map[string]ds.Attribute {
	return map[string]ds.Attribute{
		"id":          GetIdDatasourceSchema(true),
		"name":        GetReadonlyNameDatasourceSchema(),
		"description": GetReadonlyDescriptionDatasourceSchema(CommunityStepTemplateResourceDescription),
		"author": util.ResourceString().
			Description("The author of this " + CommunityStepTemplateResourceDescription + ".").
			Computed().
			Build(),
		"type": util.ResourceString().
			Description("The action type of this " + CommunityStepTemplateResourceDescription + ".").
			Computed().
			Build(),
		"website": util.ResourceString().
			Description("The website of this " + CommunityStepTemplateResourceDescription + ".").
			Computed().
			Build(),
		"history_url": util.ResourceString().
			Description("The history url of this " + CommunityStepTemplateResourceDescription + ".").
			Computed().
			Build(),
		"version": util.ResourceInt32().
			Description("The version of this " + CommunityStepTemplateDatasourceDescription + " within the copy of the library held by this instance.").
			Computed().
			Build(),
		"packages":   getCommunityStepTemplatePackageDatasourceSchema(),
		"parameters": getCommunityStepTemplateParameterDatasourceSchema(),
		"properties": util.ResourceMap(types.StringType).
			Description("Properties for the community step template").
			Computed().
			Build(),
	}
}

func (s CommunityStepTemplateSchema) GetResourceSchema() rs.Schema {
	return rs.Schema{
		Description: util.GetResourceSchemaDescription(CommunityStepTemplateResourceDescription),
		Attributes: map[string]rs.Attribute{
			"id": GetIdResourceSchema(),
			"name": util.ResourceString().
				Description("The name of the community step template.").
				Computed().
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
				Build(),
			"description": util.ResourceString().
				Description("The description of this " + CommunityStepTemplateResourceDescription + ".").
				Computed().
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
				Build(),
			"space_id": rs.StringAttribute{
				Description:   "The ID of the space the step template is installed into, such as `Spaces-1`. Defaults to the space of the provider. A space can hold one installed copy of each entry. Changing the space uninstalls the step template and installs it in the new space.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{buildInformationTextValidator{"must be a space ID", spaceIDProblem}},
				PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
			},
			"version": rs.Int32Attribute{
				Description:   "The version of the library entry to install. When it is set, the plan shows the script of that version, unless the entry uses a package, and the apply fails if the library holds another version by then. Octopus only keeps the latest version of each entry, so an older one cannot be installed. Changing the version upgrades the installed step template in place. When it is left out, the apply installs whatever version the library holds at that moment, and the step template keeps that version until somebody upgrades it in Octopus.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Int32{int32planmodifier.UseNonNullStateForUnknown()},
			},
			"action_type": util.ResourceString().
				Description("The action type of the step template").
				Computed().
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
				Build(),
			"community_action_template_id": rs.StringAttribute{
				Description:   "The ID of the entry in the copy of the community library that this Octopus instance holds, such as `CommunityActionTemplates-12`. The ID is different on every instance. Octopus does not accept the GUID in the address of the entry on library.octopus.com, so use the `octopusdeploy_community_step_template` data source to find the ID. Changing it uninstalls the step template and then installs the new entry. Add `create_before_destroy = true` to install the new one first, which is needed when steps use the step template.",
				Required:      true,
				Validators:    []validator.String{buildInformationTextValidator{"must be the ID of an entry of the community library", communityActionTemplateIDProblem}},
				PlanModifiers: []planmodifier.String{replaceUnlessEqualFold("Replaces the step template when the entry changes.")},
			},
			"packages":   GetReadOnlyStepTemplatePackageResourceSchema(),
			"parameters": GetReadOnlyStepTemplateParameters(),
			"properties": util.ResourceMap(types.StringType).
				Description("Properties for the step template").
				Computed().
				PlanModifiers(mapplanmodifier.UseNonNullStateForUnknown()).
				Build(),
		},
	}
}

func communityActionTemplateIDProblem(value string) string {
	if !regexp.MustCompile(`^(?i:CommunityActionTemplates)-[1-9][0-9]*$`).MatchString(value) {
		return "it must be the ID of an entry in the copy of the library that Octopus holds, such as `CommunityActionTemplates-12`, not the GUID in its address. The octopusdeploy_community_step_template data source finds it"
	}
	return ""
}

// getCommunityStepTemplatePackageDatasourceSchema returns the read-only packages
// attribute of a library entry. The step template resource helpers cannot be
// reused here because they declare the attributes an author sets when writing a
// custom step template, which this data source only ever reads.
func getCommunityStepTemplatePackageDatasourceSchema() ds.ListNestedAttribute {
	return ds.ListNestedAttribute{
		Description: "Package information for the " + CommunityStepTemplateDatasourceDescription,
		Computed:    true,
		NestedObject: ds.NestedAttributeObject{
			Attributes: map[string]ds.Attribute{
				"acquisition_location": util.ResourceString().
					Description("Acquisition location for the package.").
					Computed().
					Build(),
				"feed_id": util.ResourceString().
					Description("ID of the feed.").
					Computed().
					Build(),
				"id": GetIdDatasourceSchema(true),
				"name": util.ResourceString().
					Description("Package name.").
					Computed().
					Build(),
				"package_id": util.ResourceString().
					Description("The ID of the package to use.").
					Computed().
					Build(),
				"version": util.ResourceString().
					Description("The version of the package to use. Only applies when the package's `selection_mode` property is `immediate`. Leave unset to leave the package version unpinned.").
					Computed().
					Build(),
				"properties": ds.SingleNestedAttribute{
					Description: "Properties for the package.",
					Computed:    true,
					Attributes: map[string]ds.Attribute{
						"extract": util.ResourceString().
							Description("If the package should extract.").
							Computed().
							Build(),
						"package_parameter_name": util.ResourceString().
							Description("The name of the package parameter").
							Computed().
							Build(),
						"purpose": util.ResourceString().
							Description("The purpose of this property.").
							Computed().
							Build(),
						"selection_mode": util.ResourceString().
							Description("The selection mode.").
							Computed().
							Build(),
					},
				},
			},
		},
	}
}

// getCommunityStepTemplateParameterDatasourceSchema returns the read-only
// parameters attribute of a library entry. Community step templates carry no id
// for their parameters, so `id` is read as an empty string.
func getCommunityStepTemplateParameterDatasourceSchema() ds.ListNestedAttribute {
	return ds.ListNestedAttribute{
		Description: "List of parameters that can be used in " + CommunityStepTemplateDatasourceDescription,
		Computed:    true,
		NestedObject: ds.NestedAttributeObject{
			Attributes: map[string]ds.Attribute{
				"default_value": util.ResourceString().
					Description("A default value for the parameter, if applicable. This can be a hard-coded value or a variable reference.").
					Computed().
					Build(),
				"default_sensitive_value": util.ResourceString().
					Description("The sensitive default value for the parameter when display settings are set to 'Sensitive'.").
					Computed().
					Sensitive().
					Build(),
				"display_settings": util.ResourceMap(types.StringType).
					Description("The display settings for the parameter.").
					Computed().
					Build(),
				"help_text": util.ResourceString().
					Description("The help presented alongside the parameter input.").
					Computed().
					Build(),
				"id": util.ResourceString().
					Description("The id for the property.").
					Computed().
					Build(),
				"label": util.ResourceString().
					Description("The label shown beside the parameter when presented in the deployment process. Example: `Server name`.").
					Computed().
					Build(),
				"name": util.ResourceString().
					Description("The name of the variable set by the parameter. The name can contain letters, digits, dashes and periods. Example: `ServerName`").
					Computed().
					Build(),
			},
		},
	}
}

func GetReadOnlyStepTemplateParameters() rs.ListNestedAttribute {
	return rs.ListNestedAttribute{
		Description: "List of parameters that can be used in the community step template.",
		Computed:    true,
		PlanModifiers: []planmodifier.List{
			listplanmodifier.UseNonNullStateForUnknown(),
		},
		NestedObject: rs.NestedAttributeObject{
			Attributes: map[string]rs.Attribute{
				"default_value": util.ResourceString().
					Description("A default value for the parameter, if applicable. This can be a hard-coded value or a variable reference.").
					Computed().
					PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
					Build(),
				"default_sensitive_value": util.ResourceString().
					Description("Use this attribute to set a sensitive default value for the parameter when display settings are set to 'Sensitive'").
					Computed().
					Sensitive().
					Build(),
				"display_settings": util.ResourceMap(types.StringType).
					Description("The display settings for the parameter.").
					Computed().
					PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
					Build(),
				"help_text": util.ResourceString().
					Description("The help presented alongside the parameter input.").
					Computed().
					PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
					Build(),
				"id": util.ResourceString().
					Description("The id for the property.").
					Computed().
					PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
					Build(),
				"label": util.ResourceString().
					Description("The label shown beside the parameter when presented in the deployment process. Example: `Server name`.").
					Computed().
					PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
					Build(),
				"name": util.ResourceString().
					Description("The name of the variable set by the parameter. The name can contain letters, digits, dashes and periods. Example: `ServerName`").
					Computed().
					PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
					Build(),
			},
		},
	}
}

func GetReadOnlyStepTemplatePackageResourceSchema() rs.ListNestedAttribute {
	return rs.ListNestedAttribute{
		Description: "Package information for the community step template",
		Computed:    true,
		PlanModifiers: []planmodifier.List{
			listplanmodifier.UseNonNullStateForUnknown(),
		},
		NestedObject: rs.NestedAttributeObject{
			Attributes: map[string]rs.Attribute{
				"acquisition_location": util.ResourceString().
					Description("Acquisition location for the package.").
					Computed().
					PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
					Build(),
				"feed_id": util.ResourceString().
					Description("ID of the feed.").
					Computed().
					PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
					Build(),
				"id": GetIdResourceSchema(),
				"name": util.ResourceString().
					Description("Package name.").
					Computed().
					PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
					Build(),
				"package_id": util.ResourceString().
					Description("The ID of the package to use.").
					Computed().
					PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
					Build(),
				"version": util.ResourceString().
					Description("The version of the package to use. Only applies when the package's `selection_mode` property is `immediate`.").
					Computed().
					PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
					Build(),
				"properties": rs.SingleNestedAttribute{
					Description: "Properties for the package.",
					Computed:    true,
					Attributes: map[string]rs.Attribute{
						"extract": util.ResourceString().
							Description("If the package should extract.").
							Computed().
							PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
							Build(),
						"package_parameter_name": util.ResourceString().
							Description("The name of the package parameter").
							Computed().
							PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
							Build(),
						"purpose": util.ResourceString().
							Description("The purpose of this property.").
							Computed().
							PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
							Build(),
						"selection_mode": util.ResourceString().
							Description("The selection mode.").
							Computed().
							PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
							Build(),
					},
				},
			},
		},
	}
}
