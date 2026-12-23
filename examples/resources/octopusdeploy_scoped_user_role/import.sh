# A scoped user role is imported by its own identifier. The team, user role,
# space and scopes are read back from Octopus, so no configuration is needed
# beyond the resource block.
terraform import [options] octopusdeploy_scoped_user_role.<name> <scoped-user-role-id>
