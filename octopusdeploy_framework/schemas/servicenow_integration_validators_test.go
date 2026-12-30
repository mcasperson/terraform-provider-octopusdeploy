package schemas

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Octopus stores every ServiceNow connection setting without checking it (measured on 2027.0.13669), so
// these are the values the checks accept and the ones they refuse, each refused for the failure it
// causes when stored.

func TestServicenowConnectionBaseUrlValidator(t *testing.T) {
	v := servicenowConnectionBaseUrlValidator{}

	for _, value := range []string{
		"",
		"https://example.service-now.com",
		"https://example.service-now.com/",
		"https://example.service-now.com/api",
		"https://example.service-now.com:8443",
		"http://127.0.0.1:18080",
	} {
		errs, _ := checkJiraString(t, v, "connections.base_url", value)
		require.Emptyf(t, errs, "%q", value)
	}

	problems := map[string]string{
		"not-a-url":                         "http://",
		"/api":                              "http://",
		" https://example.service-now.com ": "white space",
		"https://example.service-now.com\n": "white space",
		"https://user:pass@example.service-now.com": "user name or password",
		"https://example.service-now.com?q=1":       "query",
		"https://example.service-now.com#frag":      "query",
		"ftp://example.service-now.com":             "http://",
		"https://exämple.service-now.com":           "white space",
		"https://example.service-now.com:99999":     "port",
		"https://example.service-now.com:0":         "port",
	}
	for value, want := range problems {
		errs, _ := checkJiraString(t, v, "connections.base_url", value)
		require.Lenf(t, errs, 1, "%q", value)
		require.Truef(t, strings.Contains(errs[0], want), "%q: %s", value, errs[0])
	}

	errs, warns := checkJiraString(t, v, "connections.base_url", "http://example.service-now.com")
	require.Empty(t, errs)
	require.Len(t, warns, 1)
	require.Contains(t, warns[0], "unencrypted")
}

func TestServicenowConnectionNameValidator(t *testing.T) {
	v := servicenowConnectionNameValidator{}

	for _, value := range []string{"Production", "prod-1"} {
		errs, _ := checkJiraString(t, v, "connections.connection_name", value)
		require.Emptyf(t, errs, "%q", value)
	}
	for _, value := range []string{"", " ", " Production", "Production ", "Pro\nduction"} {
		errs, _ := checkJiraString(t, v, "connections.connection_name", value)
		require.Lenf(t, errs, 1, "%q", value)
	}
}

func TestServicenowOAuthClientIdValidator(t *testing.T) {
	v := servicenowOAuthClientIdValidator{}

	for _, value := range []string{"", "client-id", "abc123"} {
		errs, _ := checkJiraString(t, v, "connections.oauth_client_id", value)
		require.Emptyf(t, errs, "%q", value)
	}
	for _, value := range []string{" ", " client-id", "client id", "clïent-id", "client\nid"} {
		errs, _ := checkJiraString(t, v, "connections.oauth_client_id", value)
		require.Lenf(t, errs, 1, "%q", value)
	}
}

func TestServicenowUsernameValidator(t *testing.T) {
	v := servicenowUsernameValidator{}

	for _, value := range []string{"", "octopus", "octopus@example.com"} {
		errs, _ := checkJiraString(t, v, "connections.username", value)
		require.Emptyf(t, errs, "%q", value)
	}
	for _, value := range []string{" ", " octopus", "octopus ", "octo\npus"} {
		errs, _ := checkJiraString(t, v, "connections.username", value)
		require.Lenf(t, errs, 1, "%q", value)
	}
}

func TestServicenowSecretValidator(t *testing.T) {
	for _, name := range []string{"oauth_client_secret", "user_password"} {
		v := servicenowSecretValidator{name: name}
		for _, value := range []string{"", "secret", "a/b+c=d"} {
			errs, _ := checkJiraString(t, v, "connections."+name, value)
			require.Emptyf(t, errs, "%s %q", name, value)
		}
		for _, value := range []string{"se cret", "secret\n", "\tsecret", "sécrét", "secret\x7f"} {
			errs, _ := checkJiraString(t, v, "connections."+name, value)
			require.Lenf(t, errs, 1, "%s %q", name, value)
		}
	}
}
