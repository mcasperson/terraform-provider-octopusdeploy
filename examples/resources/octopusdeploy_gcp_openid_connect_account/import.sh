# An account an administrator created in the UI, or one another stack already
# manages, is adopted rather than duplicated. The ID has to address an account
# whose type is GoogleCloudOidcAccount; an account of another type belongs to
# another resource and is refused. The account is read from the space the
# provider is pointed at, so point the provider at the space that holds it.
terraform import [options] octopusdeploy_gcp_openid_connect_account.<name> <id>
