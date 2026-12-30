package schemas

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// spaceNameValidator mirrors Octopus: names are capped at 50 characters and a
// whitespace-only name is refused ("The Name field is required."). A padded
// name is stored verbatim, so only the blank case needs refusing here.
type spaceNameValidator struct{}

var _ validator.String = spaceNameValidator{}

func (spaceNameValidator) Description(context.Context) string {
	return "must be 1-50 characters and not whitespace only"
}

func (spaceNameValidator) MarkdownDescription(ctx context.Context) string {
	return spaceNameValidator{}.Description(ctx)
}

func (spaceNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if strings.TrimSpace(req.ConfigValue.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Space Name", "Space name must not be blank or whitespace only.")
	}
}

// spaceDescriptionValidator refuses padded descriptions: Octopus trims the
// stored description, so a padded value would show a permanent diff.
type spaceDescriptionValidator struct{}

var _ validator.String = spaceDescriptionValidator{}

func (spaceDescriptionValidator) Description(context.Context) string {
	return "must not have leading or trailing whitespace"
}

func (spaceDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return spaceDescriptionValidator{}.Description(ctx)
}

func (spaceDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if strings.TrimSpace(req.ConfigValue.ValueString()) != req.ConfigValue.ValueString() {
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Space Description", "Space description must not have leading or trailing whitespace; Octopus trims it, so the stored value would differ from the configuration. Use trimspace() to remove it.")
	}
}

const spaceDescription = "space"

type SpaceSchema struct{}

var _ EntitySchema = SpaceSchema{}

type SpaceModel struct {
	Name                     types.String `tfsdk:"name"`
	Slug                     types.String `tfsdk:"slug"`
	Description              types.String `tfsdk:"description"`
	IsDefault                types.Bool   `tfsdk:"is_default"`
	SpaceManagersTeams       types.Set    `tfsdk:"space_managers_teams"`
	SpaceManagersTeamMembers types.Set    `tfsdk:"space_managers_team_members"`
	IsTaskQueueStopped       types.Bool   `tfsdk:"is_task_queue_stopped"`

	ResourceModel
}

func (s SpaceSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages spaces in Octopus Deploy.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"description": resourceSchema.StringAttribute{
				Description: "The description of this " + spaceDescription + ".",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Validators: []validator.String{
					spaceDescriptionValidator{},
				},
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name of this resource.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.LengthAtMost(50),
					spaceNameValidator{},
				},
			},
			"slug": resourceSchema.StringAttribute{
				Description: "The unique slug of this " + spaceDescription,
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(slugPattern, "must contain only lowercase letters, numbers and single dashes between them; leave it out to have Octopus choose one"),
					stringvalidator.LengthAtMost(50),
				},
			},
			"space_managers_teams": resourceSchema.SetAttribute{
				ElementType: types.StringType,
				Description: "A list of team IDs designated to be managers of this space.",
				Optional:    true,
				Computed:    true,
			},
			"space_managers_team_members": resourceSchema.SetAttribute{
				ElementType: types.StringType,
				Description: "A list of user IDs designated to be managers of this space.",
				Optional:    true,
				Computed:    true,
			},
			"is_task_queue_stopped": resourceSchema.BoolAttribute{
				Description: "Specifies the status of the task queue for this space.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"is_default": resourceSchema.BoolAttribute{
				Description: "Specifies if this space is the default space in Octopus.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
		},
	}
}

func (s SpaceSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Provides information about an existing space.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":          GetIdDatasourceSchema(true),
			"description": GetReadonlyDescriptionDatasourceSchema(spaceDescription),
			"name": datasourceSchema.StringAttribute{
				Description: "The name of the space to find. Matched case-insensitively against the space names Octopus holds, so an ID does not find a space.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				Computed: true,
				Optional: true,
			},
			"slug": GetSlugDatasourceSchema(spaceDescription, true),
			"space_managers_teams": datasourceSchema.SetAttribute{
				ElementType: types.StringType,
				Description: "A list of team IDs designated to be managers of this space.",
				Computed:    true,
			},
			"space_managers_team_members": datasourceSchema.SetAttribute{
				ElementType: types.StringType,
				Description: "A list of user IDs designated to be managers of this space.",
				Computed:    true,
			},
			"is_task_queue_stopped": datasourceSchema.BoolAttribute{
				Description: "Specifies the status of the task queue for this space.",
				Computed:    true,
			},
			"is_default": datasourceSchema.BoolAttribute{
				Description: "Specifies if this space is the default space in Octopus.",
				Computed:    true,
			},
		},
	}
}

func GetSpaceTypeAttributes() attr.Type {
	return types.ObjectType{AttrTypes: map[string]attr.Type{
		"id":                          types.StringType,
		"name":                        types.StringType,
		"slug":                        types.StringType,
		"description":                 types.StringType,
		"is_default":                  types.BoolType,
		"space_managers_teams":        types.SetType{ElemType: types.StringType},
		"space_managers_team_members": types.SetType{ElemType: types.StringType},
		"is_task_queue_stopped":       types.BoolType}}
}
