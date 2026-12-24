package internal

import (
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/platformhubaccounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
)

// Octopus keeps every type of account in one collection, and does the same for
// Platform Hub accounts, feeds, worker pools and machines. An import can therefore name an entity
// of a type the resource does not manage, and the client answers it without an
// error. Asserting the type without checking it crashes the provider.

// AsAccount returns the account as the type the resource manages, or an error
// that names the type it has instead.
func AsAccount[T accounts.IAccount](account accounts.IAccount) (T, error) {
	typed, ok := account.(T)
	if !ok {
		if account == nil {
			return typed, fmt.Errorf("Octopus answered with an account of a type this provider does not know")
		}
		return typed, fmt.Errorf("account %s is a %s account, which this resource cannot manage", account.GetID(), account.GetAccountType())
	}
	return typed, nil
}

// AsPlatformHubAccount does the same as AsAccount for a Platform Hub account.
func AsPlatformHubAccount[T platformhubaccounts.IPlatformHubAccount](account platformhubaccounts.IPlatformHubAccount) (T, error) {
	typed, ok := account.(T)
	if !ok {
		if account == nil {
			return typed, fmt.Errorf("Octopus answered with a Platform Hub account of a type this provider does not know")
		}
		return typed, fmt.Errorf("Platform Hub account %s is a %s account, which this resource cannot manage", account.GetID(), account.GetAccountType())
	}
	return typed, nil
}

// AsWorkerPool does the same as AsAccount for a worker pool.
func AsWorkerPool[T workerpools.IWorkerPool](workerPool workerpools.IWorkerPool) (T, error) {
	typed, ok := workerPool.(T)
	if !ok {
		if workerPool == nil {
			return typed, fmt.Errorf("Octopus answered with a worker pool of a type this provider does not know")
		}
		return typed, fmt.Errorf("worker pool %s is a %s, which this resource cannot manage", workerPool.GetID(), workerPool.GetWorkerPoolType())
	}
	return typed, nil
}

// AsFeed does the same as AsAccount for a feed.
func AsFeed[T feeds.IFeed](feed feeds.IFeed) (T, error) {
	typed, ok := feed.(T)
	if !ok {
		if feed == nil {
			return typed, fmt.Errorf("Octopus answered with a feed of a type this provider does not know")
		}
		return typed, fmt.Errorf("feed %s is a %s feed, which this resource cannot manage", feed.GetID(), feed.GetFeedType())
	}
	return typed, nil
}

// AsEndpoint does the same as AsAccount for the endpoint of a deployment target or
// a worker, which decides what kind of machine it is.
func AsEndpoint[T machines.IEndpoint](machineID string, endpoint machines.IEndpoint) (T, error) {
	typed, ok := endpoint.(T)
	if !ok {
		if endpoint == nil {
			return typed, fmt.Errorf("Octopus answered %s with a communication style this provider does not know", machineID)
		}
		return typed, fmt.Errorf("%s has the communication style %s, which this resource cannot manage", machineID, endpoint.GetCommunicationStyle())
	}
	return typed, nil
}
