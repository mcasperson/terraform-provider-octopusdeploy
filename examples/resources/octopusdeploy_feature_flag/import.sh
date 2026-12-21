# A feature flag is addressed by its project and its own identifier, because the
# Octopus endpoint that serves it is scoped to the project.
terraform import [options] octopusdeploy_feature_flag.<name> <project-id>:<feature-flag-id>
terraform import octopusdeploy_feature_flag.checkout_redesign Projects-123:FeatureToggles-1
