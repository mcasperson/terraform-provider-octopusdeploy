package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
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

	matched := filterWebhookTriggerDocuments(found, ids, name, partialName)
	matched = pageWebhookTriggerDocuments(matched, data.Skip, data.Take)

	util.DatasourceResultCount(ctx, schemas.WebhookTriggersDataSourceName, len(matched))

	elements := make([]attr.Value, 0, len(matched))
	for _, trigger := range matched {
		elements = append(elements, flattenWebhookTriggerForDataSource(trigger))
	}

	data.ID = triggerDataSourceID("Webhook Triggers")
	data.WebhookTriggers = types.ListValueMust(types.ObjectType{AttrTypes: schemas.WebhookTriggerObjectType()}, elements)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// webhookFilterType is the discriminator the server writes into the Filter of a
// webhook trigger. The filter is what separates the trigger kinds: the action
// type does not, because a webhook trigger and a scheduled trigger both run a
// runbook.
const webhookFilterType = "WebhookFilter"

// runRunbookActionType is the action type of a trigger that runs a runbook.
const runRunbookActionType = "RunRunbook"

// webhookTriggerDocument is a trigger as the server answers it, read as a plain
// document rather than through the typed classes of go-octopusdeploy. The
// library decodes a whole collection through its own action and filter enums
// and refuses the collection when any trigger holds an action type it does not
// model - DeployLatestReleaseToEnvironment, which the server creates and
// answers - so a single unrelated trigger in the project used to fail the read
// of every webhook trigger, and an action or filter type a future server adds
// would do the same. The document keeps the fields this data source reports and
// drops the rest, the stored secret included.
type webhookTriggerDocument struct {
	Id          string                  `json:"Id"`
	Name        string                  `json:"Name"`
	Description string                  `json:"Description"`
	SpaceId     string                  `json:"SpaceId"`
	ProjectId   string                  `json:"ProjectId"`
	IsDisabled  bool                    `json:"IsDisabled"`
	Filter      webhookTriggerFilterDoc `json:"Filter"`
	Action      webhookTriggerActionDoc `json:"Action"`
}

type webhookTriggerFilterDoc struct {
	FilterType    string `json:"FilterType"`
	WebhookId     string `json:"WebhookId"`
	RequireApiKey bool   `json:"RequireApiKey"`
}

type webhookTriggerActionDoc struct {
	ActionType     string   `json:"ActionType"`
	RunbookId      string   `json:"RunbookId"`
	RunbookTags    []string `json:"RunbookTags"`
	EnvironmentIds []string `json:"EnvironmentIds"`
	TenantIds      []string `json:"TenantIds"`
}

type webhookTriggerPage struct {
	Items        []webhookTriggerDocument `json:"Items"`
	TotalResults int                      `json:"TotalResults"`
	Links        webhookTriggerLinks      `json:"Links"`
}

type webhookTriggerLinks struct {
	PageNext string `json:"Page.Next"`
}

// listWebhookTriggers reads every webhook trigger a project holds. The project
// collection endpoint has no query parameter that separates the trigger kinds,
// so the whole project is read and the kind is applied here by the filter
// discriminator. The read asks for the whole collection in one answer - the
// take of the server's own Page.All - and follows a next-page link should a
// server ever cap the take below its own TotalResults rather than drop the rest.
func listWebhookTriggers(client newclient.Client, spaceID string, projectID string) ([]webhookTriggerDocument, error) {
	path := fmt.Sprintf("/api/%s/projects/%s/triggers?skip=0&take=%d", spaceID, projectID, math.MaxInt32)

	page, err := newclient.Get[webhookTriggerPage](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	found := make([]webhookTriggerDocument, 0, len(page.Items))
	for _, item := range page.Items {
		if item.Filter.FilterType == webhookFilterType {
			found = append(found, item)
		}
	}

	for page.Links.PageNext != "" && len(page.Items) < page.TotalResults {
		next, err := newclient.Get[webhookTriggerPage](client.HttpSession(), page.Links.PageNext)
		if err != nil {
			return nil, err
		}
		if len(next.Items) == 0 {
			// The server offered a next page and then answered none; do not spin on it.
			break
		}
		for _, item := range next.Items {
			if item.Filter.FilterType == webhookFilterType {
				found = append(found, item)
			}
		}
		page = next
	}

	return found, nil
}

// filterWebhookTriggerDocuments narrows a result set to the requested ids, exact
// name and partial name. The project collection endpoint has no ids filter and
// no exact name filter, so all three are applied here, the way the server
// applies them: an id without regard to case, an exact name without regard to
// case, and a partial name as a case-insensitive substring.
func filterWebhookTriggerDocuments(found []webhookTriggerDocument, ids []string, name string, partialName string) []webhookTriggerDocument {
	filtered := make([]webhookTriggerDocument, 0, len(found))

	for _, trigger := range found {
		if len(ids) > 0 && !containsIDIgnoringCase(ids, trigger.Id) {
			continue
		}
		if strings.TrimSpace(name) != "" && !strings.EqualFold(trigger.Name, name) {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(trigger.Name), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, trigger)
	}

	return filtered
}

// containsIDIgnoringCase reports whether an id matches any of the requested
// ones. Octopus resolves a trigger ID without regard to case, so a configuration
// that spells the ID differently still names the trigger.
func containsIDIgnoringCase(ids []string, id string) bool {
	for _, candidate := range ids {
		if strings.EqualFold(candidate, id) {
			return true
		}
	}

	return false
}

// pageWebhookTriggerDocuments applies skip and take to the filtered result set,
// the way the server applies them to its own answers. An attribute the
// configuration leaves out is not a page at all and reports the whole collection;
// an explicit take of 0 asks for no items, as it does on the server.
func pageWebhookTriggerDocuments(found []webhookTriggerDocument, skip, take types.Int64) []webhookTriggerDocument {
	if !skip.IsNull() && !skip.IsUnknown() && skip.ValueInt64() > 0 {
		if skip.ValueInt64() >= int64(len(found)) {
			return []webhookTriggerDocument{}
		}
		found = found[skip.ValueInt64():]
	}
	if !take.IsNull() && !take.IsUnknown() && take.ValueInt64() < int64(len(found)) {
		found = found[:take.ValueInt64()]
	}

	return found
}

// flattenWebhookTriggerForDataSource reports what Octopus holds for one webhook
// trigger, without the secret: the server answers a stored secret as a
// SensitiveValue whose new value is null and whose hint is empty, so there is
// nothing here worth putting in state, and an author who needs to know how the
// trigger authenticates is answered by require_api_key. The document carries no
// secret field at all, so the mapping cannot reach for one by accident.
func flattenWebhookTriggerForDataSource(trigger webhookTriggerDocument) types.Object {
	webhookID := types.StringNull()
	if trigger.Filter.WebhookId != "" {
		webhookID = types.StringValue(trigger.Filter.WebhookId)
	}

	// A webhook trigger selects the runbook it runs either by ID or by tags, and
	// the two are mutually exclusive: the client library models only the ID, so a
	// trigger scoped by tags used to report an empty runbook_id with nothing to
	// say why.
	runRunbookAction := types.ObjectNull(schemas.WebhookTriggerRunRunbookActionObjectType())
	if trigger.Action.ActionType == runRunbookActionType {
		runRunbookAction = util.ObjectValue(schemas.WebhookTriggerRunRunbookActionObjectType(), map[string]attr.Value{
			"runbook_id":             types.StringValue(trigger.Action.RunbookId),
			"runbook_tags":           flattenTriggerStringList(trigger.Action.RunbookTags),
			"target_environment_ids": flattenTriggerStringList(trigger.Action.EnvironmentIds),
		})
	}

	return util.ObjectValue(schemas.WebhookTriggerObjectType(), map[string]attr.Value{
		"id":                 types.StringValue(trigger.Id),
		"name":               types.StringValue(trigger.Name),
		"description":        types.StringValue(trigger.Description),
		"space_id":           types.StringValue(trigger.SpaceId),
		"project_id":         types.StringValue(trigger.ProjectId),
		"is_disabled":        types.BoolValue(trigger.IsDisabled),
		"require_api_key":    types.BoolValue(trigger.Filter.RequireApiKey),
		"webhook_id":         webhookID,
		"tenant_ids":         flattenTriggerStringList(trigger.Action.TenantIds),
		"run_runbook_action": runRunbookAction,
	})
}
