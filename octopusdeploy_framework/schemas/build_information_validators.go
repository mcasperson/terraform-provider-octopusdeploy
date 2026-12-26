package schemas

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The lengths of the two columns in the database of Octopus, in UTF-16 units. A longer value is a server error.
const (
	buildInformationPackageIDLength = 450
	buildInformationVersionLength   = 350
)

var (
	// Octopus checks a package ID with the same expression, but .NET needs exponential time to refuse a long run of
	// underscores, and its $ also matches in front of a line break at the end.
	buildInformationPackageID = regexp.MustCompile(`^[\p{L}\p{Mn}\p{Nd}\p{Pc}]+([/_.:-]+[\p{L}\p{Mn}\p{Nd}\p{Pc}]+)*$`)
	buildInformationVersion   = regexp.MustCompile(`^v?([0-9]+(?:\.[0-9]+){0,3})(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)
	urlScheme                 = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*):`)
)

// packageIDProblem says why Octopus refuses a package ID, or why it can't belong to a package.
func packageIDProblem(value string) string {
	switch {
	case len(utf16.Encode([]rune(value))) > buildInformationPackageIDLength:
		return fmt.Sprintf("it is longer than %d characters", buildInformationPackageIDLength)
	case strings.IndexFunc(value, func(r rune) bool { return r > 0xFFFF }) >= 0 || !buildInformationPackageID.MatchString(value):
		return "it must consist of letters, digits and underscores, joined by `_`, `.`, `/`, `-` or `:`, such as `MyPackage` or `MyPackage.Sample`"
	}
	return ""
}

// packageVersionProblem follows the parser of Octopus, except that it refuses the white space Octopus removes.
func packageVersionProblem(value string) string {
	match := buildInformationVersion.FindStringSubmatch(value)
	if match == nil {
		return "it is not a version Octopus can read, such as `1.0.0` or `1.0.0-beta.1+build`. White space is not allowed"
	}
	if len(value) > buildInformationVersionLength {
		return fmt.Sprintf("it is longer than %d characters", buildInformationVersionLength)
	}
	for _, number := range strings.Split(match[1], ".") {
		if _, err := strconv.ParseInt(number, 10, 32); err != nil {
			return "each number in it can be 2147483647 at most"
		}
	}
	return ""
}

// buildInformationTextValidator refuses a value that has a problem.
type buildInformationTextValidator struct {
	description string
	problem     func(string) string
}

func (v buildInformationTextValidator) Description(context.Context) string { return v.description }

func (v buildInformationTextValidator) MarkdownDescription(context.Context) string {
	return v.description
}

func (v buildInformationTextValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if problem := v.problem(req.ConfigValue.ValueString()); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Attribute Value", fmt.Sprintf("Attribute %s is not valid: %s.", req.Path, problem))
	}
}

func spaceIDProblem(value string) string {
	if !regexp.MustCompile(`^(?i:Spaces)-[0-9]+$`).MatchString(value) {
		return "it must be the ID of a space, such as `Spaces-1`. Leave the attribute out to use the space of the provider"
	}
	return ""
}

// buildInformationURLValidator checks an address that Octopus shows as a link, or makes links from. Octopus stores any
// text. No message has an attribute path when the value holds a password, because Terraform then prints it.
type buildInformationURLValidator struct {
	repository bool
}

func (v buildInformationURLValidator) Description(context.Context) string {
	return "must not run a script, contain a password or start or end with white space"
}

func (v buildInformationURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v buildInformationURLValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()

	scheme := ""
	if match := urlScheme.FindStringSubmatch(value); match != nil {
		scheme = strings.ToLower(match[1])
	}
	user, hasPassword := urlUser(value)

	problem := ""
	switch {
	case strings.TrimSpace(value) != value || strings.IndexFunc(value, unicode.IsControl) >= 0:
		problem = "it contains a line break or another control character, or starts or ends with white space, which breaks the links"
	case scheme == "javascript" || scheme == "vbscript" || scheme == "data":
		problem = "Octopus shows it as a link, and this one runs a script in the browser of whoever opens it"
	case hasPassword:
		problem = "it contains a password. Octopus stores it as plain text and shows it in links, releases and release notes"
	}
	if problem != "" {
		resp.Diagnostics.AddError("Invalid URL", fmt.Sprintf("Attribute %s is not valid: %s.", req.Path, problem))
		return
	}

	web := scheme == "http" || scheme == "https"
	switch {
	case web && user:
		resp.Diagnostics.AddWarning("URL With a User Name", fmt.Sprintf("Attribute %s contains a user name. Everyone who can see the record or a release that uses it can read it. Remove it if it is an access token.", req.Path))
	case !web && !v.repository:
		resp.Diagnostics.AddWarning("Not a Web Address", fmt.Sprintf("Attribute %s does not start with http:// or https://, so the link to the build in Octopus does not work.", req.Path))
	}
	if web && v.repository && (strings.HasSuffix(value, "/") || strings.ContainsAny(value, "?#")) {
		resp.Diagnostics.AddWarning("Commit Links Do Not Work", fmt.Sprintf("Octopus adds /commit/<commit> to the end of %s, so a slash at the end, a query or a fragment breaks the links.", req.Path))
	}
}

// urlUser says whether an address names a user, and whether it holds a password. It does not depend on the rest of the
// address being valid.
func urlUser(value string) (user bool, password bool) {
	_, rest, found := strings.Cut(value, "://")
	if !found {
		return false, false
	}
	if end := strings.IndexAny(rest, `/?#\`); end >= 0 {
		rest = rest[:end]
	}
	at := strings.LastIndex(rest, "@")
	if at < 0 {
		return false, false
	}
	_, secret, _ := strings.Cut(rest[:at], ":")
	return true, secret != ""
}

// BitbucketServerRootProblem says whether Octopus fails on a Git repository. It parses the root as an absolute URI when
// it contains /scm/, and answers a server error when it can't.
func BitbucketServerRootProblem(vcsType string, vcsRoot string) string {
	if vcsType != "Git" || !strings.Contains(strings.ToLower(vcsRoot), "/scm/") || strings.HasPrefix(vcsRoot, "/") {
		return ""
	}
	parsed, err := url.Parse(vcsRoot)
	if err == nil && parsed.Scheme != "" {
		port := parsed.Port()
		if _, err = strconv.ParseUint(port, 10, 16); port == "" || err == nil {
			return ""
		}
	}
	return "Octopus reads a vcs_root that contains /scm/ as the address of a Bitbucket Server, and fails when it is not a complete URL such as https://bitbucket.example.com/scm/project/repository."
}

// buildInformationWarningValidator warns about a value that Octopus accepts and that does not do what it seems to.
type buildInformationWarningValidator struct {
	summary string
	warning func(string) string
}

func (v buildInformationWarningValidator) Description(context.Context) string { return v.summary }

func (v buildInformationWarningValidator) MarkdownDescription(context.Context) string {
	return v.summary
}

func (v buildInformationWarningValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if warning := v.warning(req.ConfigValue.ValueString()); warning != "" {
		resp.Diagnostics.AddAttributeWarning(req.Path, v.summary, warning)
	}
}

var vcsTypeSpelling = buildInformationWarningValidator{"Commits Are Not Linked", func(value string) string {
	for _, known := range []string{"Git", "TFVC"} {
		if value != known && strings.EqualFold(strings.TrimSpace(value), known) {
			return fmt.Sprintf("Octopus only links commits when vcs_type is written exactly as %q.", known)
		}
	}
	return ""
}}

var commitWhiteSpace = buildInformationWarningValidator{"White Space in a Commit", func(value string) string {
	if strings.IndexFunc(value, unicode.IsSpace) >= 0 {
		return "Octopus keeps the white space and puts it in the link to the commit, which then does not work. Use trimspace() for a value that comes from a file or a command."
	}
	return ""
}}

var commitVariables = buildInformationWarningValidator{"Variable Expression in a Commit", func(value string) string {
	if strings.Contains(value, "#{") {
		return "Octopus replaces #{...} in a commit message with the value of the variable when the release notes of a release include it. Everyone who can see the release can then read that value, unless the variable is sensitive."
	}
	return ""
}}
