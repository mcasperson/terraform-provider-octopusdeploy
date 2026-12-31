package octopusdeploy_framework

import (
	"context"
	"fmt"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/channels"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/deployments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/packages"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"strings"
)

func (r *projectAutoCreateReleaseResource) validateAutoCreateReleaseConfiguration(ctx context.Context, project *projects.Project, data *schemas.ProjectAutoCreateReleaseResourceModel) error {
	// Validate deployment process exists
	if err := r.validateDeploymentProcessExists(ctx, project.SpaceID, data.DeploymentProcessID.ValueString()); err != nil {
		return err
	}

	// Validate channel exists and belongs to the project
	if err := r.validateChannelExists(ctx, project.SpaceID, data.ChannelID.ValueString(), project.ID); err != nil {
		return err
	}

	// Validate release creation package configuration
	if err := r.validateReleaseCreationPackageConfiguration(ctx, project, data); err != nil {
		return err
	}

	return nil
}

func (r *projectAutoCreateReleaseResource) validateDeploymentProcessExists(ctx context.Context, spaceID, deploymentProcessID string) error {
	if deploymentProcessID == "" {
		return fmt.Errorf("deployment_process_id is required")
	}

	_, err := deployments.GetDeploymentProcessByID(r.Client, spaceID, deploymentProcessID)
	if err != nil {
		return fmt.Errorf("deployment process with ID %s does not exist: %w", deploymentProcessID, err)
	}

	return nil
}

func (r *projectAutoCreateReleaseResource) validateChannelExists(ctx context.Context, spaceID, channelID, projectID string) error {
	if channelID == "" {
		return fmt.Errorf("channel_id is required")
	}

	channel, err := channels.GetByID(r.Client, spaceID, channelID)
	if err != nil {
		return fmt.Errorf("channel with ID %s does not exist: %w", channelID, err)
	}
	if !strings.EqualFold(channel.ProjectID, projectID) {
		return fmt.Errorf("channel with ID %s belongs to project %s, not project %s", channelID, channel.ProjectID, projectID)
	}

	return nil
}

func (r *projectAutoCreateReleaseResource) validateReleaseCreationPackageConfiguration(ctx context.Context, project *projects.Project, data *schemas.ProjectAutoCreateReleaseResourceModel) error {
	if len(data.ReleaseCreationPackage) == 0 {
		return fmt.Errorf("release_creation_package block is required")
	}

	if len(data.ReleaseCreationPackage) > 1 {
		return fmt.Errorf("only one release_creation_package block is supported")
	}

	pkg := data.ReleaseCreationPackage[0]
	actionName := pkg.DeploymentAction.ValueString()
	packageName := pkg.PackageReference.ValueString()

	if actionName == "" {
		return fmt.Errorf("deployment_action is required in release_creation_package block")
	}

	// Validate the deployment process contains the specified action and package.
	// Octopus accepts an action or package by ID and answers the name, so
	// normalise to the name here or the read-back would differ from the plan.
	foundAction, foundPackage, actionID, err := r.findDeploymentActionAndPackage(ctx, project, actionName, packageName)
	if err != nil {
		return err
	}

	if foundAction == nil {
		return fmt.Errorf("deployment action '%s' not found in project deployment process", actionName)
	}

	if foundPackage == nil {
		return fmt.Errorf("package reference '%s' not found in deployment action '%s'", packageName, actionName)
	}

	if !r.isBuiltInFeed(ctx, project.SpaceID, foundPackage.FeedID) {
		return fmt.Errorf("package reference '%s' uses feed %s, which is not a built-in feed", packageName, foundPackage.FeedID)
	}

	pkg.DeploymentAction = types.StringValue(foundAction.Name)
	pkg.PackageReference = types.StringValue(foundPackage.Name)
	data.ReleaseCreationPackage[0] = pkg

	// Octopus derives the step ID from the action; a different value never
	// converges, because the read answers the action ID.
	if data.ReleaseCreationPackageStepID.IsNull() || data.ReleaseCreationPackageStepID.IsUnknown() {
		data.ReleaseCreationPackageStepID = types.StringValue(actionID)
	} else if data.ReleaseCreationPackageStepID.ValueString() != actionID {
		return fmt.Errorf("release_creation_package_step_id %q is not the ID of the deployment action %q (%q); leave it out", data.ReleaseCreationPackageStepID.ValueString(), foundAction.Name, actionID)
	}

	return nil
}

// isBuiltInFeed asks Octopus, because only some spaces call their built-in feed feeds-builtin; in the others it has an
// ID such as Feeds-1029. A list that cannot be read, for example without permission to view feeds, refuses nothing.
func (r *projectAutoCreateReleaseResource) isBuiltInFeed(ctx context.Context, spaceID, feedID string) bool {
	switch strings.ToLower(feedID) {
	case "feeds-builtin", "feeds-builtin-releases":
		return true
	}
	feeds, err := listBuiltInFeeds(r.Client, spaceID)
	if err != nil {
		tflog.Warn(ctx, fmt.Sprintf("unable to read the built-in feeds of space %s, so feed %s is not checked: %s", spaceID, feedID, err.Error()))
		return true
	}
	for _, feed := range feeds {
		if strings.EqualFold(feed.ID, feedID) {
			return true
		}
	}
	return false
}

func (r *projectAutoCreateReleaseResource) findDeploymentActionAndPackage(ctx context.Context, project *projects.Project, actionName, packageName string) (*deployments.DeploymentAction, *packages.PackageReference, string, error) {
	// Get the deployment process
	deploymentProcess, err := deployments.GetDeploymentProcessByID(r.Client, project.SpaceID, project.DeploymentProcessID)
	if err != nil {
		return nil, nil, "", fmt.Errorf("unable to read deployment process: %w", err)
	}

	// Find the deployment action and package, by name or by ID.
	for _, step := range deploymentProcess.Steps {
		for _, action := range step.Actions {
			if action.Name == actionName || action.ID == actionName {
				// Look for the package in the action's packages
				for _, pkg := range action.Packages {
					if pkg.Name == packageName || pkg.ID == packageName {
						return action, pkg, action.ID, nil
					}
				}
				return action, nil, action.ID, nil
			}
		}
	}

	return nil, nil, "", nil
}

func (r *projectAutoCreateReleaseResource) isAutoCreateReleaseConfigured(project *projects.Project) bool {
	if !project.AutoCreateRelease {
		return false
	}

	if project.ReleaseCreationStrategy == nil {
		return false
	}

	if project.ReleaseCreationStrategy.ReleaseCreationPackage == nil {
		return false
	}

	// A package reference can be empty: the primary package of a step has
	// no name, and Octopus answers an empty reference for it.
	return project.ReleaseCreationStrategy.ReleaseCreationPackage.DeploymentAction != ""
}
