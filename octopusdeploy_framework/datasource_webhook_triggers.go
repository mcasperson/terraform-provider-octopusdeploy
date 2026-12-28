package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type webhookTriggersDataSource struct {
	*Config
}

var _ datasource.DataSource = &webhookTriggersDataSource{}
var _ datasource.DataSourceWithConfigure = &webhookTriggersDataSource{}

func NewWebhookTriggersDataSource() datasource.DataSource {
	return &webhookTriggersDataSource{}
}

func (d *webhookTriggersDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.WebhookTriggersDataSourceName)
}

func (d *webhookTriggersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.WebhookTriggerSchema{}.GetDatasourceSchema()
}

func (d *webhookTriggersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *webhookTriggersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.WebhookTriggersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.WebhookTriggersDataSourceName, struct {
		IDs         []string
		Name        string
		PartialName string
		ProjectID   string
	}{ids, name, partialName, data.ProjectID.ValueString()})

	spaceID := resolveTriggerSpaceID(d.Client, data.SpaceID)

	found, err := listWebhookTriggers(d.Client, spaceID, data.ProjectID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load webhook triggers", err.Error())
		return
	}

	matched := filterProjectTriggers(found, ids, name, partialName)
	matched = pageProjectTriggers(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.WebhookTriggersDataSourceName, len(matched))

	elements := make([]attr.Value, 0, len(matched))
	for _, trigger := range matched {
		elements = append(elements, flattenWebhookTriggerForDataSource(trigger))
	}

	data.ID = triggerDataSourceID("Webhook Triggers")
	data.WebhookTriggers = types.ListValueMust(types.ObjectType{AttrTypes: schemas.WebhookTriggerObjectType()}, elements)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// listWebhookTriggers reads the triggers of a project and decodes only the
// webhook ones.
//
// The collection endpoint answers every kind of trigger a project holds, and
// the client library decodes the whole answer as one document: a sibling it
// cannot decode fails the whole read, and it cannot decode a continuous daily
// scheduled trigger whose RunAfter or RunUntil the server answers as a zero
// date without a zone ("0001-01-01T00:00:00.000"), which is what this server
// version does. The raw documents are therefore read first, the filter type of
// each one picks out the webhook triggers, and only those are decoded: a
// project that holds a scheduled trigger alongside its webhook triggers reads
// the webhook triggers instead of failing.
func listWebhookTriggers(client newclient.Client, spaceID string, projectID string) ([]*triggers.ProjectTrigger, error) {
	path := fmt.Sprintf("/api/%s/projects/%s/triggers?skip=0&take=%d", spaceID, projectID, math.MaxInt32)

	collection, err := newclient.Get[struct {
		Items []json.RawMessage `json:"Items"`
	}](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	triggersFound := make([]*triggers.ProjectTrigger, 0, len(collection.Items))
	for _, item := range collection.Items {
		var filterType struct {
			Filter struct {
				FilterType string `json:"FilterType"`
			} `json:"Filter"`
		}
		if err := json.Unmarshal(item, &filterType); err != nil {
			return nil, err
		}
		if filterType.Filter.FilterType != "WebhookFilter" {
			continue
		}

		trigger := new(triggers.ProjectTrigger)
		if err := json.Unmarshal(item, trigger); err != nil {
			return nil, err
		}
		triggersFound = append(triggersFound, trigger)
	}

	return triggersFound, nil
}

// flattenWebhookTriggerForDataSource reports what Octopus holds for one webhook
// trigger, without the secret: the server answers a stored secret as a
// SensitiveValue whose new value is null and whose hint is empty, so there is
// nothing here worth putting in state, and an author who needs to know how the
// trigger authenticates is answered by require_api_key.
func flattenWebhookTriggerForDataSource(trigger *triggers.ProjectTrigger) types.Object {
	requireAPIKey := types.BoolValue(false)
	webhookID := types.StringNull()
	if filter, ok := trigger.Filter.(*filters.WebhookTriggerFilter); ok {
		requireAPIKey = types.BoolValue(filter.RequireAPIKey)
		if filter.WebhookID != "" {
			webhookID = types.StringValue(filter.WebhookID)
		}
	}

	runRunbookAction := types.ObjectNull(schemas.RunRunbookActionObjectType())
	tenantIDs := []string{}
	if action, ok := trigger.Action.(*actions.RunRunbookAction); ok {
		tenantIDs = action.Tenants
		runRunbookAction = util.ObjectValue(schemas.RunRunbookActionObjectType(), map[string]attr.Value{
			"runbook_id":             types.StringValue(action.Runbook),
			"target_environment_ids": flattenTriggerStringList(action.Environments),
		})
	}

	return util.ObjectValue(schemas.WebhookTriggerObjectType(), map[string]attr.Value{
		"id":                 types.StringValue(trigger.GetID()),
		"name":               types.StringValue(trigger.Name),
		"description":        types.StringValue(trigger.Description),
		"space_id":           types.StringValue(trigger.SpaceID),
		"project_id":         types.StringValue(trigger.ProjectID),
		"is_disabled":        types.BoolValue(trigger.IsDisabled),
		"require_api_key":    requireAPIKey,
		"webhook_id":         webhookID,
		"tenant_ids":         flattenTriggerStringList(tenantIDs),
		"run_runbook_action": runRunbookAction,
	})
}
