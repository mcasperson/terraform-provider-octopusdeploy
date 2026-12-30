package schemas

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Approvals are the master switch for every approval rule on the server, and nothing else in the plan shows what
// switching them off does, so the plan says it whenever the effective value is false.
func TestReviewOctopusApprovalsSettings(t *testing.T) {
	settings := func(values map[string]any) ConfigurationSettings {
		s := ConfigurationSettings{Values: map[string]any{}, Named: map[string]bool{}}
		for name, value := range values {
			s.Values[name] = value
			s.Named[name] = true
		}
		return s
	}

	require.Empty(t, reviewOctopusApprovalsSettings(settings(map[string]any{"is_enabled": true})))
	// An unknown or absent value says nothing: the plan cannot know it yet.
	require.Empty(t, reviewOctopusApprovalsSettings(ConfigurationSettings{Values: map[string]any{}, Named: map[string]bool{}}))
	require.Empty(t, reviewOctopusApprovalsSettings(settings(map[string]any{"is_enabled": nil})))

	warnings := reviewOctopusApprovalsSettings(settings(map[string]any{"is_enabled": false}))
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0].Summary, "disabled")
	require.Contains(t, warnings[0].Detail, "octopusdeploy_approval_rule")
}
