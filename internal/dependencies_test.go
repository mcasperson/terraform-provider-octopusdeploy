package internal

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Every version of these modules has open advisories, such as CVE-2026-42306, so a newer one is no fix. The Docker client now
// lives in github.com/moby/moby/client and github.com/moby/moby/api, which are fine.
var modulesWithoutAFixedVersion = []string{"github.com/docker/docker", "github.com/moby/moby"}

// See https://github.com/OctopusDeploy/terraform-provider-octopusdeploy/issues/281. Scanners read different sources, so each
// of them is checked.
func TestDockerEngineModuleIsNotADependency(t *testing.T) {
	var goMod struct {
		Require []struct{ Path string }
	}
	require.NoError(t, json.Unmarshal([]byte(runGo(t, "mod", "edit", "-json")), &goMod))
	require.NotEmpty(t, goMod.Require)

	var required strings.Builder
	for _, module := range goMod.Require {
		required.WriteString(module.Path + "\n")
	}

	goSum, err := os.ReadFile("../go.sum")
	require.NoError(t, err)

	sources := map[string]string{
		"go.mod":         required.String(),
		"go.sum":         string(goSum),
		"go list -m all": runGo(t, "list", "-m", "all"),
	}

	for source, content := range sources {
		for _, line := range strings.Split(content, "\n") {
			if fields := strings.Fields(line); len(fields) > 0 {
				require.NotContains(t, modulesWithoutAFixedVersion, fields[0], "%s names a module that has no fixed version", source)
			}
		}
	}
}

// The container libraries are only for the acceptance tests.
func TestProviderDoesNotContainTheContainerLibraries(t *testing.T) {
	packages := strings.Fields(runGo(t, "list", "-deps", "."))
	require.Contains(t, packages, "github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework")

	for _, name := range packages {
		for _, prefix := range []string{"github.com/docker/", "github.com/moby/", "github.com/testcontainers/"} {
			require.False(t, strings.HasPrefix(name, prefix), "the provider imports %s", name)
		}
	}
}

func runGo(t *testing.T, args ...string) string {
	t.Helper()

	command := exec.Command("go", args...)
	command.Dir = ".."
	var stderr strings.Builder
	command.Stderr = &stderr
	output, err := command.Output()
	require.NoError(t, err, "go %s: %s", strings.Join(args, " "), stderr.String())

	return string(output)
}
