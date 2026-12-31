package octopusdeploy_framework

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deployments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/stretchr/testify/assert"
)

func TestFindNewActionByName(t *testing.T) {
	old := deployments.NewDeploymentAction("dup", "Octopus.Script")
	old.Resource = *resources.NewResource()
	old.ID = "old-id"
	created := deployments.NewDeploymentAction("dup", "Octopus.Script")
	created.ID = "new-id"
	other := deployments.NewDeploymentAction("other", "Octopus.Script")
	other.ID = "other-id"
	parent := &deployments.DeploymentStep{Actions: []*deployments.DeploymentAction{old, created, other}}

	// A pre-existing action with the same name must not be claimed as the created one.
	found, exists := findNewActionByName(parent, "dup", map[string]bool{"old-id": true})
	assert.True(t, exists)
	assert.Equal(t, "new-id", found.GetID())

	_, exists = findNewActionByName(&deployments.DeploymentStep{Actions: []*deployments.DeploymentAction{old}}, "dup", map[string]bool{"old-id": true})
	assert.False(t, exists)
}
