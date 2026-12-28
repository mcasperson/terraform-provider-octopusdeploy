package schemas

import (
	"context"
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The web portal settings end up in the headers of every response of the server, and in the address a request is
// attributed to. Octopus stores most of them without checking, so a value that cannot work is refused while
// planning: the header it feeds is then malformed or missing, and the protection the setting names is silently off.

// corsWhitelistValidator checks the comma-separated list of origins that may read the API from a browser. Octopus
// compares each entry with the Origin header exactly, without regard to case, and does not trim white space, and it
// answers Access-Control-Allow-Origin with the matched origin together with Access-Control-Allow-Credentials: true.
// An entry that is not an origin, that holds white space, or that is `*` inside a list can never match.
type corsWhitelistValidator struct{}

var _ validator.String = corsWhitelistValidator{}

func (corsWhitelistValidator) Description(context.Context) string {
	return "must be empty, `*`, or a comma-separated list of http or https origins, such as `https://dashboard.example.com`, without white space, a path or a wildcard"
}

func (v corsWhitelistValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v corsWhitelistValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if value == "" || value == "*" {
		// The plan warns about `*`, which lets any website read responses with the sign-in of the visitor.
		return
	}

	if hasControlCharacter(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid CORS whitelist",
			fmt.Sprintf("Attribute %s holds a line break or a control character. Octopus stores it, but the entry can never match the Origin header of a browser, which cannot hold one.", req.Path))
		return
	}

	for _, entry := range strings.Split(value, ",") {
		if problem := corsWhitelistEntryProblem(entry); problem != "" {
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid CORS whitelist",
				fmt.Sprintf("Attribute %s has an entry %q: %s. Octopus compares the entries with the Origin header of the request exactly, without trimming white space, and answers the origin it matched. An entry that can never match does nothing, and a list that holds one looks like it covers what it does not.", req.Path, entry, problem))
			return
		}
	}
}

func corsWhitelistEntryProblem(entry string) string {
	switch {
	case entry == "":
		return "is empty, from two commas together or a comma at the end"
	case entry != strings.TrimSpace(entry):
		return "holds white space around it, which Octopus does not trim, so it can never match. Write the origins separated by commas, without spaces"
	case strings.ContainsAny(entry, " \t"):
		return "holds white space inside it, and the Origin header of a browser never does, so it can never match"
	case entry == "*":
		return "is `*`, which allows every origin only when it is the whole value. Inside a list it never matches"
	case strings.Contains(entry, "*"):
		return "holds a wildcard, and Octopus compares the entry with the Origin header character by character, so it can never match"
	}

	parsed, problem := parseWebURL(entry)
	if problem != "" {
		return problem
	}
	switch {
	case parsed.RawQuery != "" || parsed.Fragment != "":
		return "has a query or a fragment, and the Origin header never does, so it can never match"
	case parsed.Path != "":
		return "has a path, and a browser writes an Origin without one, so `https://example.com/` can never match. Write the origin without the path"
	}
	if port := parsed.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return "has a port that is not a number between 1 and 65535, and a browser never sends one, so it can never match"
		}
		if (strings.EqualFold(parsed.Scheme, "https") && port == "443") || (strings.EqualFold(parsed.Scheme, "http") && port == "80") {
			return "names the default port of its scheme, and a browser leaves that port out of an Origin, so it can never match. Write it without the port"
		}
	}
	return ""
}

// referrerPolicyTokens are the policies a browser knows, from the Referrer Policy specification. Octopus writes the
// setting to the Referrer-Policy header as it is, and a browser ignores a policy it does not know, so an unknown value
// turns the protection off without a word.
var referrerPolicyTokens = []string{
	"none",
	"no-referrer",
	"no-referrer-when-downgrade",
	"origin",
	"origin-when-cross-origin",
	"unsafe-url",
	"same-origin",
	"strict-origin",
	"strict-origin-when-cross-origin",
}

// referrerPolicyValidator checks the value of the Referrer-Policy header. Octopus stores any text and writes it to the
// header, and refuses a line break or a NUL with it.
type referrerPolicyValidator struct{}

var _ validator.String = referrerPolicyValidator{}

func (referrerPolicyValidator) Description(context.Context) string {
	return "must be one of " + quotedList(referrerPolicyTokens) + ", in any case, or an empty string"
}

func (v referrerPolicyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v referrerPolicyValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}
	for _, token := range referrerPolicyTokens {
		if strings.EqualFold(value, token) {
			return
		}
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid referrer policy",
		fmt.Sprintf("Attribute %s is %q, which is not a policy a browser knows. Octopus writes the text to the Referrer-Policy header as it is, a browser ignores a policy it does not know, and the portal then sends no referrer policy at all instead of the one the setting names. Use one of %s, or an empty string for no header.", req.Path, value, quotedList(referrerPolicyTokens)))
}

// xFrameOptionAllowFromValidator checks the URI of the deprecated X-Frame-Options allow-from directive. Octopus writes
// the text to the X-Frame-Options header and to the frame-ancestors directive of the Content-Security-Policy header
// without escaping it, so a quote or a semicolon in it adds directives of its own to the policy of every page.
type xFrameOptionAllowFromValidator struct{}

var _ validator.String = xFrameOptionAllowFromValidator{}

func (xFrameOptionAllowFromValidator) Description(context.Context) string {
	return "must be a single http or https origin, such as `https://dashboard.example.com`, without white space, a quote, a semicolon, a path or a wildcard, or an empty string"
}

func (v xFrameOptionAllowFromValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v xFrameOptionAllowFromValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if value == "" || value == "*" {
		// The plan warns about `*`, which Octopus reads as removing the framing protection altogether.
		return
	}

	if hasControlCharacter(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid X-Frame-Options allow-from URI",
			fmt.Sprintf("Attribute %s holds a line break or a control character. Octopus refuses a write with one, because it puts the value in a header, and the value also becomes part of the Content-Security-Policy header.", req.Path))
		return
	}
	if strings.ContainsAny(value, "\"';") {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid X-Frame-Options allow-from URI",
			fmt.Sprintf("Attribute %s holds a quote or a semicolon. Octopus writes the value to the frame-ancestors directive of the Content-Security-Policy header without escaping it, so one of these can close the directive early and add directives of its own, such as a `script-src` that allows any script, to the policy of every page of the portal.", req.Path))
		return
	}
	if strings.TrimSpace(value) != value || strings.ContainsAny(value, " \t") {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid X-Frame-Options allow-from URI",
			fmt.Sprintf("Attribute %s must be a single URI. Octopus writes it to the X-Frame-Options header, which holds one URI, and several addresses separated by white space make that header malformed.", req.Path))
		return
	}
	if problem := allowFromOriginProblem(value); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid X-Frame-Options allow-from URI",
			fmt.Sprintf("Attribute %s is %q: %s. Octopus writes it to the X-Frame-Options header and to the frame-ancestors directive of the Content-Security-Policy header as it is.", req.Path, value, problem))
	}
}

func allowFromOriginProblem(value string) string {
	parsed, problem := parseWebURL(value)
	if problem != "" {
		return problem
	}
	switch {
	case strings.Contains(parsed.Hostname(), "*"):
		return "it holds a wildcard, and the X-Frame-Options header does not support one"
	case parsed.RawQuery != "" || parsed.Fragment != "":
		return "it has a query or a fragment, which an allow-from URI never has"
	case parsed.Path != "":
		return "it has a path, and an allow-from URI is an origin. Write it without the path"
	}
	return ""
}

// trustedProxyValidator checks one entry of the list of proxies whose X-Forwarded-For header Octopus believes. When it
// reads the header it parses every entry as an IP network, and an entry it cannot parse never matches, so the proxy is
// not trusted and every request behind it is attributed to the address of the proxy instead of the client.
type trustedProxyValidator struct{}

var _ validator.String = trustedProxyValidator{}

func (trustedProxyValidator) Description(context.Context) string {
	return "must be an IPv4 or IPv6 address, or a network in CIDR notation such as `10.0.0.0/8`"
}

func (v trustedProxyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v trustedProxyValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if _, err := netip.ParseAddr(value); err == nil {
		return
	}
	if _, err := netip.ParsePrefix(value); err == nil {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid trusted proxy",
		fmt.Sprintf("Attribute %s holds %q, which is not an IP address or a network. Octopus stores the text as it is, and when it reads the X-Forwarded-For header it parses every entry as an IP network and skips the ones it cannot parse, so the entry never matches: the proxy is not trusted, and the client address of every request behind it is logged as the address of the proxy. `*` is not a network and does not mean every proxy.", req.Path, value))
}

// hasControlCharacter says whether a value holds a character that cannot be in a header value or a URI.
func hasControlCharacter(value string) bool {
	for _, r := range value {
		if r < 0x20 || r == 0x7F {
			return true
		}
	}
	return false
}

// reviewWebPortalSettings warns about settings that are valid one by one and open the server together.
func reviewWebPortalSettings(settings ConfigurationSettings) []ConfigurationWarning {
	var warnings []ConfigurationWarning
	warn := func(summary string, detail string) {
		warnings = append(warnings, ConfigurationWarning{Summary: summary, Detail: detail})
	}

	if whitelist, _ := settings.String("security.cors_whitelist"); whitelist == "*" {
		warn("The CORS whitelist allows every origin",
			"Octopus answers Access-Control-Allow-Origin with the Origin of the request, whichever site sent it, and always sends Access-Control-Allow-Credentials: true. Any website a visitor opens can then read the responses of the server with the sign-in of the visitor. Name the origins that call the API instead, or leave the attribute out. Ignore this when another resource needs it.")
	}

	if allowFrom, _ := settings.String("security.x_options.x_frame_option_allow_from"); allowFrom != "" {
		if allowFrom == "*" {
			warn("x_frame_option_allow_from removes the framing protection",
				"Octopus reads `*` as removing the X-Frame-Options header altogether, and the frame-ancestors directive of the Content-Security-Policy header then holds no source, so any website can frame the portal and show it to a visitor as their own. Name the origin that may frame the portal instead.")
		}
		if frame, _ := settings.String("security.x_options.x_frame_options"); frame != "" && frame != "None" {
			warn("x_frame_option_allow_from is not read",
				fmt.Sprintf("Octopus reads the allow-from URI only while x_frame_options is `None`, and it is %q, so the setting is stored and does nothing. Set x_frame_options to `None` to use it, or leave x_frame_option_allow_from out.", frame))
		}
	}
	return warnings
}
