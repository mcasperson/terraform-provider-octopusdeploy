package octopusdeploy

import (
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/go-cty/cty"
	"github.com/stretchr/testify/assert"
)

func TestValidateTargetWorkerPoolID(t *testing.T) {
	for _, valid := range []string{"", "WorkerPools-1", "workerpools-120"} {
		assert.Empty(t, validateTargetWorkerPoolID(valid, cty.Path{}), "%q", valid)
	}
	for _, invalid := range []string{" ", " WorkerPools-1", "WorkerPools-1\n", "WorkerPools-01", "WorkerPools-", "Default Worker Pool", "all", "../machines/Machines-1", "WorkerPools-1?a=b", "WorkerPools-1/../WorkerPools-2"} {
		assert.True(t, validateTargetWorkerPoolID(invalid, cty.Path{}).HasError(), "%q", invalid)
	}
}

func TestWarnAboutRemovedWorkerPool(t *testing.T) {
	target := func(workerPoolID string) *machines.DeploymentTarget {
		endpoint := machines.NewCloudRegionEndpoint()
		endpoint.DefaultWorkerPoolID = workerPoolID
		return machines.NewDeploymentTarget("test", endpoint, nil, nil)
	}
	assert.Len(t, warnAboutRemovedWorkerPool(target(""), target("WorkerPools-2")), 1)
	assert.Empty(t, warnAboutRemovedWorkerPool(target("WorkerPools-3"), target("WorkerPools-2")))
	assert.Empty(t, warnAboutRemovedWorkerPool(target(""), target("")))
	assert.Empty(t, warnAboutRemovedWorkerPool(target(""), target(" ")), "a blank pool is no pool")
}

// The guards are for configurations. The data source shares the schema.
func TestCloudRegionDataSourceSchemaHasNoGuards(t *testing.T) {
	attribute := getCloudRegionDeploymentTargetSchema()["default_worker_pool_id"]
	assert.Nil(t, attribute.ValidateDiagFunc)
	assert.Nil(t, attribute.DiffSuppressFunc)
	assert.NoError(t, resourceCloudRegionDeploymentTarget().InternalValidate(nil, true))
	assert.NoError(t, dataSourceCloudRegionDeploymentTargets().InternalValidate(nil, false))
}
