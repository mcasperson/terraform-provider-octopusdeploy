# Octopus never returns the secret key, so the first plan after an import writes
# the configured secret back and only the next plan is empty.
terraform import [options] octopusdeploy_aws_elastic_container_registry.<name> <feed-id>