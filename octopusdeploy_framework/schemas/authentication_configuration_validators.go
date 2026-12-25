package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// Octopus stores all of these settings unchecked. A wrong one either opens the server or stops people from signing in,
// so they are refused while planning.

var (
	isVisibleASCII = regexp.MustCompile(`^[\x21-\x7E]+$`)
	isURLHost      = regexp.MustCompile(`^([A-Za-z0-9._-]+|[0-9A-Fa-f:.]+)$`)
	isCookieDomain = regexp.MustCompile(`^\.?([A-Za-z0-9_]([A-Za-z0-9_-]{0,61}[A-Za-z0-9_])?\.)*[A-Za-z0-9_]([A-Za-z0-9_-]{0,61}[A-Za-z0-9_])?$`)
)

// trustedRedirectURLValidator checks an address Octopus may send people to after they sign in. Octopus trusts every
// address that starts with the text of the entry, and compares with the rules of a language, which skip invisible
// characters. So "https://" and a zero-width space both trust every site.
type trustedRedirectURLValidator struct{}

var _ validator.String = trustedRedirectURLValidator{}

func (trustedRedirectURLValidator) Description(context.Context) string {
	return "must be an http or https URL with a host, in visible ASCII characters and without a user name or password"
}

func (v trustedRedirectURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v trustedRedirectURLValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	// The field has a message of its own for a blank entry.
	if strings.TrimSpace(value) == "" {
		return
	}

	if !isVisibleASCII.MatchString(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid trusted redirect URL",
			fmt.Sprintf("Attribute %s %s. Octopus ignores some invisible characters when it compares addresses, which can make it trust every site. Write an international host name in its punycode form (xn--...).", req.Path, v.Description(ctx)))
		return
	}

	parsed, problem := parseWebURL(value)
	if problem == "" && !isURLHost.MatchString(parsed.Hostname()) {
		problem = "its host is not a host name. Octopus does not support wildcards"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid trusted redirect URL",
			fmt.Sprintf("Attribute %s %s: %s. Octopus trusts every address that starts with this text.", req.Path, v.Description(ctx), problem))
		return
	}

	if parsed.Path == "" {
		resp.Diagnostics.AddAttributeWarning(req.Path, "The trusted redirect URL also trusts other sites",
			fmt.Sprintf("Octopus trusts every address that starts with this text. Without a / after the host, %q also trusts %q and %q, which can belong to anyone. End the host with a /.", value, value+".attacker.example", value+"@attacker.example"))
	}
	if origin := parsed.Scheme + "://" + strings.ToLower(parsed.Host); !strings.HasPrefix(value, origin) {
		resp.Diagnostics.AddAttributeWarning(req.Path, "The trusted redirect URL is never used",
			fmt.Sprintf("Octopus compares upper and lower case, and browsers write the scheme and the host in lower case. Write %q instead.", origin))
	}
}

// cookieDomainValidator checks the Domain attribute of the cookies people sign in with. Octopus writes it to the header
// as it is: a line break makes every sign-in fail, a semicolon adds attributes to the cookie, and a browser drops a
// cookie whose domain is a URL or has a port.
type cookieDomainValidator struct{}

var _ validator.String = cookieDomainValidator{}

func (cookieDomainValidator) Description(context.Context) string {
	return "must be a domain name, such as example.com, or an empty string"
}

func (v cookieDomainValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v cookieDomainValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if value == "" || (len(value) <= 253 && isCookieDomain.MatchString(value)) {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid cookie domain",
		fmt.Sprintf("Attribute %s %s, but it is %q. It must not have a scheme, port, path, white space or line break, and an international name must be in its punycode form (xn--...). Octopus does not check it, and with another value nobody can sign in to the portal.", req.Path, v.Description(ctx), value))
}

// oidcIssuerURLValidator checks the issuer Octopus puts in its tokens. Octopus adds the paths of its discovery document
// to the end of the text.
type oidcIssuerURLValidator struct{}

var _ validator.String = oidcIssuerURLValidator{}

func (oidcIssuerURLValidator) Description(context.Context) string {
	return "must be an http or https URL without a query, fragment, user name or password, or an empty string"
}

func (v oidcIssuerURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v oidcIssuerURLValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	if value == "" {
		return
	}

	problem := "it contains white space or a character that is not visible ASCII"
	if isVisibleASCII.MatchString(value) {
		if _, problem = parseWebURL(value); problem == "" && strings.ContainsAny(value, "?#") {
			problem = "it has a query or a fragment, and Octopus adds /.well-known/jwks to the end of it"
		}
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid OIDC issuer URL",
			fmt.Sprintf("Attribute %s %s: %s. Octopus does not check it, and every token it issues would be refused.", req.Path, v.Description(ctx), problem))
	}
}
