package test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// RequiredServicesVariable lists the external services an environment promises to provide, separated by commas, or
// "all". A test that lacks a promised service fails instead of being skipped, so that an outage or a missing secret
// can't silently remove coverage.
const RequiredServicesVariable = "TEST_REQUIRED_SERVICES"

// The external services that tests can need.
const (
	// ServiceRegistry is the Terraform registry, or a mirror of it that Terraform is configured to use.
	ServiceRegistry = "registry"
	// ServiceCommunityLibrary is the step template library, which the Octopus server downloads.
	ServiceCommunityLibrary = "community-library"
	// ServiceGit is a writable Git repository that Octopus can reach.
	ServiceGit = "git"
	// ServiceGitHub is a writable repository on github.com.
	ServiceGitHub = "github"
	// ServiceGitHubApp is an installation of the Octopus GitHub App.
	ServiceGitHubApp = "github-app"
	// ServiceGitLab is a GitLab instance and a token for it.
	ServiceGitLab = "gitlab"
)

var services = []string{ServiceRegistry, ServiceCommunityLibrary, ServiceGit, ServiceGitHub, ServiceGitHubApp, ServiceGitLab}

// SkipWithout skips the test when an external service is not available, or fails it when the environment promised that
// service in TEST_REQUIRED_SERVICES. The reason says what is missing.
func SkipWithout(t *testing.T, service string, available bool, reason string) {
	t.Helper()
	required := isRequired(t, service)
	if available {
		return
	}
	if required {
		t.Fatalf("%s requires the service %q, but it is not available: %s", RequiredServicesVariable, service, reason)
	}
	t.Skipf("needs the external service %q: %s", service, reason)
}

// RequireRegistry skips the test when the Terraform registry can't be reached. An environment that requires the registry
// is not probed: Terraform may use a mirror there, and reports a missing provider itself. It also makes Terraform ignore
// dev_overrides, so that the test gets the release it names.
func RequireRegistry(t *testing.T) {
	t.Helper()
	if !isRequired(t, ServiceRegistry) {
		err := registryError()
		SkipWithout(t, ServiceRegistry, err == nil, fmt.Sprintf("the Terraform registry did not answer: %v", err))
	}
	if err := ignoreDevOverrides(); err != nil {
		t.Fatalf("could not remove dev_overrides from the Terraform CLI configuration: %v", err)
	}
}

const cliConfigVariable = "TF_CLI_CONFIG_FILE"

// ignoreDevOverrides makes the Terraform commands of this process ignore dev_overrides. With an override for this
// provider, such as the one in build.yml, Terraform runs the current build instead of the release that a test names,
// and an upgrade test then upgrades nothing. The rest of the configuration, such as a mirror, still applies.
var ignoreDevOverrides = sync.OnceValue(func() error {
	path := cliConfigPath()
	content, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	stripped := withoutDevOverrides(string(content))
	if stripped == string(content) {
		return nil
	}

	// The tests run in parallel and share the environment, so the file has to outlive the test that creates it.
	file, err := os.CreateTemp("", "terraformrc-without-dev-overrides-")
	if err != nil {
		return err
	}
	if _, err := file.WriteString(stripped); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Setenv(cliConfigVariable, file.Name())
})

// cliConfigPath is the file that Terraform reads its CLI configuration from.
func cliConfigPath() string {
	if path := os.Getenv(cliConfigVariable); path != "" {
		return path
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("APPDATA"), "terraform.rc")
	}
	return filepath.Join(os.Getenv("HOME"), ".terraformrc")
}

var (
	devOverridesBlock = regexp.MustCompile(`\bdev_overrides\s*\{[^}]*\}`)
	// Terraform finds no providers at all with an empty provider_installation block.
	emptyInstallationBlock = regexp.MustCompile(`\bprovider_installation\s*\{\s*\}`)
)

func withoutDevOverrides(config string) string {
	stripped := devOverridesBlock.ReplaceAllString(config, "")
	if stripped == config {
		return config
	}
	return emptyInstallationBlock.ReplaceAllString(stripped, "")
}

func isRequired(t *testing.T, service string) bool {
	t.Helper()
	required, err := serviceRequired(os.Getenv(RequiredServicesVariable), service)
	if err != nil {
		t.Fatal(err)
	}
	return required
}

// serviceRequired refuses names it doesn't know, because a misspelled service would otherwise never be enforced.
func serviceRequired(list, service string) (bool, error) {
	if !slices.Contains(services, service) {
		return false, fmt.Errorf("unknown external service %q", service)
	}
	required := false
	for _, name := range strings.Split(list, ",") {
		name = strings.TrimSpace(name)
		switch {
		case name == "":
		case name == "all" || name == service:
			required = true
		case !slices.Contains(services, name):
			return false, fmt.Errorf("%s holds the unknown service %q; use \"all\" or any of %s", RequiredServicesVariable, name, strings.Join(services, ", "))
		}
	}
	return required, nil
}

// registryError probes the registry once for all the tests of a package.
var registryError = sync.OnceValue(func() error {
	return probe("https://registry.terraform.io/.well-known/terraform.json")
})

// probe tries twice, so that one lost request doesn't skip every test.
func probe(url string) error {
	client := http.Client{Timeout: 5 * time.Second}
	var err error
	for range 2 {
		var response *http.Response
		if response, err = client.Get(url); err != nil {
			continue
		}
		_ = response.Body.Close()
		if response.StatusCode == http.StatusOK {
			return nil
		}
		err = fmt.Errorf("%s answered %s", url, response.Status)
	}
	return err
}
