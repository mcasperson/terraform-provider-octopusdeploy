package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/subscriptions"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var teamsChannelAttrTypes = map[string]attr.Type{
	"id":          types.StringType,
	"type":        types.StringType,
	"name":        types.StringType,
	"webhook_url": types.StringType,
	"channel_id":  types.StringType,
	"team_id":     types.StringType,
	"team_name":   types.StringType,
}

type subscriptionModel struct {
	Name                          types.String                        `tfsdk:"name"`
	SpaceID                       types.String                        `tfsdk:"space_id"`
	IsDisabled                    types.Bool                          `tfsdk:"is_disabled"`
	EventNotificationSubscription *eventNotificationSubscriptionModel `tfsdk:"event_notification_subscription"`
	schemas.ResourceModel
}

type eventNotificationSubscriptionModel struct {
	Filter                     *subscriptionFilterModel `tfsdk:"filter"`
	EmailTeams                 types.Set                `tfsdk:"email_teams"`
	EmailFrequencyPeriod       types.String             `tfsdk:"email_frequency_period"`
	EmailPriority              types.String             `tfsdk:"email_priority"`
	EmailShowDatesInTimeZoneId types.String             `tfsdk:"email_show_dates_in_timezone_id"`
	WebhookURI                 types.String             `tfsdk:"webhook_uri"`
	WebhookTeams               types.Set                `tfsdk:"webhook_teams"`
	WebhookTimeout             types.String             `tfsdk:"webhook_timeout"`
	WebhookHeaderKey           types.String             `tfsdk:"webhook_header_key"`
	WebhookHeaderValue         types.String             `tfsdk:"webhook_header_value"`
	SlackChannelIds            types.List               `tfsdk:"slack_channel_ids"`
	SlackChannelNames          types.List               `tfsdk:"slack_channel_names"`
	SlackFrequencyPeriod       types.String             `tfsdk:"slack_frequency_period"`
	// Deprecated and ignored; not mapped to the API. Preserved from config/state so existing configs don't drift.
	SlackDigestFormat    types.String `tfsdk:"slack_digest_format"`
	TeamsChannels        types.List   `tfsdk:"teams_channels"`
	TeamsFrequencyPeriod types.String `tfsdk:"teams_frequency_period"`
}

type subscriptionFilterModel struct {
	Users           types.List `tfsdk:"users"`
	Projects        types.List `tfsdk:"projects"`
	ProjectGroups   types.List `tfsdk:"project_groups"`
	Environments    types.List `tfsdk:"environments"`
	EventGroups     types.List `tfsdk:"event_groups"`
	EventCategories types.List `tfsdk:"event_categories"`
	EventAgents     types.List `tfsdk:"event_agents"`
	Tenants         types.List `tfsdk:"tenants"`
	Tags            types.List `tfsdk:"tags"`
	DocumentTypes   types.List `tfsdk:"document_types"`
}

type subscriptionResource struct {
	*Config
}

var _ resource.Resource = &subscriptionResource{}
var _ resource.ResourceWithImportState = &subscriptionResource{}
var _ resource.ResourceWithModifyPlan = &subscriptionResource{}

func NewSubscriptionResource() resource.Resource {
	return &subscriptionResource{}
}

func (r *subscriptionResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.SubscriptionResourceName)
}

func (r *subscriptionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.SubscriptionSchema{}.GetResourceSchema()
}

func (r *subscriptionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *subscriptionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Accept a bare ID (the space comes from the provider configuration) or
	// "space_id:id" for a subscription in another space, since Read resolves
	// the subscription through the space recorded in state.
	idParts := strings.Split(req.ID, ":")
	valid := len(idParts) == 1 || len(idParts) == 2
	for _, part := range idParts {
		valid = valid && strings.TrimSpace(part) != ""
	}
	if !valid {
		resp.Diagnostics.AddError(
			"unexpected import identifier",
			"Subscription import must be in the form of ID (e.g. Subscriptions-62), or SpaceID:ID (e.g. Spaces-2:Subscriptions-62) for a subscription outside the space of the provider.")
		return
	}
	if len(idParts) == 2 {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), idParts[0])...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), idParts[len(idParts)-1])...)
}

func (r *subscriptionResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan subscriptionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || plan.EventNotificationSubscription == nil {
		return
	}
	n := plan.EventNotificationSubscription

	// Octopus refuses a subscription with no destination. webhook_teams alone
	// does not count (it needs a webhook_uri); slack_channel_names alone
	// does not count either.
	hasDestination := false
	if !n.WebhookURI.IsNull() && !n.WebhookURI.IsUnknown() && strings.TrimSpace(n.WebhookURI.ValueString()) != "" {
		hasDestination = true
	}
	if !n.EmailTeams.IsNull() && !n.EmailTeams.IsUnknown() && len(n.EmailTeams.Elements()) > 0 {
		hasDestination = true
	}
	if !n.SlackChannelIds.IsNull() && !n.SlackChannelIds.IsUnknown() && len(n.SlackChannelIds.Elements()) > 0 {
		hasDestination = true
	}
	if !n.TeamsChannels.IsNull() && !n.TeamsChannels.IsUnknown() && len(n.TeamsChannels.Elements()) > 0 {
		hasDestination = true
	}
	if !hasDestination {
		resp.Diagnostics.AddError("subscription needs at least one destination",
			"Set at least one of email_teams, webhook_uri, slack_channel_ids or teams_channels; Octopus refuses a subscription with no destination.")
	}

	// Values still unknown at plan time (references to resources not yet
	// created) must not be judged: the helpers below return "" for them.
	knownList := func(list types.List) ([]string, bool) {
		if list.IsNull() || list.IsUnknown() {
			return nil, false
		}
		values := make([]string, 0, len(list.Elements()))
		for _, elem := range list.Elements() {
			s, ok := elem.(types.String)
			if !ok || s.IsUnknown() {
				return nil, false
			}
			values = append(values, s.ValueString())
		}
		return values, true
	}
	knownSet := func(set types.Set) ([]string, bool) {
		if set.IsNull() || set.IsUnknown() {
			return nil, false
		}
		values := make([]string, 0, len(set.Elements()))
		for _, elem := range set.Elements() {
			s, ok := elem.(types.String)
			if !ok || s.IsUnknown() {
				return nil, false
			}
			values = append(values, s.ValueString())
		}
		return values, true
	}
	checkMembers := func(label string, values []string) {
		seen := map[string]bool{}
		for _, v := range values {
			if strings.TrimSpace(v) == "" {
				resp.Diagnostics.AddError("blank "+label, fmt.Sprintf("The %s list must not contain blank or whitespace-only entries.", label))
			}
			if seen[v] {
				resp.Diagnostics.AddError("duplicate "+label, fmt.Sprintf("The %s list contains %q more than once; Octopus deduplicates it, so state would never match the configuration.", label, v))
			}
			seen[v] = true
		}
	}
	if values, ok := knownSet(n.EmailTeams); ok {
		checkMembers("email_teams", values)
	}
	if values, ok := knownSet(n.WebhookTeams); ok {
		checkMembers("webhook_teams", values)
	}
	var slackIDs, slackNames []string
	slackIDsKnown := false
	if values, ok := knownList(n.SlackChannelIds); ok {
		slackIDs, slackIDsKnown = values, true
		checkMembers("slack_channel_ids", slackIDs)
	}
	if values, ok := knownList(n.SlackChannelNames); ok {
		slackNames = values
		checkMembers("slack_channel_names", slackNames)
		if slackIDsKnown && len(slackNames) != len(slackIDs) {
			resp.Diagnostics.AddError("slack_channel_names length mismatch",
				"slack_channel_names must have the same number of entries as slack_channel_ids; names are paired with channel IDs by position.")
		}
	}
	if n.Filter != nil {
		for _, f := range []struct {
			label string
			list  types.List
		}{
			{"filter.users", n.Filter.Users}, {"filter.projects", n.Filter.Projects},
			{"filter.project_groups", n.Filter.ProjectGroups}, {"filter.environments", n.Filter.Environments},
			{"filter.event_groups", n.Filter.EventGroups}, {"filter.event_categories", n.Filter.EventCategories},
			{"filter.event_agents", n.Filter.EventAgents}, {"filter.tenants", n.Filter.Tenants},
			{"filter.tags", n.Filter.Tags}, {"filter.document_types", n.Filter.DocumentTypes},
		} {
			if values, ok := knownList(f.list); ok {
				checkMembers(f.label, values)
			}
		}
	}
	if !n.TeamsChannels.IsNull() && !n.TeamsChannels.IsUnknown() {
		seenIDs := map[string]bool{}
		for _, elem := range n.TeamsChannels.Elements() {
			if elem.IsUnknown() {
				continue
			}
			attrs := elem.(types.Object).Attributes()
			get := func(key string) (string, bool) {
				s, ok := attrs[key].(types.String)
				return s.ValueString(), ok && !s.IsNull() && !s.IsUnknown()
			}
			id, idKnown := get("id")
			name, nameKnown := get("name")
			typ, _ := get("type")
			if idKnown && strings.TrimSpace(id) == "" {
				resp.Diagnostics.AddError("blank teams_channels id", "Every teams_channels entry needs a non-blank id.")
			}
			if idKnown && seenIDs[id] {
				resp.Diagnostics.AddError("duplicate teams_channels id", fmt.Sprintf("teams_channels id %q is used more than once; Octopus requires unique ids.", id))
			}
			seenIDs[id] = true
			if nameKnown && strings.TrimSpace(name) == "" {
				resp.Diagnostics.AddError("blank teams_channels name", "Every teams_channels entry needs a non-blank name.")
			}
			switch typ {
			case "Webhook":
				raw, known := get("webhook_url")
				u, err := url.Parse(raw)
				if !known || strings.TrimSpace(raw) == "" || err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
					resp.Diagnostics.AddError("Webhook teams channel needs a webhook_url",
						fmt.Sprintf("teams_channels entry %q has type Webhook but no valid http(s) webhook_url.", id))
				}
			case "AppChannel":
				for _, key := range []string{"channel_id", "team_id", "team_name"} {
					v, known := get(key)
					if !known || strings.TrimSpace(v) == "" {
						resp.Diagnostics.AddError("AppChannel teams channel is incomplete",
							fmt.Sprintf("teams_channels entry %q has type AppChannel but %s is not set; Octopus accepts it but never delivers to the channel.", id, key))
					}
				}
			}
		}
	}
}

func (r *subscriptionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var plan subscriptionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := subscriptions.Add(r.Config.Client, plan.SpaceID.ValueString(), expandSubscription(&plan))
	if err != nil {
		resp.Diagnostics.AddError("error creating subscription", err.Error())
		return
	}

	if err := flattenSubscription(created, &plan); err != nil {
		recordCreatedEntity(ctx, resp, created.ID, created.SpaceID)
		resp.Diagnostics.AddError("error creating subscription", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *subscriptionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var state subscriptionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	subscription, err := subscriptions.GetByID(r.Config.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "subscription"); err != nil {
			resp.Diagnostics.AddError("error reading subscription", err.Error())
		}
		return
	}

	if err := flattenSubscription(subscription, &state); err != nil {
		resp.Diagnostics.AddError("error reading subscription", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *subscriptionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var plan subscriptionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updated, err := subscriptions.Update(r.Config.Client, plan.SpaceID.ValueString(), expandSubscription(&plan))
	if err != nil {
		resp.Diagnostics.AddError("error updating subscription", err.Error())
		return
	}

	if err := flattenSubscription(updated, &plan); err != nil {
		resp.Diagnostics.AddError("error updating subscription", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *subscriptionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var state subscriptionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := subscriptions.DeleteByID(r.Config.Client, state.SpaceID.ValueString(), state.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("error deleting subscription", err.Error())
		return
	}

	resp.State.RemoveResource(ctx)
}

func expandSubscription(model *subscriptionModel) *subscriptions.Subscription {
	n := model.EventNotificationSubscription

	s := subscriptions.NewSubscription(model.Name.ValueString())
	s.ID = model.ID.ValueString()
	s.SpaceID = model.SpaceID.ValueString()
	s.IsDisabled = model.IsDisabled.ValueBool()
	s.Type = "Event"

	s.EventNotificationSubscription.EmailFrequencyPeriod = n.EmailFrequencyPeriod.ValueString()
	s.EventNotificationSubscription.EmailPriority = n.EmailPriority.ValueString()
	s.EventNotificationSubscription.EmailShowDatesInTimeZoneId = n.EmailShowDatesInTimeZoneId.ValueString()
	s.EventNotificationSubscription.WebhookURI = n.WebhookURI.ValueString()
	s.EventNotificationSubscription.WebhookTimeout = n.WebhookTimeout.ValueString()
	s.EventNotificationSubscription.WebhookHeaderKey = n.WebhookHeaderKey.ValueString()
	s.EventNotificationSubscription.WebhookHeaderValue = n.WebhookHeaderValue.ValueString()
	s.EventNotificationSubscription.SlackChannelIds = util.ExpandStringList(n.SlackChannelIds)
	s.EventNotificationSubscription.SlackChannelNames = util.ExpandStringList(n.SlackChannelNames)
	s.EventNotificationSubscription.SlackFrequencyPeriod = n.SlackFrequencyPeriod.ValueString()
	s.EventNotificationSubscription.TeamsChannels = expandTeamsChannels(n.TeamsChannels)
	s.EventNotificationSubscription.TeamsFrequencyPeriod = n.TeamsFrequencyPeriod.ValueString()
	s.EventNotificationSubscription.EmailTeams = util.ExpandStringSet(n.EmailTeams)
	s.EventNotificationSubscription.WebhookTeams = util.ExpandStringSet(n.WebhookTeams)
	s.EventNotificationSubscription.Filter = expandSubscriptionFilter(n.Filter)

	return s
}

func expandSubscriptionFilter(model *subscriptionFilterModel) *subscriptions.EventNotificationSubscriptionFilter {
	if model == nil {
		return nil
	}

	return &subscriptions.EventNotificationSubscriptionFilter{
		Users:           util.ExpandStringList(model.Users),
		Projects:        util.ExpandStringList(model.Projects),
		ProjectGroups:   util.ExpandStringList(model.ProjectGroups),
		Environments:    util.ExpandStringList(model.Environments),
		EventGroups:     util.ExpandStringList(model.EventGroups),
		EventCategories: util.ExpandStringList(model.EventCategories),
		EventAgents:     util.ExpandStringList(model.EventAgents),
		Tenants:         util.ExpandStringList(model.Tenants),
		Tags:            util.ExpandStringList(model.Tags),
		DocumentTypes:   util.ExpandStringList(model.DocumentTypes),
	}
}

func flattenSubscription(api *subscriptions.Subscription, model *subscriptionModel) error {
	if api.EventNotificationSubscription == nil {
		return fmt.Errorf("Octopus answered subscription '%s' without its event notification settings", api.ID)
	}

	model.ID = types.StringValue(api.ID)
	model.Name = types.StringValue(api.Name)
	model.SpaceID = types.StringValue(api.SpaceID)
	model.IsDisabled = types.BoolValue(api.IsDisabled)

	if model.EventNotificationSubscription == nil {
		model.EventNotificationSubscription = &eventNotificationSubscriptionModel{}
	}

	n := model.EventNotificationSubscription
	apiN := api.EventNotificationSubscription

	// Optional+Computed fields: always take the API value (defaults ensure they're never empty).
	n.EmailFrequencyPeriod = types.StringValue(apiN.EmailFrequencyPeriod)
	n.EmailPriority = types.StringValue(apiN.EmailPriority)
	// Octopus answers "" when no timezone was stored; keep the configured
	// value (the schema default) instead of writing "" into state.
	if apiN.EmailShowDatesInTimeZoneId != "" {
		n.EmailShowDatesInTimeZoneId = types.StringValue(apiN.EmailShowDatesInTimeZoneId)
	}
	n.WebhookTimeout = types.StringValue(apiN.WebhookTimeout)
	n.SlackFrequencyPeriod = types.StringValue(apiN.SlackFrequencyPeriod)
	n.SlackChannelIds = util.FlattenStringList(apiN.SlackChannelIds)
	n.SlackChannelNames = util.FlattenStringList(apiN.SlackChannelNames)
	n.TeamsFrequencyPeriod = types.StringValue(apiN.TeamsFrequencyPeriod)
	n.TeamsChannels = flattenTeamsChannels(apiN.TeamsChannels, n.TeamsChannels)

	// Optional-only fields: the API returns "" when unset. Preserve null in state so the
	// plan value (null) stays consistent; only store a value when the API returned one.
	n.WebhookURI = util.StringOrNull(apiN.WebhookURI)
	n.WebhookHeaderKey = util.StringOrNull(apiN.WebhookHeaderKey)
	// webhook_header_value is sensitive and write-only: the API never echoes it back,
	// so we always preserve the value from config/state rather than overwriting with "".

	n.EmailTeams = util.FlattenStringSet(apiN.EmailTeams, n.EmailTeams)
	n.WebhookTeams = util.FlattenStringSet(apiN.WebhookTeams, n.WebhookTeams)
	n.Filter = flattenSubscriptionFilter(apiN.Filter, n.Filter)
	return nil
}

func expandTeamsChannels(list types.List) []subscriptions.TeamsChannelSubscriptionTarget {
	if list.IsNull() || list.IsUnknown() {
		return []subscriptions.TeamsChannelSubscriptionTarget{}
	}
	result := make([]subscriptions.TeamsChannelSubscriptionTarget, 0, len(list.Elements()))
	for _, elem := range list.Elements() {
		attrs := elem.(types.Object).Attributes()
		t := subscriptions.TeamsChannelSubscriptionTarget{
			Id:   attrs["id"].(types.String).ValueString(),
			Type: attrs["type"].(types.String).ValueString(),
			Name: attrs["name"].(types.String).ValueString(),
		}
		if u := attrs["webhook_url"].(types.String); !u.IsNull() && !u.IsUnknown() {
			t.WebhookUrl = core.NewSensitiveValue(u.ValueString())
		}
		if v := attrs["channel_id"].(types.String); !v.IsNull() && !v.IsUnknown() {
			s := v.ValueString()
			t.ChannelId = &s
		}
		if v := attrs["team_id"].(types.String); !v.IsNull() && !v.IsUnknown() {
			s := v.ValueString()
			t.TeamId = &s
		}
		if v := attrs["team_name"].(types.String); !v.IsNull() && !v.IsUnknown() {
			s := v.ValueString()
			t.TeamName = &s
		}
		result = append(result, t)
	}
	return result
}

func flattenTeamsChannels(api []subscriptions.TeamsChannelSubscriptionTarget, existing types.List) types.List {
	if len(api) == 0 {
		if existing.IsNull() || existing.IsUnknown() {
			return types.ListNull(types.ObjectType{AttrTypes: teamsChannelAttrTypes})
		}
		return types.ListValueMust(types.ObjectType{AttrTypes: teamsChannelAttrTypes}, []attr.Value{})
	}

	// WebhookUrl is write-only: the API never returns it. Preserve existing values from state by id.
	type existingState struct {
		webhookURL string
	}
	existingByID := map[string]existingState{}
	if !existing.IsNull() && !existing.IsUnknown() {
		for _, elem := range existing.Elements() {
			attrs := elem.(types.Object).Attributes()
			id := attrs["id"].(types.String).ValueString()
			s := existingState{}
			if u, ok := attrs["webhook_url"].(types.String); ok && !u.IsNull() {
				s.webhookURL = u.ValueString()
			}
			existingByID[id] = s
		}
	}

	elements := make([]attr.Value, 0, len(api))
	for _, w := range api {
		urlValue := types.StringNull()
		if s, ok := existingByID[w.Id]; ok && s.webhookURL != "" {
			urlValue = types.StringValue(s.webhookURL)
		}
		channelType := w.Type
		if channelType == "" {
			channelType = "Webhook"
		}
		channelIDValue := types.StringNull()
		if w.ChannelId != nil {
			channelIDValue = types.StringValue(*w.ChannelId)
		}
		teamIDValue := types.StringNull()
		if w.TeamId != nil {
			teamIDValue = types.StringValue(*w.TeamId)
		}
		teamNameValue := types.StringNull()
		if w.TeamName != nil {
			teamNameValue = types.StringValue(*w.TeamName)
		}
		elements = append(elements, util.ObjectValue(teamsChannelAttrTypes, map[string]attr.Value{
			"id":          types.StringValue(w.Id),
			"type":        types.StringValue(channelType),
			"name":        types.StringValue(w.Name),
			"webhook_url": urlValue,
			"channel_id":  channelIDValue,
			"team_id":     teamIDValue,
			"team_name":   teamNameValue,
		}))
	}
	return types.ListValueMust(types.ObjectType{AttrTypes: teamsChannelAttrTypes}, elements)
}

func flattenSubscriptionFilter(api *subscriptions.EventNotificationSubscriptionFilter, existing *subscriptionFilterModel) *subscriptionFilterModel {
	if api == nil {
		return existing
	}

	allEmpty := len(api.Users) == 0 &&
		len(api.Projects) == 0 &&
		len(api.ProjectGroups) == 0 &&
		len(api.Environments) == 0 &&
		len(api.EventGroups) == 0 &&
		len(api.EventCategories) == 0 &&
		len(api.EventAgents) == 0 &&
		len(api.Tenants) == 0 &&
		len(api.Tags) == 0 &&
		len(api.DocumentTypes) == 0

	if allEmpty && existing == nil {
		return nil
	}

	if existing == nil {
		existing = &subscriptionFilterModel{}
	}

	existing.Users = util.FlattenStringList(api.Users)
	existing.Projects = util.FlattenStringList(api.Projects)
	existing.ProjectGroups = util.FlattenStringList(api.ProjectGroups)
	existing.Environments = util.FlattenStringList(api.Environments)
	existing.EventGroups = util.FlattenStringList(api.EventGroups)
	existing.EventCategories = util.FlattenStringList(api.EventCategories)
	existing.EventAgents = util.FlattenStringList(api.EventAgents)
	existing.Tenants = util.FlattenStringList(api.Tenants)
	existing.Tags = util.FlattenStringList(api.Tags)
	existing.DocumentTypes = util.FlattenStringList(api.DocumentTypes)

	return existing
}
