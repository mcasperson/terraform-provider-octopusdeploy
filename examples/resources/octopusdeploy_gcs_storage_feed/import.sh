# For a feed in another space than the provider's, put the ID of that space in front.
terraform import [options] octopusdeploy_gcs_storage_feed.<name> <feed-id>
terraform import [options] octopusdeploy_gcs_storage_feed.<name> <space-id>:<feed-id>
