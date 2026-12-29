package schemas

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// mavenFeedURIValidator guards the address of a Maven feed. Octopus trims the address, removes its trailing
// slashes and appends the path of each package's artifacts to it when it reads the repository, so an address
// carrying a query or a fragment swallows that path, and one with another scheme can never be requested at all.
// The server refuses a missing or relative address; none of the rest is checked.
type mavenFeedURIValidator struct{}

func (v mavenFeedURIValidator) Description(_ context.Context) string {
	return "the absolute address of the root of a Maven repository, without a query, a fragment or credentials"
}

func (v mavenFeedURIValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v mavenFeedURIValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := strings.TrimSpace(req.ConfigValue.ValueString())
	parsed, err := url.Parse(value)
	if err != nil || !parsed.IsAbs() {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address must be an absolute URL of the root of a Maven repository, for example \"https://repo.example.org/maven2\". Octopus refuses one that is not.")
		return
	}

	if !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
		resp.Diagnostics.AddAttributeWarning(req.Path,
			"The feed address uses a scheme Octopus cannot request",
			"Octopus requests the feed address over HTTP or HTTPS only; a feed with this address can never download a package.")
		return
	}

	if parsed.Host == "" {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address must name the host of the Maven repository.")
		return
	}

	if parsed.RawQuery != "" || parsed.Fragment != "" {
		resp.Diagnostics.AddAttributeError(req.Path,
			"Invalid URL",
			"The feed address cannot carry a query or a fragment: Octopus appends the path of a package's artifacts to it when it reads the repository, and the result cannot be requested.")
		return
	}

	if parsed.User != nil {
		resp.Diagnostics.AddAttributeWarning(req.Path,
			"The feed address carries credentials",
			"Octopus authenticates with the username and password of the feed, not with credentials in the address, so the address should not carry any.")
	}
}

// mavenFeedNameValidator refuses a name Octopus refuses as it stores it. Octopus counts the name in UTF-16 code
// units, caps it at 44 characters, validates it as a path segment, and refuses a name that resolves to the
// current or parent directory. The provider refuses the characters no platform Octopus runs on accepts, so a
// name never fails at apply time.
type mavenFeedNameValidator struct{}

var _ validator.String = mavenFeedNameValidator{}

func (mavenFeedNameValidator) Description(context.Context) string {
	return "must be at most 44 characters and contain only characters a file name can hold on every platform Octopus runs on"
}

func (v mavenFeedNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (mavenFeedNameValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	problem := ""
	switch {
	case len(utf16.Encode([]rune(value))) > 44:
		problem = fmt.Sprintf("it is %d characters long; Octopus counts characters in UTF-16 code units and refuses a name of more than 44", len(utf16.Encode([]rune(value))))
	case containsInvalidFeedNameChar(value):
		problem = "it contains invalid characters; Octopus validates the name as a path segment and refuses the characters that are invalid in file names on any platform its server runs on"
	case isRelativeFeedName(value):
		problem = "it resolves to the current or parent directory, which Octopus refuses"
	}
	if problem == "" {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid Feed Name",
		fmt.Sprintf("Attribute %s %s: %s.", req.Path, mavenFeedNameValidator{}.Description(ctx), problem))
}

// containsInvalidFeedNameChar reports whether value holds a character the server's PathSegmentValidator refuses
// on every platform Octopus runs on: the control characters and the characters Windows refuses in file names,
// plus the braces the validator adds.
func containsInvalidFeedNameChar(value string) bool {
	return strings.ContainsFunc(value, func(r rune) bool {
		return r < 0x20 || strings.ContainsRune("<>:\"/\\|?{}*", r)
	})
}

// isRelativeFeedName mirrors PathSegmentValidator.IsRelativePathSegment: a name of dots and white space that
// holds a dot resolves to the current or parent directory.
func isRelativeFeedName(value string) bool {
	if !strings.Contains(value, ".") {
		return false
	}
	for _, r := range value {
		if r != '.' && !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}