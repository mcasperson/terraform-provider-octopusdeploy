# A key is addressed through the user it belongs to, because every Octopus
# endpoint for a key is scoped to that user. The import identifier is therefore
# the user ID and the key ID, separated by a colon. The IDs of both are in the
# Links of the user document that the Octopus API reports:
#
#   curl -H "X-Octopus-ApiKey: $OCTOPUS_APIKEY" \
#     "$OCTOPUS_URL/api/users/Users-21/apikeys"
#
# Octopus gives the value of a key once, when it generates it, so an imported
# key carries the hint Octopus reports for it rather than its value.
terraform import [options] octopusdeploy_user_api_key.<name> <user-id>:<api-key-id>
