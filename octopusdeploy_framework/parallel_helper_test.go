package octopusdeploy_framework

import (
	"flag"
	"log"
	"os"
	"runtime/debug"
	"slices"
	"sync"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/stretchr/testify/require"
)

// Acceptance tests run in parallel, in one of three ways:
//
//   - t.Parallel() is for a test that only touches what it creates, under random names or in its own space.
//   - parallelExclusive is for a test that writes something that exists once, such as the SMTP configuration. It only
//     waits for the other tests that name the same setting.
//   - Neither is for a test that changes how the whole server treats other tests, such as maintenance mode, a feature
//     toggle or the license, or that calls t.Setenv. Go runs these one at a time, before all parallel tests.

// exclusiveSettings holds a *sync.Mutex for each setting that parallelExclusive was called with.
var exclusiveSettings sync.Map

// parallelExclusive runs the test in parallel, but never together with another test that names one of the same settings.
// The settings are released after every other cleanup of the test.
func parallelExclusive(t *testing.T, settings ...string) {
	t.Helper()
	t.Parallel()

	// One order for all tests, so that two of them can't wait for each other.
	settings = slices.Compact(slices.Sorted(slices.Values(settings)))
	for _, setting := range settings {
		lock, _ := exclusiveSettings.LoadOrStore(setting, &sync.Mutex{})
		lock.(*sync.Mutex).Lock()
		t.Cleanup(lock.(*sync.Mutex).Unlock)
	}
}

// configureTestRun sets defaults that make the run faster. It has to be called after flag.Parse and before m.Run.
func configureTestRun() {
	// The tests of a file often need the same setting, and a test that waits for one still occupies a parallel slot.
	// Shuffling spreads them out. The seed is fixed, so that every run has the same order.
	shuffled := false
	flag.Visit(func(f *flag.Flag) { shuffled = shuffled || f.Name == "test.shuffle" })
	if !shuffled {
		if err := flag.Set("test.shuffle", "1"); err != nil {
			log.Printf("Failed to shuffle the tests: (%s)", err.Error())
		}
	}

	// Every step starts several short-lived terraform processes. They spend much of their time on garbage collection that
	// they don't live long enough to need. This process has read GOGC already, so it is set separately.
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(400)
		if err := os.Setenv("GOGC", "400"); err != nil {
			log.Printf("Failed to set GOGC env: (%s)", err.Error())
		}
	}
}

// stopTelemetry turns off the telemetry of the server, and returns a function that restores it. Octopus sends some
// events, such as those of approval rules and Argo CD gateways, before it answers the request. Without internet access
// each of these requests takes more than 30 seconds.
func stopTelemetry(octopus *client.Client) (restore func()) {
	held, err := getTelemetryConfiguration(octopus)
	if err != nil {
		log.Printf("Failed to read the telemetry configuration: (%s)", err.Error())
		return func() {}
	}
	if !held.Enabled {
		return func() {}
	}

	if _, err := modifyTelemetryConfiguration(octopus, &telemetryConfiguration{Enabled: false, Mode: held.Mode}); err != nil {
		log.Printf("Failed to turn off telemetry: (%s)", err.Error())
		return func() {}
	}
	return func() {
		if _, err := modifyTelemetryConfiguration(octopus, held); err != nil {
			log.Printf("Failed to restore the telemetry configuration: (%s)", err.Error())
		}
	}
}

func TestParallelExclusive(t *testing.T) {
	var running sync.Map
	t.Run("group", func(t *testing.T) {
		for range 20 {
			t.Run("", func(t *testing.T) {
				parallelExclusive(t, "second", "first", "second")
				_, taken := running.LoadOrStore("first", true)
				require.False(t, taken, "two tests hold the same setting")
				running.Delete("first")
			})
		}
	})
}
