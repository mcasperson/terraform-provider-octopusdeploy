package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deploymentfreezes"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// deploymentFreezePreconditionToggle makes Octopus check the tenant scopes before a deployment starts. Without it, Octopus only
// checks them in a handler for an event of a deployment that is already running, and ignores the failure of that handler.
const deploymentFreezePreconditionToggle = "deployment-freeze-precondition"

type freezeTenantScope deploymentfreezes.TenantProjectEnvironment

// id is the last three parts of the ID of the resource.
func (s freezeTenantScope) id() string {
	return util.BuildCompositeId(s.TenantId, s.ProjectId, s.EnvironmentId)
}

// matches ignores the case. Octopus accepts an ID in any case and answers its own spelling.
func (s freezeTenantScope) matches(held deploymentfreezes.TenantProjectEnvironment) bool {
	return strings.EqualFold(s.id(), freezeTenantScope(held).id())
}

func (s freezeTenantScope) isIn(freeze *deploymentFreezeDocument) bool {
	return slices.ContainsFunc(freeze.TenantProjectEnvironmentScope, s.matches)
}

// removeFrom also removes the copies of the scope, which Octopus accepts and older versions of the provider added.
func (s freezeTenantScope) removeFrom(freeze *deploymentFreezeDocument) {
	freeze.TenantProjectEnvironmentScope = slices.DeleteFunc(freeze.TenantProjectEnvironmentScope, s.matches)
}

func (c *Config) hasWrittenTenantScope(freezeID string, scope freezeTenantScope) bool {
	_, written := c.freezeScopeWrites.Load(freezeScopeKey(freezeID, scope.id()))
	return written
}

// releaseTenantScopes removes the scopes that this run destroys, except those that another resource of this run has written.
// Terraform does not order the resources of one freeze. It removes all of them at once, because Octopus refuses every write that
// leaves a scope of a disconnected tenant behind. Two such scopes could otherwise never be removed one after the other.
func (c *Config) releaseTenantScopes(freeze *deploymentFreezeDocument) {
	c.freezeTenantRemovals.Range(func(key, scope any) bool {
		removed := scope.(freezeTenantScope)
		if key == freezeScopeKey(freeze.ID, removed.id()) && !c.hasWrittenTenantScope(freeze.ID, removed) {
			removed.removeFrom(freeze)
		}
		return true
	})
}

// writeTenantScope adds a scope. previous is the scope that the resource had until now, if any.
func (d *deploymentFreezeTenantResource) writeTenantScope(ctx context.Context, freezeID string, scope freezeTenantScope, previous *freezeTenantScope) error {
	freeze, err := changeDeploymentFreeze(ctx, d.Client, freezeID, freezeChange{
		edit: func(freeze *deploymentFreezeDocument) {
			if previous != nil && !d.hasWrittenTenantScope(freezeID, *previous) {
				previous.removeFrom(freeze)
			}
			d.releaseTenantScopes(freeze)
			scope.removeFrom(freeze)
			freeze.TenantProjectEnvironmentScope = append(freeze.TenantProjectEnvironmentScope, deploymentfreezes.TenantProjectEnvironment(scope))
		},
		written: func() { d.freezeScopeWrites.Store(freezeScopeKey(freezeID, scope.id()), true) },
		holds:   scope.isIn,
		ids:     []string{scope.TenantId, scope.ProjectId, scope.EnvironmentId},
	})
	return explainFreezeRefusal(freezeID, freeze, err)
}

func (d *deploymentFreezeTenantResource) removeTenantScope(ctx context.Context, freezeID string, scope freezeTenantScope) diag.Diagnostics {
	var diags diag.Diagnostics
	if d.hasWrittenTenantScope(freezeID, scope) {
		return nil
	}
	d.freezeTenantRemovals.Store(freezeScopeKey(freezeID, scope.id()), scope)

	removal := freezeChange{
		edit:    d.releaseTenantScopes,
		written: func() {},
		holds: func(freeze *deploymentFreezeDocument) bool {
			return !scope.isIn(freeze) || d.hasWrittenTenantScope(freezeID, scope)
		},
		connectTime: time.Second,
	}
	freeze, err := changeDeploymentFreeze(ctx, d.Client, freezeID, removal)
	disconnected := isDisconnectedTenantScope(err) && d.isDisconnected(scope)
	if isDisconnectedTenantScope(err) && !disconnected {
		// This scope still blocks deployments, so give the rest of this run more time to remove the scopes that are in the way.
		removal.connectTime = freezeConnectTime
		freeze, err = changeDeploymentFreeze(ctx, d.Client, freezeID, removal)
	}
	switch {
	case err == nil || errors.IsNotFound(err):
	case isUnusableDeploymentFreeze(err):
		diags.Append(warnAboutUnusableFreeze(freezeID, "The scope stays in Octopus until the freeze is removed", err))
	case isEndedDeploymentFreeze(err):
		diags.Append(warnAboutKeptFreezeScope(freeze))
	case disconnected:
		diags.AddWarning("The scope may stay in Octopus", fmt.Sprintf("Tenant %s is no longer connected to project %s in environment %s, so its scope in the deployment freeze %q (%s) blocks nothing. "+
			"Octopus refuses to remove it while the freeze has other such scopes. If this run destroys those too, they are removed together. "+
			"Otherwise remove them in Octopus, because the freeze applies again when the tenant is connected again.\n\n%s",
			scope.TenantId, scope.ProjectId, scope.EnvironmentId, freeze.Name, freezeID, err))
	default:
		diags.AddError(fmt.Sprintf("cannot remove tenant scope (%s) from deployment freeze (%s)", scope.id(), freezeID), explainFreezeRefusal(freezeID, freeze, err).Error())
	}
	return diags
}

// isDisconnected answers false when it is not known, such as for a tenant of another space than the one of the provider.
func (d *deploymentFreezeTenantResource) isDisconnected(scope freezeTenantScope) bool {
	tenant, err := newclient.Get[struct{ ProjectEnvironments map[string][]string }](d.Client.HttpSession(),
		fmt.Sprintf("/api/%s/tenants/%s", url.PathEscape(d.Client.GetSpaceID()), url.PathEscape(scope.TenantId)))
	if err != nil {
		return false
	}
	for project, environments := range tenant.ProjectEnvironments {
		if strings.EqualFold(project, scope.ProjectId) {
			return len(withoutFold([]string{scope.EnvironmentId}, environments)) > 0
		}
	}
	return true
}

func (d *deploymentFreezeTenantResource) warnAboutUncheckedTenants() diag.Diagnostics {
	var diags diag.Diagnostics
	if enabled, listed := d.FeatureToggles[deploymentFreezePreconditionToggle]; listed && !enabled {
		diags.AddWarning("This Octopus Server may not block the deployments of a frozen tenant",
			fmt.Sprintf("The feature toggle %q is off. Octopus then checks a tenant scope only after the deployment has started, and the deployment can succeed although the freeze is active. "+
				"Try it with a deployment, or freeze the project for all tenants with octopusdeploy_deployment_freeze_project, which Octopus checks in any case.", deploymentFreezePreconditionToggle))
	}
	return diags
}
