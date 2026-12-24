package schemas

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var projectTemplateVersionMaskRegex = regexp.MustCompile(`^(\d+\.[xX]|\d+\.\d+\.[xX]|(?i:prerelease))$`)

func getProjectTemplateResourceAttribute() resourceSchema.SingleNestedAttribute {
	notEmpty := []validator.String{stringvalidator.LengthAtLeast(1)}
	values := []validator.Map{noNullMapValuesValidator{}, mapvalidator.ValueStringsAre(notEmpty...)}

	return resourceSchema.SingleNestedAttribute{
		Description: "The Platform Hub project template this project is created from. The template has to be published and shared with the space of the project. Octopus cannot remove the link: when this is removed from the configuration, the project stays linked to the template and keeps its values, and Terraform no longer manages them. Adding it to a project that is not linked to the template replaces the project.",
		Optional:    true,
		Attributes: map[string]resourceSchema.Attribute{
			"slug": resourceSchema.StringAttribute{
				Description: "The slug of the project template. Changing it replaces the project.",
				Required:    true,
				Validators:  notEmpty,
			},
			"version_mask": resourceSchema.StringAttribute{
				Description: "The versions of the template this project uses: `1.X` for the latest version 1, `1.2.X` for the latest version 1.2, or `PreRelease` for the latest pre-release. Octopus moves the project to a new version in this range as soon as it is published.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(projectTemplateVersionMaskRegex, "must be a major version such as 1.X, a minor version such as 1.2.X, or PreRelease"),
				},
			},
			"parameter_values": resourceSchema.MapAttribute{
				Description: "The values of the template's parameters, by parameter name. Names are case-sensitive. Give a parameter that selects an entity, such as an environment, a worker pool or a project, the ID of that entity, and separate several environments with a comma. Give a sensitive parameter a value here only to bind it to a variable, such as `#{MyVariable}`. Terraform ignores the parameters that no map names, so their values can be managed in Octopus. Removing a parameter from the map returns it to the default of the template.",
				ElementType: types.StringType,
				Optional:    true,
				Validators:  values,
			},
			"sensitive_parameter_values": resourceSchema.MapAttribute{
				Description: "The values of the template's sensitive parameters, by parameter name. Octopus never returns them, so an import cannot read them. A version controlled project cannot hold them; bind the parameter to a variable in `parameter_values` instead.",
				ElementType: types.StringType,
				Optional:    true,
				Sensitive:   true,
				Validators:  values,
			},
			"package_parameter_values": resourceSchema.MapNestedAttribute{
				Description: "The packages of the template's package parameters, by parameter name.",
				Optional:    true,
				Validators:  []validator.Map{noNullMapValuesValidator{}},
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"package_id": resourceSchema.StringAttribute{
							Description: "The ID of the package.",
							Required:    true,
							Validators:  notEmpty,
						},
						"feed_id": resourceSchema.StringAttribute{
							Description: "The ID of the feed that holds the package.",
							Required:    true,
							Validators:  notEmpty,
						},
						"version": resourceSchema.StringAttribute{
							Description: "The version of the package. Leave it out to select the version when a release is created.",
							Optional:    true,
							Validators:  notEmpty,
						},
					},
				},
			},
		},
	}
}

func getProjectTemplateDataSourceAttribute() datasourceSchema.SingleNestedAttribute {
	return datasourceSchema.SingleNestedAttribute{
		Description: "The Platform Hub project template of this project. It is null for a project without one.",
		Computed:    true,
		Attributes: map[string]datasourceSchema.Attribute{
			"slug": datasourceSchema.StringAttribute{
				Description: "The slug of the project template.",
				Computed:    true,
			},
			"version_mask": datasourceSchema.StringAttribute{
				Description: "The versions of the template the project uses, such as `1.X`.",
				Computed:    true,
			},
		},
	}
}
