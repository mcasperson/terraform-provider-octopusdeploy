package schemas

import (
	"math"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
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
					stringplanmodifier.UseNonNullStateForUnknown(),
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
			"id": GetIdDatasourceSchema(true),
			"ids": datasourceSchema.ListAttribute{
				Description: "A filter to search by a list of IDs. Octopus resolves an ID without regard to case, and so does this filter.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"name":         GetQueryNameDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"project_id": datasourceSchema.StringAttribute{
				Description: "The ID of the project whose webhook triggers are read, in the shape Octopus gives it: Projects-<number>, in any case. Webhook triggers are attached to a project, so this is required. A value with a path, a query, a fragment or a dot segment is refused here, because the server normalises it into the request path and would answer another project.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(projectIDShapePattern, "must be of the shape Octopus gives a project ID: Projects-<number>, in any case"),
				},
			},
			"skip": datasourceSchema.Int64Attribute{
				Description: "A filter to specify the number of matching webhook triggers to skip in the response. With neither skip nor take the read reports every webhook trigger of the project; an explicit 0 skips nothing.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(0, math.MaxInt32),
				},
			},
			"space_id": datasourceSchema.StringAttribute{
				Description: "The space ID associated with this webhook trigger, in the shape Octopus gives it: Spaces-<number>, in any case. A value with a path, a query, a fragment or a dot segment is refused here, because the server normalises it into the request path and would answer another space. When left out, the read runs in the space the provider is configured with.",
				Computed:    true,
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(spaceIDShapePattern, "must be of the shape Octopus gives a space ID: Spaces-<number>, in any case"),
				},
			},
			"take": datasourceSchema.Int64Attribute{
				Description: "A filter to specify the number of webhook triggers to take (or return) in the response. 0 asks for no items; leaving the attribute out asks for the whole collection.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(0, math.MaxInt32),
				},
			},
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
									Description: "The ID of the runbook to run. Empty when the trigger selects the runbook by tags instead.",
									Computed:    true,
								},
								"runbook_tags": datasourceSchema.ListAttribute{
									Description: "The canonical names of the tags whose runbooks the trigger runs, in the shape 'TagSetName/TagName'. Empty when the trigger names a runbook directly. Octopus keeps the two mutually exclusive.",
									ElementType: types.StringType,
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

// The shapes Octopus gives its space and project IDs. The data source builds
// its request path from both values, and the server normalises a dot segment,
// a query or a fragment in that path, so a value of another shape would make
// the read answer another space or project - or, when the normalised path
// names a document rather than a collection, answer nothing at all.
var projectIDShapePattern = regexp.MustCompile(`(?i)^projects-[0-9]+$`)
var spaceIDShapePattern = regexp.MustCompile(`(?i)^spaces-[0-9]+$`)

// WebhookTriggerRunRunbookActionObjectType is the attribute type of the
// run_runbook_action object of the webhook triggers data source. It extends the
// object the scheduled trigger data source shares with runbook_tags: a webhook
// trigger selects the runbook it runs either by ID or by tags, and the client
// library models only the ID, so a trigger scoped by tags needs the tags
// reported or the read answers an empty runbook_id with nothing to say why.
func WebhookTriggerRunRunbookActionObjectType() map[string]attr.Type {
	action := RunRunbookActionObjectType()
	action["runbook_tags"] = types.ListType{ElemType: types.StringType}
	return action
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
		"run_runbook_action": types.ObjectType{AttrTypes: WebhookTriggerRunRunbookActionObjectType()},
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
