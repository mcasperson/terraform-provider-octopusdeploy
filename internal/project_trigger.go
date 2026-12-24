package internal

import (
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
)

const projectTriggerTemplate = "/api/{spaceId}/projecttriggers/{id}"

// projectTriggerUpdate sends the description even when it is empty. Octopus keeps
// the stored description when a request leaves it out, and the client leaves an
// empty one out.
type projectTriggerUpdate struct {
	*triggers.ProjectTrigger
	Action      any    `json:"Action"`
	Description string `json:"Description"`
}

// runRunbookActionUpdate carries the values of the prompted variables of the
// runbook, which the client does not know. Octopus clears them when a request
// leaves them out.
type runRunbookActionUpdate struct {
	*actions.RunRunbookAction
	FormValues map[string]string `json:"FormValues"`
}

type storedProjectTrigger struct {
	Action struct {
		RunbookID  string            `json:"RunbookId"`
		FormValues map[string]string `json:"FormValues"`
	} `json:"Action"`
}

// UpdateProjectTrigger updates a trigger without losing what the client library
// leaves out of the request.
func UpdateProjectTrigger(client newclient.Client, trigger *triggers.ProjectTrigger) (*triggers.ProjectTrigger, error) {
	update := projectTriggerUpdate{ProjectTrigger: trigger, Action: trigger.Action, Description: trigger.Description}

	if action, ok := trigger.Action.(*actions.RunRunbookAction); ok {
		stored, err := newclient.GetByID[storedProjectTrigger](client, projectTriggerTemplate, trigger.SpaceID, trigger.GetID())
		if err != nil {
			return nil, err
		}
		// The values belong to the variables of one runbook.
		if strings.EqualFold(stored.Action.RunbookID, action.Runbook) {
			update.Action = runRunbookActionUpdate{RunRunbookAction: action, FormValues: stored.Action.FormValues}
		}
	}

	return newclient.Update[triggers.ProjectTrigger](client, projectTriggerTemplate, trigger.SpaceID, trigger.GetID(), update)
}
