package schemas

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Octopus stores every Jira Service Management connection setting without checking it, and the stored values decide
// where the connection's Basic authentication goes and which requests it can make at all. These are the values the
// checks accept and the ones they refuse, each refused for the failure measured on a source-built server.

func TestJsmConnectionBaseUrlValidator(t *testing.T) {
	v := jsmConnectionBaseUrlValidator{}

	for _, value := range []string{
		"",
		"https://jsm.example.com",
		"https://jsm.example.com/",
		"https://jsm.example.com/jsm",
		"https://jsm.example.com:8443",
		"http://127.0.0.1:18080",
	} {
		errs, _ := checkJiraString(t, v, "connections.base_url", value)
		require.Emptyf(t, errs, "%q", value)
	}

	problems := map[string]string{
		"not a uri":                          "white space",
		"/jsm":                               "http://",
		" https://jsm.example.com ":          "white space",
		"https://jsm.example.com\n":          "white space",
		"https://user:pass@jsm.example.com":  "user name or password",
		"https://jsm.example.com?q=1":        "query",
		"https://jsm.example.com#frag":       "query",
		"ftp://jsm.example.com":              "http://",
		"file:///etc/passwd":                 "http://",
		"https://exämple.example.com":        "white space",
		"https://jsm.example.com:99999":      "port",
		"https://jsm.example.com:0":          "port",
	}
	for value, want := range problems {
		errs, _ := checkJiraString(t, v, "connections.base_url", value)
		require.Lenf(t, errs, 1, "%q", value)
		require.Truef(t, strings.Contains(errs[0], want), "%q: %s", value, errs[0])
	}

	// The username and token go to the address as Basic authentication, so an http address sends them unencrypted.
	errs, warns := checkJiraString(t, v, "connections.base_url", "http://jsm.example.com")
	require.Empty(t, errs)
	require.Len(t, warns, 1)
	require.Contains(t, warns[0], "Basic authentication")
}

func TestJsmConnectionUsernameValidator(t *testing.T) {
	v := jsmConnectionUsernameValidator{}

	for _, value := range []string{
		"",
		"octopus@example.com",
	} {
		errs, _ := checkJiraString(t, v, "connections.username", value)
		require.Emptyf(t, errs, "%q", value)
	}

	for _, value := range []string{
		" ",
		"\t",
		" \n ",
		"octo\npus@example.com",
		"octo\tpus@example.com",
	} {
		errs, _ := checkJiraString(t, v, "connections.username", value)
		require.Lenf(t, errs, 1, "%q", value)
	}
}

func TestJsmConnectionTokenValidator(t *testing.T) {
	v := jsmConnectionTokenValidator{}

	for _, value := range []string{
		"",
		"ATATT3xFfGF0exampletoken",
		"a/b+c=d",
	} {
		errs, _ := checkJiraString(t, v, "connections.token", value)
		require.Emptyf(t, errs, "%q", value)
	}

	for _, value := range []string{
		"tok en",
		"tok\n",
		"\ttok",
		"tok\r\n",
		"tök",
		"tok\x7f",
	} {
		errs, _ := checkJiraString(t, v, "connections.token", value)
		require.Lenf(t, errs, 1, "%q", value)
	}
}