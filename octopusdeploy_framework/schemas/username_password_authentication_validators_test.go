package schemas

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReviewUsernamePasswordSettings(t *testing.T) {
	settings := func(enabled any) ConfigurationSettings {
		values := map[string]any{}
		if enabled != nil {
			values["is_enabled"] = enabled
		}
		return ConfigurationSettings{Values: values, Named: map[string]bool{}}
	}

	require.Empty(t, reviewUsernamePasswordSettings(settings(true)))
	require.Empty(t, reviewUsernamePasswordSettings(settings(nil)))

	warnings := reviewUsernamePasswordSettings(settings(false))
	require.Len(t, warnings, 1)
	require.Equal(t, "Nobody can sign in with a username and password", warnings[0].Summary)
}
