# The import ID is the ID of the space; the whole current order is imported.
# A configuration that lists fewer pools than the space holds plans one update
# after the import. Applying it once leaves the order in Octopus unchanged and
# brings the state in line with the configuration.
terraform import [options] octopusdeploy_worker_pool_sort_order.<name> <space-id>
