# A rollout group is addressed by its project and its own identifier, because
# the Octopus endpoint that serves it is scoped to the project.
terraform import [options] octopusdeploy_rollout_group.<name> <project-id>:<rollout-group-id>
terraform import octopusdeploy_rollout_group.checkout Projects-123:RolloutGroups-1
