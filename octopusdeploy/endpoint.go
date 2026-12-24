package octopusdeploy

import (
	"net/url"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// deploymentTargetEndpoint returns the endpoint of a target, or an error when the
// target is of another kind than the resource manages. Every kind shares one
// collection, so an imported ID can name any of them.
func deploymentTargetEndpoint[T machines.IEndpoint](deploymentTarget *machines.DeploymentTarget) (*machines.EndpointResource, error) {
	endpoint, err := internal.AsEndpoint[T](deploymentTarget.GetID(), deploymentTarget.Endpoint)
	if err != nil {
		return nil, err
	}
	return machines.ToEndpointResource(endpoint)
}

// endpointResourceOrEmpty returns the endpoint of a target in a list. The client
// answers no endpoint for a communication style it does not know, and one such
// target must not hide the others.
func endpointResourceOrEmpty(endpoint machines.IEndpoint) *machines.EndpointResource {
	endpointResource, err := machines.ToEndpointResource(endpoint)
	if err != nil || endpointResource == nil {
		return &machines.EndpointResource{}
	}
	return endpointResource
}

// urlString returns an empty string for a URL that Octopus did not answer.
func urlString(u *url.URL) string {
	if u == nil {
		return ""
	}
	return u.String()
}

// firstBlock returns the values of a block that can be written once. SDK v2 passes
// nil for a block whose values are all empty, so read the values with blockValue.
func firstBlock(values interface{}) map[string]interface{} {
	switch typed := values.(type) {
	case []interface{}:
		if len(typed) == 0 {
			return nil
		}
		block, _ := typed[0].(map[string]interface{})
		return block
	case *schema.Set:
		return firstBlock(typed.List())
	}
	return nil
}

// blockValue returns the zero value for an attribute that the block does not hold.
func blockValue[T any](block map[string]interface{}, name string) T {
	value, _ := block[name].(T)
	return value
}
