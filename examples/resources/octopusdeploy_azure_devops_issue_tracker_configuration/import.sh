# There is one set of these settings per Octopus Server, so the import ID is always "issuetracker-azuredevops-v2".
# Octopus never returns a personal access token, so importing a connection that
# holds one takes an apply to write the token back before the plan is empty.
terraform import [options] octopusdeploy_azure_devops_issue_tracker_configuration.<name> issuetracker-azuredevops-v2
