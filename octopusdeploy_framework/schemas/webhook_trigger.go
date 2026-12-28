package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type WebhookTriggerSchema struct{}

var _ EntitySchema = WebhookTriggerSchema{}

const WebhookTriggersDataSourceName = "webhook_triggers"

type WebhookTriggersDataSourceModel struct {
	ID              types.String `tfsdk:"id"`
	IDs             types.List   `tfsdk:"ids"`
	Name            types.String `tfsdk:"name"`
	PartialName     types.String `tfsdk:"partial_name"`
	ProjectID       types.String `tfsdk:"project_id"`
	Skip            types.Int64  `tfsdk:"skip"`
	SpaceID         types.String `tfsdk:"space_id"`
	Take            types.Int64  `tfsdk:"take"`
	WebhookTriggers types.List   `tfsdk:"webhook_triggers"`
}

func (w WebhookTriggerSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages webhook triggers in Octopus Deploy.",
		Attributes: map[string]resourceSchema.Attribute{
			"id":          GetIdResourceSchema(),
			"name":        GetNameResourceSchema(true),
			"description": GetDescriptionResourceSchema("webhook trigger"),
			"space_id":    getTriggerSpaceIDResourceSchema(),
			"project_id":  getTriggerProjectIDResourceSchema("The ID of the project to attach the trigger. Octopus cannot move a trigger to another project, so changing this replaces the trigger."),
			"is_disabled": GetOptionalBooleanResourceAttribute("Disables the trigger from being run when set.", false),
			"secret": webhookSecretResourceSchema(),
			"require_api_key": GetOptionalBooleanResourceAttribute(
				"Authenticate using an Octopus API key, sent in the 'X-Octopus-ApiKey' header.", false),
			"webhook_id": resourceSchema.StringAttribute{
				Description: "The server generated identifier used in the webhook URL that invokes this trigger.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"tenant_ids": resourceSchema.ListAttribute{
				Description: "The IDs of the tenants trigger should apply to. The order is not significant.",
				ElementType: types.StringType,
				Optional:    true,
				Validators:  []validator.List{noNullListElementsValidator{}, listvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1))},
			},
			// Required - this trigger only allows RunRunbook action at this stage.
			"run_runbook_action": GetRunRunbookActionResourceSchema(true),
		},
	}
}

func (w WebhookTriggerSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "This data source reads the webhook triggers of a project. The secret that authenticates incoming requests is never returned, so it is not reported here.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":           GetIdDatasourceSchema(true),
			"ids":          GetQueryIDsDatasourceSchema(),
			"name":         GetQueryNameDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"project_id": datasourceSchema.StringAttribute{
				Description: "The ID of the project whose webhook triggers are read. Webhook triggers are attached to a project, so this is required.",
				Required:    true,
			},
			"skip":     GetQuerySkipDatasourceSchema(),
			"space_id": GetSpaceIdDatasourceSchema("webhook trigger", false),
			"take":     GetQueryTakeDatasourceSchema(),
			"webhook_triggers": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about the webhook triggers of the project.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":          GetIdDatasourceSchema(true),
						"name":        GetReadonlyNameDatasourceSchema(),
						"description": GetReadonlyDescriptionDatasourceSchema("webhook trigger"),
						"space_id":    GetSpaceIdDatasourceSchema("webhook trigger", true),
						"project_id": datasourceSchema.StringAttribute{
							Description: "The ID of the project the trigger is attached to.",
							Computed:    true,
						},
						"is_disabled": datasourceSchema.BoolAttribute{
							Description: "Indicates that the trigger is disabled and will not run.",
							Computed:    true,
						},
						"require_api_key": datasourceSchema.BoolAttribute{
							Description: "Indicates that incoming requests authenticate with an Octopus API key rather than the webhook secret.",
							Computed:    true,
						},
						"webhook_id": datasourceSchema.StringAttribute{
							Description: "The server generated identifier used in the webhook URL that invokes this trigger.",
							Computed:    true,
						},
						"tenant_ids": datasourceSchema.ListAttribute{
							Description: "The IDs of the tenants the trigger applies to.",
							ElementType: types.StringType,
							Computed:    true,
						},
						"run_runbook_action": datasourceSchema.SingleNestedAttribute{
							Description: "The runbook the trigger runs.",
							Computed:    true,
							Attributes: map[string]datasourceSchema.Attribute{
								"runbook_id": datasourceSchema.StringAttribute{
									Description: "The ID of the runbook to run.",
									Computed:    true,
								},
								"target_environment_ids": datasourceSchema.ListAttribute{
									Description: "The IDs of the environments the runbook runs in.",
									ElementType: types.StringType,
									Computed:    true,
								},
							},
						},
					},
				},
			},
		},
	}
}

// webhookSecretResourceSchema declares the secret of a webhook trigger with the
// refusals of WebhookSecretProblem on top of the shared sensitive attribute:
// Octopus stores and accepts any text, but the header that presents the secret
// is trimmed and cannot carry control characters, so a secret with either is
// stored and can never fire.
func webhookSecretResourceSchema() resourceSchema.Attribute {
	s := GetSensitiveResourceSchema(
		"The secret used to authenticate incoming webhook requests, sent in the 'X-Octopus-Webhook-Secret' header. Required unless 'require_api_key' is set. Octopus never returns the secret, so an import cannot read it and the first apply after an import writes it back. The secret must not begin or end with white space or hold a control character: the web server trims the header it compares against and a header cannot carry such characters, so a secret with either could never match and the trigger could never fire.", false)

	stringSchema, ok := s.(resourceSchema.StringAttribute)
	if !ok {
		panic("the sensitive resource schema is a string attribute")
	}
	stringSchema.Validators = append(stringSchema.Validators, webhookSecretValidator{})

	return stringSchema
}

// WebhookTriggerObjectType is the attribute type of a single element of the
// webhook_triggers list exposed by the data source. It carries no secret: the
// server returns the stored secret as a SensitiveValue whose NewValue is always
// null, so the only thing a read could report is that a secret exists, which
// require_api_key already tells.
func WebhookTriggerObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                 types.StringType,
		"name":               types.StringType,
		"description":        types.StringType,
		"space_id":           types.StringType,
		"project_id":         types.StringType,
		"is_disabled":        types.BoolType,
		"require_api_key":    types.BoolType,
		"webhook_id":         types.StringType,
		"tenant_ids":         types.ListType{ElemType: types.StringType},
		"run_runbook_action": types.ObjectType{AttrTypes: RunRunbookActionObjectType()},
	}
}

type WebhookTriggerResourceModel struct {
	Name             types.String           `tfsdk:"name"`
	Description      types.String           `tfsdk:"description"`
	SpaceId          types.String           `tfsdk:"space_id"`
	ProjectId        types.String           `tfsdk:"project_id"`
	IsDisabled       types.Bool             `tfsdk:"is_disabled"`
	Secret           types.String           `tfsdk:"secret"`
	RequireApiKey    types.Bool             `tfsdk:"require_api_key"`
	WebhookId        types.String           `tfsdk:"webhook_id"`
	TenantIds        types.List             `tfsdk:"tenant_ids"`
	RunRunbookAction *RunRunbookActionModel `tfsdk:"run_runbook_action"`

	ResourceModel
}
