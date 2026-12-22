package octopusdeploy_framework

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// projectTriggerKind separates the trigger documents a project holds.
//
// The action type does not distinguish them: a Git trigger and an external feed
// create release trigger both create a release, and a webhook trigger and a
// scheduled runbook trigger both run a runbook. The filter is the discriminator,
// so each kind is identified by the filter type Octopus answers for it.
type projectTriggerKind int

const (
	projectTriggerKindGit projectTriggerKind = iota
	projectTriggerKindWebhook
	projectTriggerKindExternalFeed
	projectTriggerKindDeploymentTarget
	projectTriggerKindScheduled
)

func (k projectTriggerKind) matches(trigger *triggers.ProjectTrigger) bool {
	if trigger == nil {
		return false
	}

	switch k {
	case projectTriggerKindGit:
		_, ok := trigger.Filter.(*filters.GitTriggerFilter)
		return ok
	case projectTriggerKindWebhook:
		_, ok := trigger.Filter.(*filters.WebhookTriggerFilter)
		return ok
	case projectTriggerKindExternalFeed:
		_, ok := trigger.Filter.(*filters.FeedTriggerFilter)
		return ok
	case projectTriggerKindDeploymentTarget:
		_, ok := trigger.Filter.(*filters.DeploymentTargetFilter)
		return ok
	case projectTriggerKindScheduled:
		switch trigger.Filter.(type) {
		case *filters.OnceDailyScheduledTriggerFilter,
			*filters.ContinuousDailyScheduledTriggerFilter,
			*filters.DaysPerMonthScheduledTriggerFilter,
			*filters.CronScheduledTriggerFilter:
			return true
		}

		return false
	}

	return false
}

// resolveTriggerSpaceID reports the space a trigger read runs in, falling back
// to the space the provider is configured with, which is how the trigger
// resources pick a space too.
func resolveTriggerSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

// listProjectTriggers reads every trigger of every kind that a project holds.
//
// The collection endpoint is templated {?skip,take,partialName,triggerActionType,
// triggerActionCategory,runbooks,runbookTags}, but no query parameter separates
// the kinds the way the provider does, so the whole project is read and the kind
// is applied afterwards by projectTriggerKind.
func listProjectTriggers(client newclient.Client, spaceID string, projectID string) ([]*triggers.ProjectTrigger, error) {
	path := fmt.Sprintf("/api/%s/projects/%s/triggers?skip=0&take=%d", spaceID, projectID, math.MaxInt32)

	response, err := newclient.Get[resources.Resources[*triggers.ProjectTrigger]](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	return response.Items, nil
}

// selectProjectTriggers narrows a result set to one kind of trigger.
func selectProjectTriggers(found []*triggers.ProjectTrigger, kind projectTriggerKind) []*triggers.ProjectTrigger {
	filtered := make([]*triggers.ProjectTrigger, 0, len(found))

	for _, trigger := range found {
		if kind.matches(trigger) {
			filtered = append(filtered, trigger)
		}
	}

	return filtered
}

// filterProjectTriggers narrows a result set to the requested ids, exact name
// and partial name. Those three filters are applied by the provider: the
// project collection endpoint has a partial name filter but no ids filter and no
// exact name filter, and applying all three here keeps one code path.
func filterProjectTriggers(found []*triggers.ProjectTrigger, ids []string, name string, partialName string) []*triggers.ProjectTrigger {
	filtered := make([]*triggers.ProjectTrigger, 0, len(found))

	for _, trigger := range found {
		if len(ids) > 0 && !slices.Contains(ids, trigger.GetID()) {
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

// pageProjectTriggers applies skip and take to a result set that was filtered
// locally, matching the way the server applies them after its own filters. The
// project collection endpoint answers in name order, which is what makes the
// window stable.
func pageProjectTriggers(found []*triggers.ProjectTrigger, skip int64, take int64) []*triggers.ProjectTrigger {
	if skip >= int64(len(found)) {
		return []*triggers.ProjectTrigger{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}

// flattenTriggerStringList reports a collection of ids of a trigger as a list.
// Octopus omits these collections when they are empty, which decodes as nil, so
// the empty case becomes an empty list rather than a null one: an author then
// sees a change in the number of elements when a trigger gains its first member.
func flattenTriggerStringList(values []string) types.List {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}

	return types.ListValueMust(types.StringType, elements)
}

// triggerID builds the synthetic id of a data source read, which Terraform
// requires even though the read is defined by its filters.
func triggerDataSourceID(kind string) types.String {
	return types.StringValue(kind + " " + time.Now().UTC().String())
}
