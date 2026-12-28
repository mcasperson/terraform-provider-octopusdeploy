package schemas

// reviewUsernamePasswordSettings warns when username and password sign-in is
// turned off. Octopus accepts that even when it is the only sign-in provider
// enabled, which removes the only browser login; API keys keep working, so
// the server is not locked out completely, but nobody can sign in to the
// portal until another provider is enabled or the setting is turned back on.
func reviewUsernamePasswordSettings(settings ConfigurationSettings) []ConfigurationWarning {
	enabled, known := settings.Bool("is_enabled")
	if !known || enabled {
		return nil
	}
	return []ConfigurationWarning{{
		Summary: "Nobody can sign in with a username and password",
		Detail:  "is_enabled is off, so Octopus no longer offers username and password sign-in. If no other authentication provider is enabled, nobody can sign in to the portal with a browser; API keys still work, so use one to turn this back on or enable another provider.",
	}}
}
