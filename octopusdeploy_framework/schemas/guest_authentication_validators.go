package schemas

// reviewGuestSettings warns when guest login is turned on. Octopus offers the
// sign-in to anybody who can reach the server without checking a password:
// the guest credential validator accepts the username "guest" in any case with
// any password, and the portal signs people in from an address ending
// ?autologin=guest. Enabling also creates or enables the built-in guest user
// account, which Octopus gives the well-known API key "API-GUEST" when it
// creates the account. The account holds no roles and Octopus restricts the
// guest principal to reading, so the exposure is what a guest may see rather
// than what it may change, but the sign-in is open to anyone by design and
// Octopus does not guard it.
func reviewGuestSettings(settings ConfigurationSettings) []ConfigurationWarning {
	enabled, known := settings.Bool("is_enabled")
	if !known || !enabled {
		return nil
	}
	return []ConfigurationWarning{{
		Summary: "Guest login is enabled",
		Detail:  "is_enabled is on, so anybody who can reach this Octopus Server can sign in as the built-in guest user: Octopus accepts the username \"guest\", in any case, with any password, because it never checks one, and the portal signs people in from an address ending ?autologin=guest. Enabling the setting also creates or enables the guest user account, which carries the well-known API key \"API-GUEST\". The account holds no roles and Octopus restricts it to reading, so nothing can be changed with it, but anybody can see what a guest may see. Set is_enabled = false to close the sign-in.",
	}}
}
