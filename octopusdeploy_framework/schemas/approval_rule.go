package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const ApprovalRuleResourceDescription = "approval rule"

const (
	ApprovalRuleResourceName   = "approval_rule"
	ApprovalRuleDataSourceName = "approval_rules"
)

const (
	ApprovalRuleScopingStrategyTag = "Tag"
	ApprovalRuleScopingStrategyId  = "Id"

	ApprovalRuleTenantApprovalStrategyPerRelease = "PerRelease"
	ApprovalRuleTenantApprovalStrategyPerTenant  = "PerTenant"

	ApprovalRuleDeploymentApprovalStrategyPerRelease    = "PerRelease"
	ApprovalRuleDeploymentApprovalStrategyPerDeployment = "PerDeployment"
)

// ApprovalRuleScopingStrategies are the values accepted by the rule's
// ScopingStrategy property.
var ApprovalRuleScopingStrategies = []string{
	ApprovalRuleScopingStrategyTag,
	ApprovalRuleScopingStrategyId,
}

// ApprovalRuleTenantApprovalStrategies are the values accepted by the rule's
// TenantApprovalStrategy property.
var ApprovalRuleTenantApprovalStrategies = []string{
	ApprovalRuleTenantApprovalStrategyPerRelease,
	ApprovalRuleTenantApprovalStrategyPerTenant,
}

// ApprovalRuleDeploymentApprovalStrategies are the values accepted by the
// rule's DeploymentApprovalStrategy property.
var ApprovalRuleDeploymentApprovalStrategies = []string{
	ApprovalRuleDeploymentApprovalStrategyPerRelease,
	ApprovalRuleDeploymentApprovalStrategyPerDeployment,
}

// ApprovalRuleMinimumApproversLower and Upper are the bounds Octopus applies to
// the MinimumApproversRequired property.
const (
	ApprovalRuleMinimumApproversLower = 1
	ApprovalRuleMinimumApproversUpper = 100
)

// ApprovalRuleTagScopeModel is one element of the resource's tag_scopes set.
type ApprovalRuleTagScopeModel struct {
	EnvironmentTags types.Set `tfsdk:"environment_tags"`
	ProjectTags     types.Set `tfsdk:"project_tags"`
}

// ApprovalRuleIdScopeModel is one element of the resource's id_scopes set.
type ApprovalRuleIdScopeModel struct {
	EnvironmentIDs types.Set    `tfsdk:"environment_ids"`
	ProjectID      types.String `tfsdk:"project_id"`
}

type ApprovalRuleResourceModel struct {
	AllowSelfApproval          types.Bool   `tfsdk:"allow_self_approval"`
	ApprovingTeamIDs           types.Set    `tfsdk:"approving_team_ids"`
	ApprovingUserIDs           types.Set    `tfsdk:"approving_user_ids"`
	DeploymentApprovalStrategy types.String `tfsdk:"deployment_approval_strategy"`
	Description                types.String `tfsdk:"description"`
	IdScopes                   types.Set    `tfsdk:"id_scopes"`
	IsDisabled                 types.Bool   `tfsdk:"is_disabled"`
	MinimumApproversRequired   types.Int64  `tfsdk:"minimum_approvers_required"`
	Name                       types.String `tfsdk:"name"`
	ScopingStrategy            types.String `tfsdk:"scoping_strategy"`
	SpaceID                    types.String `tfsdk:"space_id"`
	TagScopes                  types.Set    `tfsdk:"tag_scopes"`
	TenantApprovalStrategy     types.String `tfsdk:"tenant_approval_strategy"`

	ResourceModel
}

type ApprovalRulesDataSourceModel struct {
	ID            types.String `tfsdk:"id"`
	IDs           types.List   `tfsdk:"ids"`
	ApprovalRules types.List   `tfsdk:"approval_rules"`
	Name          types.String `tfsdk:"name"`
	PartialName   types.String `tfsdk:"partial_name"`
	Skip          types.Int64  `tfsdk:"skip"`
	SpaceID       types.String `tfsdk:"space_id"`
	Take          types.Int64  `tfsdk:"take"`
}

type ApprovalRuleSchema struct{}

var _ EntitySchema = ApprovalRuleSchema{}

func (a ApprovalRuleSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(ApprovalRuleResourceDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id":          GetIdResourceSchema(),
			"description": GetDescriptionResourceSchema(ApprovalRuleResourceDescription),
			"name":        GetNameResourceSchema(true),
			"space_id":    GetSpaceIdResourceSchema(ApprovalRuleResourceDescription),
			"allow_self_approval": resourceSchema.BoolAttribute{
				Description: "Whether the person who created a deployment is allowed to approve it.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"approving_team_ids": util.ResourceSet(types.StringType).
				Description("The teams whose members are allowed to approve deployments matched by this rule. Octopus keeps these in a set and answers them in an order of its own, so the order they are written in here is not significant. Octopus rejects a rule whose `approving_user_ids` and `approving_team_ids` are both empty.").
				Optional().
				Computed().
				Build(),
			"approving_user_ids": util.ResourceSet(types.StringType).
				Description("The users allowed to approve deployments matched by this rule. Octopus keeps these in a set and answers them in an order of its own, so the order they are written in here is not significant. Octopus rejects a rule whose `approving_user_ids` and `approving_team_ids` are both empty.").
				Optional().
				Computed().
				Build(),
			"deployment_approval_strategy": resourceSchema.StringAttribute{
				Description: "How one change request is reused across the deployments of a release. Valid values are `PerRelease` or `PerDeployment`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(ApprovalRuleDeploymentApprovalStrategyPerRelease),
				Validators: []validator.String{
					stringvalidator.OneOf(ApprovalRuleDeploymentApprovalStrategies...),
				},
			},
			"id_scopes": resourceSchema.SetNestedAttribute{
				Description: "The projects and environments the rule applies to, addressed by their IDs. Octopus keeps the scopes in a collection of its own and answers them in an order of its own, so the order they are written in here is not significant. A rule may populate `id_scopes` or `tag_scopes`, but not both.",
				Optional:    true,
				Computed:    true,
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"project_id": resourceSchema.StringAttribute{
							Description: "The ID of the project this scope applies to.",
							Required:    true,
						},
						"environment_ids": resourceSchema.SetAttribute{
							Description: "The IDs of the environments this scope applies to. Octopus rejects an environment that is not a deployment target of a phase of one of the project's lifecycles, unless one of those lifecycles has no phases - a phase-less lifecycle, such as a space's default lifecycle, accepts any environment. The set may not be empty.",
							Required:    true,
							ElementType: types.StringType,
						},
					},
				},
			},
			"is_disabled": resourceSchema.BoolAttribute{
				Description: "Whether the rule is disabled. Octopus rejects an enabled rule that has no scopes.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"minimum_approvers_required": resourceSchema.Int64Attribute{
				Description: "The number of approvals needed to authorise a deployment matched by this rule.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(2),
				Validators: []validator.Int64{
					int64validator.Between(ApprovalRuleMinimumApproversLower, ApprovalRuleMinimumApproversUpper),
				},
			},
			"scoping_strategy": resourceSchema.StringAttribute{
				Description: "How the rule selects the deployments it applies to. Valid values are `Tag` or `Id`. Octopus derives this from whichever scope list is populated, so it is normally left unset; when it is set it must agree with the populated scope list.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(ApprovalRuleScopingStrategies...),
				},
			},
			"tag_scopes": resourceSchema.SetNestedAttribute{
				Description: "The projects and environments the rule applies to, addressed by tags. Tags must be supplied as `TagSets-{id}/Tags-{id}`, which is the ID of an `octopusdeploy_tag`; Octopus rewrites tag names into that form. Octopus keeps the scopes in a collection of its own and answers them in an order of its own, so the order they are written in here is not significant. A rule may populate `tag_scopes` or `id_scopes`, but not both.",
				Optional:    true,
				Computed:    true,
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"project_tags": resourceSchema.SetAttribute{
							Description: "The canonical IDs of the project tags this scope applies to.",
							Required:    true,
							ElementType: types.StringType,
						},
						"environment_tags": resourceSchema.SetAttribute{
							Description: "The canonical IDs of the environment tags this scope applies to. Tags from tag sets whose scope is `Environment` only.",
							Required:    true,
							ElementType: types.StringType,
						},
					},
				},
			},
			"tenant_approval_strategy": resourceSchema.StringAttribute{
				Description: "Whether a tenanted deployment is approved once per release or once per tenant. Valid values are `PerRelease` or `PerTenant`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(ApprovalRuleTenantApprovalStrategyPerRelease),
				Validators: []validator.String{
					stringvalidator.OneOf(ApprovalRuleTenantApprovalStrategies...),
				},
			},
		},
	}
}

func (a ApprovalRuleSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(ApprovalRuleResourceDescription + "s"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id":           GetIdDatasourceSchema(true),
			"ids":          GetQueryIDsDatasourceSchema(),
			"name":         GetQueryNameDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"skip":         GetQuerySkipDatasourceSchema(),
			"space_id":     GetSpaceIdDatasourceSchema(ApprovalRuleResourceDescription, false),
			"take":         GetQueryTakeDatasourceSchema(),
			"approval_rules": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about existing approval rules.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":          GetIdDatasourceSchema(true),
						"description": GetReadonlyDescriptionDatasourceSchema(ApprovalRuleResourceDescription),
						"name":        GetReadonlyNameDatasourceSchema(),
						"space_id": datasourceSchema.StringAttribute{
							Description: "The space ID associated with this " + ApprovalRuleResourceDescription + ".",
							Computed:    true,
						},
						"allow_self_approval": datasourceSchema.BoolAttribute{
							Description: "Whether the person who created a deployment is allowed to approve it.",
							Computed:    true,
						},
						"approving_team_ids": datasourceSchema.ListAttribute{
							Description: "The teams whose members are allowed to approve deployments matched by this rule.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"approving_user_ids": datasourceSchema.ListAttribute{
							Description: "The users allowed to approve deployments matched by this rule.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"deployment_approval_strategy": datasourceSchema.StringAttribute{
							Description: "How one change request is reused across the deployments of a release.",
							Computed:    true,
						},
						"id_scopes": datasourceSchema.ListNestedAttribute{
							Description: "The projects and environments the rule applies to, addressed by their IDs.",
							Computed:    true,
							NestedObject: datasourceSchema.NestedAttributeObject{
								Attributes: map[string]datasourceSchema.Attribute{
									"project_id": datasourceSchema.StringAttribute{
										Description: "The ID of the project this scope applies to.",
										Computed:    true,
									},
									"environment_ids": datasourceSchema.ListAttribute{
										Description: "The IDs of the environments this scope applies to.",
										Computed:    true,
										ElementType: types.StringType,
									},
								},
							},
						},
						"is_disabled": datasourceSchema.BoolAttribute{
							Description: "Whether the rule is disabled.",
							Computed:    true,
						},
						"minimum_approvers_required": datasourceSchema.Int64Attribute{
							Description: "The number of approvals needed to authorise a deployment matched by this rule.",
							Computed:    true,
						},
						"scoping_strategy": datasourceSchema.StringAttribute{
							Description: "How the rule selects the deployments it applies to.",
							Computed:    true,
						},
						"tag_scopes": datasourceSchema.ListNestedAttribute{
							Description: "The projects and environments the rule applies to, addressed by tags.",
							Computed:    true,
							NestedObject: datasourceSchema.NestedAttributeObject{
								Attributes: map[string]datasourceSchema.Attribute{
									"project_tags": datasourceSchema.ListAttribute{
										Description: "The canonical IDs of the project tags this scope applies to.",
										Computed:    true,
										ElementType: types.StringType,
									},
									"environment_tags": datasourceSchema.ListAttribute{
										Description: "The canonical IDs of the environment tags this scope applies to.",
										Computed:    true,
										ElementType: types.StringType,
									},
								},
							},
						},
						"tenant_approval_strategy": datasourceSchema.StringAttribute{
							Description: "Whether a tenanted deployment is approved once per release or once per tenant.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

// ApprovalRuleResourceTagScopeObjectType is the attribute type of a single
// element of the tag_scopes set of the resource.
func ApprovalRuleResourceTagScopeObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"project_tags":     types.SetType{ElemType: types.StringType},
		"environment_tags": types.SetType{ElemType: types.StringType},
	}
}

// ApprovalRuleResourceIdScopeObjectType is the attribute type of a single
// element of the id_scopes set of the resource.
func ApprovalRuleResourceIdScopeObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"project_id":      types.StringType,
		"environment_ids": types.SetType{ElemType: types.StringType},
	}
}

// ApprovalRuleTagScopeObjectType is the attribute type of a single element of
// the tag_scopes list exposed by the data source. The data source keeps these
// collections as lists because its output is read positionally and has no
// configuration to disagree with.
func ApprovalRuleTagScopeObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"project_tags":     types.ListType{ElemType: types.StringType},
		"environment_tags": types.ListType{ElemType: types.StringType},
	}
}

// ApprovalRuleIdScopeObjectType is the attribute type of a single element of
// the id_scopes list exposed by the data source.
func ApprovalRuleIdScopeObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"project_id":      types.StringType,
		"environment_ids": types.ListType{ElemType: types.StringType},
	}
}

// ApprovalRuleObjectType is the attribute type of a single element of the
// approval_rules list exposed by the data source.
func ApprovalRuleObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                           types.StringType,
		"allow_self_approval":          types.BoolType,
		"approving_team_ids":           types.ListType{ElemType: types.StringType},
		"approving_user_ids":           types.ListType{ElemType: types.StringType},
		"deployment_approval_strategy": types.StringType,
		"description":                  types.StringType,
		"id_scopes":                    types.ListType{ElemType: types.ObjectType{AttrTypes: ApprovalRuleIdScopeObjectType()}},
		"is_disabled":                  types.BoolType,
		"minimum_approvers_required":   types.Int64Type,
		"name":                         types.StringType,
		"scoping_strategy":             types.StringType,
		"space_id":                     types.StringType,
		"tag_scopes":                   types.ListType{ElemType: types.ObjectType{AttrTypes: ApprovalRuleTagScopeObjectType()}},
		"tenant_approval_strategy":     types.StringType,
	}
}
