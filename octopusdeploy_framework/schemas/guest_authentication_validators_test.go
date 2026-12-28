package schemas

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReviewGuestSettings(t *testing.T) {
	settings := func(enabled any) ConfigurationSettings {
		values := map[string]any{}
		if enabled != nil {
			values["is_enabled"] = enabled
		}
		return ConfigurationSettings{Values: values, Named: map[string]bool{}}
	}

	require.Empty(t, reviewGuestSettings(settings(false)))
	require.Empty(t, reviewGuestSettings(settings(nil)))

	warnings := reviewGuestSettings(settings(true))
	require.Len(t, warnings, 1)
	require.Equal(t, "Guest login is enabled", warnings[0].Summary)
	require.Contains(t, warnings[0].Detail, "API-GUEST")
	require.Contains(t, warnings[0].Detail, "any password")
}
