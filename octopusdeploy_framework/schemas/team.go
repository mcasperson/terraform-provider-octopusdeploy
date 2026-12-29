package schemas

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const TeamResourceDescription = "team"

type TeamSchema struct{}

type TeamModel struct {
	CanBeDeleted          types.Bool   `tfsdk:"can_be_deleted"`
	CanBeRenamed          types.Bool   `tfsdk:"can_be_renamed"`
	CanChangeMembers      types.Bool   `tfsdk:"can_change_members"`
	CanChangeRoles        types.Bool   `tfsdk:"can_change_roles"`
	Description           types.String `tfsdk:"description"`
	ExternalSecurityGroup types.List   `tfsdk:"external_security_group"`
	Name                  types.String `tfsdk:"name"`
	SpaceID               types.String `tfsdk:"space_id"`
	Users                 types.Set    `tfsdk:"users"`
	UserRole              types.Set    `tfsdk:"user_role"`

	ResourceModel
}

func (t TeamSchema) GetResourceSchema() resourceSchema.Schema {
	nameSchema := GetNameResourceSchema(true).(resourceSchema.StringAttribute)
	nameSchema.Validators = append(nameSchema.Validators, teamNameValidator{})
	descriptionSchema := GetDescriptionResourceSchema(TeamResourceDescription).(resourceSchema.StringAttribute)
	descriptionSchema.Validators = append(descriptionSchema.Validators, teamDescriptionValidator{})
	// Octopus never moves a team between spaces: ModifyTeamCommandHandler ignores SpaceId, so an
	// in-place change answers 200 and keeps the old space. A space change must replace the team.
	spaceSchema := GetSpaceIdResourceSchema(TeamResourceDescription).(resourceSchema.StringAttribute)
	spaceSchema.PlanModifiers = []planmodifier.String{
		stringplanmodifier.UseStateForUnknown(),
		stringplanmodifier.RequiresReplace(),
	}
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(TeamResourceDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id":          GetIdResourceSchema(),
			"name":        nameSchema,
			"description": descriptionSchema,
			"space_id":    spaceSchema,
			"users": resourceSchema.SetAttribute{
				Description: "The IDs of the users who are members of this team. Set it to `[]` to remove every member. When it is left out, Terraform does not manage the membership and leaves the team's current members in place.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Validators:  []validator.Set{noNullElementsValidator{}},
			},
			"can_be_deleted": resourceSchema.BoolAttribute{
				DeprecationMessage: "This field cannot be changed and will be marked read-only in a future release.",
				Optional:           true,
				Computed:           true,
				Validators:         []validator.Bool{teamDerivedFlagValidator{}},
			},
			"can_be_renamed": resourceSchema.BoolAttribute{
				DeprecationMessage: "This field cannot be changed and will be marked read-only in a future release.",
				Optional:           true,
				Computed:           true,
				Validators:         []validator.Bool{teamDerivedFlagValidator{}},
			},
			"can_change_members": resourceSchema.BoolAttribute{
				DeprecationMessage: "This field cannot be changed and will be marked read-only in a future release.",
				Optional:           true,
				Computed:           true,
				Validators:         []validator.Bool{teamDerivedFlagValidator{}},
			},
			"can_change_roles": resourceSchema.BoolAttribute{
				DeprecationMessage: "This field cannot be changed and will be marked read-only in a future release.",
				Optional:           true,
				Computed:           true,
				Validators:         []validator.Bool{teamDerivedFlagValidator{}},
			},
		},
		Blocks: map[string]resourceSchema.Block{
			"user_role": resourceSchema.SetNestedBlock{
				Description:  "User roles associated with this team.",
				NestedObject: GetUserRoleSchema(),
			},
			"external_security_group": GetSecurityGroupSchema(),
		},
	}
}

func GetUserRoleSchema() resourceSchema.NestedBlockObject {
	return resourceSchema.NestedBlockObject{
		Attributes: map[string]resourceSchema.Attribute{
			"environment_ids": resourceSchema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
			},
			"id": resourceSchema.StringAttribute{
				Computed: true,
			},
			"project_group_ids": resourceSchema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
			},
			"project_ids": resourceSchema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
			},
			"space_id": resourceSchema.StringAttribute{
				Optional: true,
				Computed: true,
			},
			"team_id": resourceSchema.StringAttribute{
				Computed: true,
			},
			"tenant_ids": resourceSchema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
			},
			"user_role_id": resourceSchema.StringAttribute{
				Required: true,
			},
		},
	}
}

func GetSecurityGroupSchema() resourceSchema.ListNestedBlock {
	return resourceSchema.ListNestedBlock{
		NestedObject: resourceSchema.NestedBlockObject{
			Attributes: map[string]resourceSchema.Attribute{
				"display_id_and_name": resourceSchema.BoolAttribute{
					Optional: true,
					Computed: true,
				},
				"display_name": resourceSchema.StringAttribute{
					Optional: true,
					Computed: true,
				},
				"id": resourceSchema.StringAttribute{
					Description: "The unique ID of this external security group.",
					Optional:    true,
					Computed:    true,
				},
			},
		},
	}
}

// noNullElementsValidator rejects a null inside a set. Octopus cannot hold one, so it could never be applied.
type noNullElementsValidator struct{}

func (noNullElementsValidator) Description(context.Context) string {
	return "elements must not be null"
}

func (v noNullElementsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (noNullElementsValidator) ValidateSet(_ context.Context, req validator.SetRequest, resp *validator.SetResponse) {
	for _, element := range req.ConfigValue.Elements() {
		if element.IsNull() {
			resp.Diagnostics.AddAttributeError(
				req.Path,
				"Null Set Element",
				fmt.Sprintf("Attribute %s must not contain null elements. Use compact() or a for expression to remove them.", req.Path),
			)
			return
		}
		if value, ok := element.(types.String); ok {
			if value.IsUnknown() {
				// The element is not known until apply, so it cannot be blank yet. Validate it then.
				continue
			}
			if strings.TrimSpace(value.ValueString()) == "" {
				resp.Diagnostics.AddAttributeError(
					req.Path,
					"Blank Set Element",
					fmt.Sprintf("Attribute %s must not contain blank user IDs; Octopus refuses them and a blank member can never be a valid user.", req.Path),
				)
				return
			}
		}
	}
}

// teamNameValidator mirrors Team.ChangeName: Octopus trims the name, refuses blank names, names
// longer than 200 characters and the reserved name "all". Refusing here keeps a padded name from
// being stored trimmed and then failing with an inconsistent result after apply.
type teamNameValidator struct{}

func (teamNameValidator) Description(context.Context) string {
	return "name must be 1-200 characters, unpadded, and not \"all\""
}

func (v teamNameValidator) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (teamNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Blank Team Name", "Team name must not be blank.")
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Team Name", "Team name must not have leading or trailing whitespace; Octopus trims it.")
	case len(value) > 200:
		resp.Diagnostics.AddAttributeError(req.Path, "Team Name Too Long", "Team name must be at most 200 characters.")
	case strings.EqualFold(value, "all"):
		resp.Diagnostics.AddAttributeError(req.Path, "Reserved Team Name", "Team name must not be \"all\".")
	}
}

// teamDescriptionValidator mirrors Team.ChangeDescription: Octopus trims the description and
// refuses one longer than 10240 characters.
type teamDescriptionValidator struct{}

func (teamDescriptionValidator) Description(context.Context) string {
	return "description must be at most 10240 characters and unpadded"
}

func (v teamDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (teamDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) != value:
		resp.Diagnostics.AddAttributeError(req.Path, "Padded Team Description", "Team description must not have leading or trailing whitespace; Octopus trims it.")
	case len(value) > 10240:
		resp.Diagnostics.AddAttributeError(req.Path, "Team Description Too Long", "Team description must be at most 10240 characters.")
	}
}

// teamDerivedFlagValidator refuses an explicit false for the can_be_* flags. Octopus derives all
// four from the team type (true for every configurable team) and ignores the values sent, so a
// configured false would be stored in state while Octopus reported true. Leave them unset.
type teamDerivedFlagValidator struct{}

func (teamDerivedFlagValidator) Description(context.Context) string {
	return "must be true; Octopus derives this flag and ignores the value sent"
}

func (v teamDerivedFlagValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (teamDerivedFlagValidator) ValidateBool(_ context.Context, req validator.BoolRequest, resp *validator.BoolResponse) {
	if !req.ConfigValue.IsNull() && !req.ConfigValue.IsUnknown() && !req.ConfigValue.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Server-Derived Team Flag",
			fmt.Sprintf("Attribute %s is derived by Octopus from the team type and ignores the value sent; leave it unset.", req.Path),
		)
	}
}
