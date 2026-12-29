package schemas

import (
	"context"
	"fmt"
	"net"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The LDAP authentication settings are stored without checking, and Octopus hands them straight to the LDAP client
// library it uses: the server text to a host name lookup, the port to a socket, the constraint time limit to a
// multiplication and then to a thread sleep, and the filters to a string replace. Measured on a source-built server
// with a mock directory capturing the wire:
//
//   - constraint_time_limit accepts any integer and the next LDAP operation then throws an unhandled
//     ArgumentOutOfRangeException in a thread of the LDAP client library, which ends the Octopus process. A negative
//     value did exactly that (-1 reached the sleep as -10 after Octopus multiplies by 1000 in Int32 arithmetic), and
//     any value of 2147484 or more wraps negative the same way, because 2147484 * 1000 does not fit an Int32. Octopus
//     itself refuses more than an Int32 with a 500 from its JSON conversion. The safe range is 0 to 2147483.
//   - port accepts any integer; an unusable one makes every LDAP operation fail with an unhandled
//     ArgumentOutOfRangeException for the port, which the request answers with a bare error and the process survives.
//   - server stores any text. "ldap://host", " host " and "host:636" all store and then fail every sign-in and lookup
//     with a host name resolution error (error code 91), and an empty one answers a bare HTTP 400.
//   - an empty user_filter stores as null and the LDAP client library then sends a search whose filter is not a valid
//     filter at all (the raw bytes "87 0b objectclass", outside any BER structure), which a directory refuses; an empty
//     group_filter makes Octopus call Replace on the null filter and answer a 500 null reference error. A filter
//     without a star goes out as written, because Octopus replaces each star with the name it looks for, so the first
//     entry the directory answers is used for every name.
//   - with security_protocol "None" the bind DN, the bind password and every user's password travel in clear text;
//     they were captured on the wire that way. ignore_ssl_errors makes Octopus accept any certificate the directory
//     presents, a self-signed one included.
//   - the search token itself is safe: Octopus escapes "\ * ( ) NUL" before replacing the star, so a token such as
//     "*)(objectClass=*" reached the directory as a literal value inside one filter component and not as filter syntax.
//
// What the settings do together is what Review answers, and the secret of the bind goes with the address of the
// server, as SecretAddress says.

// ldapServerValidator checks the host name Octopus connects to. Octopus stores any text and hands it to the LDAP
// client library as a host name, so a scheme, a port, white space or a path in it fails every connection with a host
// name resolution error instead. An empty string is allowed: it is the unset state, and the plan warns when the
// extension is enabled with it.
type ldapServerValidator struct{}

var _ validator.String = ldapServerValidator{}

func (ldapServerValidator) Description(context.Context) string {
	return "must be a host name or an IP address without a scheme, port, path, white space or control characters, or an empty string"
}

func (v ldapServerValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v ldapServerValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}

	problem := ""
	switch {
	case strings.ContainsFunc(value, unicode.IsSpace) || strings.ContainsFunc(value, unicode.IsControl):
		problem = "it contains white space or a control character, and Octopus stores the text as written and looks the host up with it, so every connection fails"
	case strings.Contains(value, "://"):
		problem = "it is a URL, and Octopus passes the text to the LDAP client library as the host name to connect to, so the scheme makes every connection fail with a host name resolution error. Write the host name only and set the port and the security protocol with their own settings"
	case strings.ContainsAny(value, "/@?#"):
		problem = "it holds a path, credentials, a query or a fragment, and Octopus passes the text to the LDAP client library as the host name to connect to, so every connection fails with a host name resolution error"
	case strings.HasPrefix(value, "[") || strings.HasSuffix(value, "]"):
		if net.ParseIP(strings.Trim(value, "[]")) == nil {
			problem = "it is bracketed, and only a bracketed IPv6 address such as [::1] is valid here; a host name is written without brackets"
		}
	case strings.Contains(value, ":"):
		if net.ParseIP(value) == nil {
			problem = "it names a host and a port, and Octopus connects to the host on the port of the `port` setting, so the text fails every connection with a host name resolution error. Write the host name only and set `port`"
		}
	case len(value) > 253:
		problem = "it is longer than the 253 characters a host name may hold"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid LDAP server",
			fmt.Sprintf("Attribute %s %s: %s.", req.Path, v.Description(ctx), problem))
	}
}

// ldapSearchFilterValidator checks a filter Octopus searches the directory with. Octopus stores an empty one as null,
// and the null then breaks every search the filter serves: the LDAP client library sends a search whose filter is not
// a valid filter at all for the user filter, and Octopus calls Replace on the null for the group filters and answers a
// 500 null reference error. Only white space fails the same way, as the client library cannot parse it either.
type ldapSearchFilterValidator struct {
	attr   string
	label  string
	stored string
}

var _ validator.String = ldapSearchFilterValidator{}

func (v ldapSearchFilterValidator) Description(context.Context) string {
	return "must not be empty or only white space"
}

func (v ldapSearchFilterValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v ldapSearchFilterValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if strings.TrimSpace(value) != "" {
		return
	}

	detail := fmt.Sprintf("Attribute %s must not be empty. ", v.attr)
	if value == "" {
		detail += v.stored
	} else {
		detail += "it is only white space, which the LDAP client library cannot parse as a filter either, so every search the filter serves fails."
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid LDAP "+v.label, detail)
}

// sameLDAPHost says whether two values of the LDAP server setting name the same host. The host name is case
// insensitive, and white space around it makes no difference to the lookup, though the provider refuses padded
// values while planning.
func sameLDAPHost(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// reviewLDAPSettings warns about the LDAP settings that store cleanly and then misbehave: credentials in clear text,
// certificate validation switched off, an extension without an address to connect to, and filters that hold no star
// for the name Octopus looks for. While the extension is off Octopus ignores the settings and never connects to the
// directory, so every warning stays away, as it does for the other authentication extensions.
func reviewLDAPSettings(settings ConfigurationSettings) []ConfigurationWarning {
	var warnings []ConfigurationWarning
	warn := func(summary string, detail string) {
		warnings = append(warnings, ConfigurationWarning{Summary: summary, Detail: detail})
	}

	enabled, _ := settings.Bool("is_enabled")
	if !enabled {
		return warnings
	}

	protocol, _ := settings.String("security_protocol")
	ignoreSslErrors, _ := settings.Bool("ignore_ssl_errors")

	if protocol == "None" {
		warn("LDAP credentials travel in clear text",
			"security_protocol is \"None\", so Octopus connects to the directory without TLS: the bind DN, the bind password and the password of every user who signs in travel in clear text, and whoever can watch that traffic can read them and answer the directory. Measured on a source-built server: the bind password was captured on the wire that way. Set security_protocol to \"SSL\" (implicit TLS, which Octopus uses on the LDAPS port) or to \"StartTLS\" (TLS negotiated on the ordinary port).")
	}
	if (protocol == "SSL" || protocol == "StartTLS") && ignoreSslErrors {
		warn("LDAP certificate validation is switched off",
			"ignore_ssl_errors is on, so Octopus accepts any certificate the directory presents, a self-signed one included: whoever controls the network between Octopus and the directory can impersonate the directory, read the bind password and every user password, and answer the searches. Measured on a source-built server: the sign-in succeeded against a self-signed certificate only because of this setting. Turn it off and install a certificate the server trusts, or pin the CA it is signed with.")
	}

	for _, setting := range []struct{ name, detail string }{
		{"server", "Octopus looks up the empty host name and every LDAP operation fails: measured on a source-built server, the user lookup answered a bare HTTP 400 and the server log held a host name resolution failure."},
		{"user_base_dn", "the user search has no base to search from and fails: measured on a source-built server, the user lookup answered a bare HTTP 400 while the base was null."},
		{"group_base_dn", "the group search has no base to search from and fails the same way."},
	} {
		value, known := settings.String(setting.name)
		if known && strings.TrimSpace(value) == "" {
			warn(fmt.Sprintf("LDAP is enabled but %s is empty", setting.name),
				fmt.Sprintf("%s is empty while the extension is enabled. %s", setting.name, setting.detail))
		}
	}

	for _, filter := range []struct{ name, detail string }{
		{"user_filter", "Octopus replaces each '*' of the filter with the name it looks for, so with no star the search goes out as written (measured on a source-built server) and does not depend on the name at all: the first entry the directory answers is then used for every sign-in, and whoever knows that entry's password signs in with it under any user name."},
		{"group_filter", "Octopus replaces each '*' with the group name it looks for, so with no star the search goes out as written and every group lookup answers the same entry."},
		{"nested_group_filter", "Octopus replaces each '*' with the distinguished name of the group it starts from, so with no star the nested group search does not depend on that group and answers the same parents for every group."},
	} {
		value, known := settings.String(filter.name)
		if known && strings.TrimSpace(value) != "" && !strings.Contains(value, "*") {
			warn(fmt.Sprintf("%s holds no '*'", filter.name),
				fmt.Sprintf("%s is set without a '*'. %s", filter.name, filter.detail))
		}
	}

	return warnings
}