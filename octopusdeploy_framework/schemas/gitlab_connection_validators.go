package schemas

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The GitLab connection is one of the few places where Octopus stores what the client sends almost
// unchanged: the name and the application ID are trimmed, the URL is normalised by .NET's Uri, and the
// name and the URL go into 200 and 500 character columns. A value Octopus normalises differently from
// the way Terraform holds it never reaches an empty plan, and a value Octopus refuses with a 500 costs
// the caller a confusing apply, so both are refused here while planning instead.

const (
	// gitLabNameColumnLength is the length of the Name and ApplicationId columns of the
	// Octopus.dbo.GitLabConnection table. A longer value fails the save with a SQL Server
	// truncation error rather than a validation message.
	gitLabNameColumnLength = 200
	// gitLabBaseUrlColumnLength is the length of the BaseUrl column of the same table.
	gitLabBaseUrlColumnLength = 500
)

// gitLabTrimmedTextValidator checks the display name and the application ID. Octopus trims both as it
// stores them and keeps at most 200 characters, so a value that is blank once trimmed is refused, and
// one that is longer than the column fails the save with a database error.
type gitLabTrimmedTextValidator struct{}

var _ validator.String = gitLabTrimmedTextValidator{}

func (gitLabTrimmedTextValidator) Description(context.Context) string {
	return fmt.Sprintf("must contain at least one character that is not white space and at most %d characters once Octopus trims it", gitLabNameColumnLength)
}

func (v gitLabTrimmedTextValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v gitLabTrimmedTextValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	trimmed := strings.TrimSpace(req.ConfigValue.ValueString())
	if trimmed == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid value",
			fmt.Sprintf("Attribute %s must contain at least one character that is not white space: Octopus trims it and refuses a value that is empty once trimmed.", req.Path))
		return
	}
	if utf8.RuneCountInString(trimmed) > gitLabNameColumnLength {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid value",
			fmt.Sprintf("Attribute %s has %d characters once Octopus trims it, and Octopus stores at most %d: a longer value fails the save with a database error.", req.Path, utf8.RuneCountInString(trimmed), gitLabNameColumnLength))
	}
}

// gitLabNonBlankTextValidator checks the two secrets. Octopus trims them as it stores them and refuses
// one that is empty once trimmed, which a length check on the raw value does not catch.
type gitLabNonBlankTextValidator struct{}

var _ validator.String = gitLabNonBlankTextValidator{}

func (gitLabNonBlankTextValidator) Description(context.Context) string {
	return "must contain at least one character that is not white space"
}

func (v gitLabNonBlankTextValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v gitLabNonBlankTextValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if strings.TrimSpace(req.ConfigValue.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid value",
			fmt.Sprintf("Attribute %s must contain at least one character that is not white space: Octopus trims it and refuses a value that is empty once trimmed.", req.Path))
	}
}

// gitLabBaseURLValidator checks the URL of the GitLab instance. Octopus normalises it with .NET's Uri
// and stores the result in a 500 character column, so a value Octopus normalises to something else
// never matches the state, and a value Octopus refuses costs the caller a confusing apply. The
// validator refuses what cannot round-trip and what should not be sent at all.
type gitLabBaseURLValidator struct{}

var _ validator.String = gitLabBaseURLValidator{}

func (gitLabBaseURLValidator) Description(context.Context) string {
	return "must be an absolute http:// or https:// URL without a user name, a backslash, a dot path segment, white space or a character outside ASCII"
}

func (v gitLabBaseURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v gitLabBaseURLValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	problem := ""

	switch {
	case strings.ContainsAny(value, "\\\n\r\t"):
		problem = "it contains a backslash or a control character, which .NET's Uri does not keep the way Terraform holds it"
	case !utf8.ValidString(value):
		problem = "it is not valid UTF-8"
	default:
		for _, r := range value {
			if r > 127 {
				problem = fmt.Sprintf("it contains %q, and .NET's Uri punycode-encodes a host and percent-encodes a path, so the stored URL never matches this one", string(r))
				break
			}
		}
	}

	if problem == "" {
		parsed, err := url.Parse(strings.TrimSpace(value))
		switch {
		case err != nil:
			problem = "it is not a valid URL"
		case parsed.Scheme != "http" && parsed.Scheme != "https":
			problem = "its scheme is not http or https"
		case parsed.Host == "":
			problem = "it has no host"
		case parsed.User != nil:
			problem = "it carries a user name or a password, which Octopus stores and shows in plain text, and repeats in its error messages"
		case hasDotPathSegment(parsed.Path):
			problem = "it has a '.' or '..' path segment, which .NET's Uri removes, so the stored URL never matches this one"
		default:
			if normalized := NormalizeGitLabBaseURL(value); utf8.RuneCountInString(normalized) > gitLabBaseUrlColumnLength {
				problem = fmt.Sprintf("it is %d characters once Octopus normalises it, and Octopus stores at most %d: a longer value fails the save with a database error", utf8.RuneCountInString(normalized), gitLabBaseUrlColumnLength)
			}
		}
	}

	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid GitLab URL",
			fmt.Sprintf("Attribute %s %s. %s", req.Path, v.Description(ctx), problem))
	}
}

// hasDotPathSegment reports whether a path holds a '.' or '..' segment, which .NET's Uri removes.
func hasDotPathSegment(path string) bool {
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." {
			return true
		}
	}
	return false
}

// NormalizeGitLabBaseURL mirrors GitLabUrls.NormalizeBaseUrl, which stores
// `Uri.GetLeftPart(UriPartial.Path).TrimEnd('/') + "/"`: the scheme and host in lower case, the
// default port dropped, a port written as a number (so :0443 is :443), no query or fragment, and
// exactly one trailing slash. An unparseable value is returned trimmed, so it only ever compares
// equal to itself.
func NormalizeGitLabBaseURL(value string) string {
	value = strings.TrimSpace(value)
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return value
	}

	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	port := parsed.Port()
	if port != "" {
		if number, convErr := strconv.Atoi(port); convErr == nil {
			port = strconv.Itoa(number)
		}
	}
	if port != "" && !(scheme == "https" && port == "443") && !(scheme == "http" && port == "80") {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}

	userInfo := ""
	if parsed.User != nil {
		userInfo = parsed.User.String() + "@"
	}

	return scheme + "://" + userInfo + host + strings.TrimRight(parsed.EscapedPath(), "/") + "/"
}