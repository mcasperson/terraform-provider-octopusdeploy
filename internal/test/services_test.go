package test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServiceRequired(t *testing.T) {
	for _, test := range []struct {
		list     string
		required bool
	}{
		{"", false},
		{"registry", true},
		{"git, registry", true},
		{"all", true},
		{"git", false},
		{"git,", false},
	} {
		required, err := serviceRequired(test.list, ServiceRegistry)
		require.NoError(t, err, test.list)
		require.Equal(t, test.required, required, test.list)
	}

	// "github" is not a prefix match for "github-app"
	required, err := serviceRequired("github", ServiceGitHubApp)
	require.NoError(t, err)
	require.False(t, required)
}

func TestServiceRequiredRefusesUnknownNames(t *testing.T) {
	_, err := serviceRequired("registry,registy", ServiceRegistry)
	require.ErrorContains(t, err, `"registy"`)
	_, err = serviceRequired("", "registy")
	require.ErrorContains(t, err, `"registy"`)
}

func TestSkipWithout(t *testing.T) {
	t.Setenv(RequiredServicesVariable, "")
	reached := false
	t.Run("missing", func(t *testing.T) {
		t.Cleanup(func() { require.True(t, t.Skipped()) })
		SkipWithout(t, ServiceGit, false, "this skip is expected")
		reached = true
	})
	require.False(t, reached, "the test went on without the service")

	t.Run("available", func(t *testing.T) {
		SkipWithout(t, ServiceGit, true, "")
		reached = true
	})
	require.True(t, reached, "the test was skipped although the service is available")
}

func TestProbe(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path == "/broken" || requests == 1 {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	require.NoError(t, probe(server.URL), "a second request should have been sent")
	require.ErrorContains(t, probe(server.URL+"/broken"), "502")
	server.Close()
	require.Error(t, probe(server.URL))
}

func TestWithoutDevOverrides(t *testing.T) {
	override := "dev_overrides {\n    \"octopusdeploylabs/octopusdeploy\" = \"/src\"\n  }"

	require.NotContains(t, withoutDevOverrides("provider_installation {\n  "+override+"\n}\n"), "provider_installation")

	mirror := withoutDevOverrides("provider_installation {\n  " + override + "\n  filesystem_mirror {\n    path = \"/mirror\"\n  }\n  direct {}\n}\n")
	require.NotContains(t, mirror, "dev_overrides")
	require.NotContains(t, mirror, "/src")
	require.Contains(t, mirror, "provider_installation")
	require.Contains(t, mirror, "path = \"/mirror\"")
	require.Contains(t, mirror, "direct {}")

	unchanged := "plugin_cache_dir = \"/cache\"\nprovider_installation {\n  direct {}\n}\n"
	require.Equal(t, unchanged, withoutDevOverrides(unchanged))
}
