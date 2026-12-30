package schemas

// reviewOctopusApprovalsSettings warns about approvals being switched off. The setting is the master switch for
// approval rules across the whole server, and nothing else in the plan shows what turning them off does: waiting
// tasks are released, and the approval rule APIs answer 404 while it is false.
func reviewOctopusApprovalsSettings(settings ConfigurationSettings) []ConfigurationWarning {
	enabled, known := settings.Bool("is_enabled")
	if !known || enabled {
		return nil
	}
	return []ConfigurationWarning{{
		Summary: "Octopus approvals are disabled",
		Detail: "is_enabled is false, so Octopus gates nothing on approval rules: deployments and runbook runs proceed " +
			"without waiting for approval even where a rule matches, and tasks that are already waiting for approval are " +
			"released. Every approval rule API answers 404 while this is false, so octopusdeploy_approval_rule resources " +
			"cannot be read or changed until approvals are enabled again; the rules themselves are kept and gate again " +
			"when is_enabled is true. Ignore this warning when another resource of the run needs approvals off.",
	}}
}
