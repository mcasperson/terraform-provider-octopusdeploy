package schemas

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// Octopus stores every Jira setting without checking it, and the stored values decide where the Jira credentials go
// and which reads of a build information with work items succeed. These are the values the checks accept and the ones
// they refuse, each refused for the failure measured on a source-built server.

func checkJiraString(t *testing.T, v validator.String, name string, value string) (errs, warns []string) {
	t.Helper()
	var response validator.StringResponse
	v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root(name), ConfigValue: types.StringValue(value)}, &response)
	for _, diagnostic := range response.Diagnostics.Errors() {
		errs = append(errs, diagnostic.Detail())
	}
	for _, diagnostic := range response.Diagnostics.Warnings() {
		warns = append(warns, diagnostic.Detail())
	}
	return errs, warns
}

func TestJiraBaseUrlValidator(t *testing.T) {
	v := jiraBaseUrlValidator{}

	for _, value := range []string{
		"",
		"https://jira.example.com",
		"https://jira.example.com/",
		"https://jira.example.com/jira",
		"https://jira.example.com:8443",
		"http://127.0.0.1:18080",
	} {
		errs, _ := checkJiraString(t, v, "base_url", value)
		require.Emptyf(t, errs, "%q", value)
	}

	problems := map[string]string{
		"not a uri":                          "white space",
		"/jira":                              "http://",
		" https://jira.example.com ":         `white space`,
		"https://jira.example.com\n":         `white space`,
		"https://user:pass@jira.example.com": "user name or password",
		"https://jira.example.com?q=1":       "query",
		"https://jira.example.com#frag":      "query",
		"ftp://jira.example.com":             "http://",
		"file:///etc/passwd":                 "http://",
		"https://exämple.example.com":        "white space",
	}
	for value, want := range problems {
		errs, _ := checkJiraString(t, v, "base_url", value)
		require.Lenf(t, errs, 1, "%q", value)
		require.Truef(t, strings.Contains(errs[0], want), "%q: %s", value, errs[0])
	}

	// The credentials go to the address as Basic authentication, so an http address sends them unencrypted.
	errs, warns := checkJiraString(t, v, "base_url", "http://jira.example.com")
	require.Empty(t, errs)
	require.Len(t, warns, 1)
	require.Contains(t, warns[0], "Basic authentication")
}

func TestJiraReleaseNotePrefixValidator(t *testing.T) {
	v := jiraReleaseNotePrefixValidator{}

	for _, value := range []string{
		"",
		"Release note:",
		"Release [v2]:",
		`Release\ \w+:`,
		// Constructs Go's regexp does not have, so they are left to Octopus, which compiles them with .NET.
		"(?=Release)",
		"(?<=note: )",
		"(?<label>Release)",
		`Release\1`,
		`Release\A`,
		"(?(enabled)a|b)",
	} {
		errs, _ := checkJiraString(t, v, "release_note_prefix", value)
		require.Emptyf(t, errs, "%q", value)
	}

	problems := map[string]string{
		"[":            "regular expression",
		"(":            "regular expression",
		"*":            "regular expression",
		"a{2,1}":       "regular expression",
		"Release (x]":  "regular expression",
	}
	for value, want := range problems {
		errs, _ := checkJiraString(t, v, "release_note_prefix", value)
		require.Lenf(t, errs, 1, "%q", value)
		require.Truef(t, strings.Contains(errs[0], want), "%q: %s", value, errs[0])
	}

	// A valid pattern whose characters mean something in a regular expression still warns: Octopus compiles the prefix,
	// so "Release.*" silently empties every release note it matches.
	errs, warns := checkJiraString(t, v, "release_note_prefix", "Release.*")
	require.Empty(t, errs)
	require.Len(t, warns, 1)
	require.Contains(t, warns[0], "regular expression")

	// An escaped metacharacter is spelled the way a regular expression spells it, so it does not warn.
	errs, warns = checkJiraString(t, v, "release_note_prefix", `Release\.`)
	require.Empty(t, errs)
	require.Empty(t, warns)
}

func TestJiraReleaseNoteUsernameValidator(t *testing.T) {
	v := jiraReleaseNoteUsernameValidator{}

	for _, value := range []string{
		"",
		"octopus@example.com",
		"DOMAIN\\octopus",
	} {
		errs, _ := checkJiraString(t, v, "release_note_options.username", value)
		require.Emptyf(t, errs, "%q", value)
	}

	for _, value := range []string{
		" ",
		"\t",
		" \n ",
		"octo\npus@example.com",
		"octo\tpus@example.com",
	} {
		errs, _ := checkJiraString(t, v, "release_note_options.username", value)
		require.Lenf(t, errs, 1, "%q", value)
	}
}