package schemas

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The Jira integration stores its settings without checking them. Measured on a source-built server: every base_url
// round-trips verbatim, including "not a uri", a padded address, one with credentials, a query, a fragment, and a
// relative path, and the release note prefix is stored whatever it holds. What the stored values decide is where the
// Jira credentials go and which reads of the build information succeed, so the checks below refuse what Octopus
// accepts and then breaks.

// jiraBaseUrlValidator checks the address Octopus sends the Jira credentials to and builds the work item links from.
// Octopus appends the REST API path to the stored text and hands it to new Uri, which refuses one it cannot parse, so
// a stored address that is not an absolute http or https URL makes every read of a build information with work items
// fail: measured, "not a uri" answers 500 "Invalid URI: The format of the URI could not be determined." and a padded
// address answers 500 "Invalid port specified."
type jiraBaseUrlValidator struct{}

var _ validator.String = jiraBaseUrlValidator{}

func (jiraBaseUrlValidator) Description(context.Context) string {
	return "must be an http or https URL without a user name, password, query or fragment, or an empty string"
}

func (v jiraBaseUrlValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v jiraBaseUrlValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}

	problem := ""
	var parsed *url.URL
	switch {
	case !isVisibleASCII.MatchString(value):
		problem = "it contains white space or a character that is not visible ASCII. Octopus stores the text, and then every request it makes to Jira fails with an invalid URI"
	case strings.ContainsAny(value, "?#"):
		problem = "it has a query or a fragment, and Octopus adds the REST API path to the end of the stored text, so the path becomes part of the query or the fragment is dropped"
	default:
		parsed, problem = parseJiraBaseURL(value)
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Jira base URL",
			fmt.Sprintf("Attribute %s %s: %s. Octopus stores the address without an error and uses it for every request to Jira and for the links it shows next to a work item.", req.Path, v.Description(ctx), problem))
		return
	}

	if strings.EqualFold(parsed.Scheme, "http") {
		resp.Diagnostics.AddAttributeWarning(req.Path, "Jira base URL may not work as expected",
			fmt.Sprintf("Attribute %s: Octopus sends the Jira user name and password to this address as Basic authentication, over an unencrypted connection. Whoever can watch that traffic can read them.", req.Path))
	}
}

// parseJiraBaseURL says what is wrong with a Jira address that has to be an absolute http or https URL.
func parseJiraBaseURL(value string) (*url.URL, string) {
	parsed, err := url.Parse(value)
	switch {
	case err != nil:
		return nil, "it is not a valid URL"
	case !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https"):
		return nil, "it does not start with http:// or https://"
	case parsed.Hostname() == "":
		return nil, "it has no host"
	case parsed.User != nil:
		return nil, "it contains a user name or password, and Octopus builds the work item links from the stored text, so the credentials end up in the links it shows to everyone who can see a release"
	}
	return parsed, ""
}

// dotNetOnlyRegexSyntax matches the constructs Go's regexp does not have, so a prefix holding one of them cannot be
// checked here and is left to Octopus, which compiles it with .NET.
var dotNetOnlyRegexSyntax = regexp.MustCompile(`\(\?[=!]|\(\?<|\\[1-9]|\\g|\(\?\(|\\[AGKZ]`)

// regexMetacharacter matches one of the characters that mean something in a regular expression but are usually typed
// as themselves, unless a backslash before it escapes it.
var regexMetacharacter = regexp.MustCompile(`(?:^|[^\\])[.*+?^${}()|\[\]]`)

// jiraReleaseNotePrefixValidator checks the prefix Octopus strips from a work item comment to find the release note.
// Octopus does not store it as the text it is: it compiles "^" + prefix as a .NET regular expression, case
// insensitively, every time it reads the comments of a linked work item. Measured on a source-built server: a stored
// "[" answers 400 "Invalid pattern '^[' at offset 2. Unterminated [] set." on every read of a build information with
// work items, while ".*" and "Release.*" store and silently empty every release note they match.
type jiraReleaseNotePrefixValidator struct{}

var _ validator.String = jiraReleaseNotePrefixValidator{}

func (jiraReleaseNotePrefixValidator) Description(context.Context) string {
	return "must be a valid regular expression, or an empty string"
}

func (v jiraReleaseNotePrefixValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v jiraReleaseNotePrefixValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if value == "" || dotNetOnlyRegexSyntax.MatchString(value) {
		return
	}

	if _, err := regexp.Compile(value); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Jira release note prefix",
			fmt.Sprintf("Attribute %s is not a valid regular expression: %s. Octopus compiles the prefix as the start of a .NET regular expression when it reads the comments of a linked work item, and a pattern it cannot compile makes every read of a build information with work items fail with a 400. Escape the characters that have a special meaning, such as [ with \\[.", req.Path, err))
		return
	}

	if regexMetacharacter.MatchString(value) {
		resp.Diagnostics.AddAttributeWarning(req.Path, "Jira release note prefix is a regular expression",
			fmt.Sprintf("Attribute %s: Octopus compiles the prefix as the start of a case-insensitive .NET regular expression, so the characters that mean something in one change what is stripped from a comment. Write the prefix the way a regular expression spells it, such as \\\\[ for a literal backslash, or drop the special characters to match the text as it is.", req.Path))
	}
}

// jiraReleaseNoteUsernameValidator checks the user name Octopus authenticates to Jira with. Octopus only checks that
// it is not empty, so a blank one passes its preconditions and is sent as the user name of the Basic authentication
// header, and Jira then refuses every request.
type jiraReleaseNoteUsernameValidator struct{}

var _ validator.String = jiraReleaseNoteUsernameValidator{}

func (jiraReleaseNoteUsernameValidator) Description(context.Context) string {
	return "must be the user name to authenticate with against Jira, without blank values or control characters"
}

func (v jiraReleaseNoteUsernameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v jiraReleaseNoteUsernameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}

	problem := ""
	switch {
	case strings.TrimSpace(value) == "":
		problem = "it is only white space, and Octopus only checks that the user name is not empty, so it sends this as the user name of the Basic authentication header and Jira refuses every request"
	case strings.ContainsFunc(value, unicode.IsControl):
		problem = "it contains a control character, and Octopus puts it into the Basic authentication header as it is"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Jira user name",
			fmt.Sprintf("Attribute %s %s: %s.", req.Path, v.Description(ctx), problem))
	}
}