package schemas

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The validators here name the attribute in the message and give no attribute path. With a path, Terraform prints the line of
// the configuration, and a connection that is written on one line has its token there.

// azureDevOpsURLValidator checks the base URL of an Azure DevOps connection. Octopus stores any text. When it reads work
// items it sorts the connections by length and parses each base URL until one covers the project of the build
// (GetMostQualifiedConnection), so a text that .NET cannot parse breaks every connection that is shorter.
type azureDevOpsURLValidator struct{}

var _ validator.String = azureDevOpsURLValidator{}

func (v azureDevOpsURLValidator) Description(context.Context) string {
	return "must be the http or https URL of an Azure DevOps organization, collection or project, without credentials, a query or a fragment"
}

func (v azureDevOpsURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v azureDevOpsURLValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	parsed, problem := parseAzureDevOpsURL(req.ConfigValue.ValueString())
	if problem != "" {
		resp.Diagnostics.AddError("Invalid Azure DevOps URL",
			fmt.Sprintf("Attribute %s %s: %s. Octopus stores such a value without an error, and it can stop other connections from working or send the token to other projects.", req.Path, v.Description(ctx), problem))
		return
	}

	warn := func(detail string) {
		resp.Diagnostics.AddWarning("Azure DevOps URL may not work as expected", fmt.Sprintf("Attribute %s: %s", req.Path, detail))
	}
	if strings.EqualFold(parsed.Scheme, "http") {
		warn("Octopus sends the personal access token without encryption to an http address.")
	}

	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	for _, segment := range segments {
		if strings.HasPrefix(segment, "_") {
			warn(fmt.Sprintf("Octopus never uses this connection, because it compares the URL with the address of a project, which has no %q. Use the URL of the project or the organization.", segment))
			return
		}
	}
	if strings.EqualFold(parsed.Hostname(), "dev.azure.com") {
		switch {
		case segments[0] == "":
			warn("it names no organization, so Octopus sends the personal access token along for every organization that a build comes from. Use https://dev.azure.com/<organization>.")
		case len(segments) > 2:
			warn("Octopus never uses this connection, because it compares the URL with the address of a project, which is https://dev.azure.com/<organization>/<project>.")
		}
	}
}

// parseAzureDevOpsURL refuses what .NET cannot parse, and what makes Octopus compare another path than the one written. The
// problem never repeats the value, which can hold a password.
func parseAzureDevOpsURL(value string) (*url.URL, string) {
	if value == "" || strings.TrimSpace(value) != value {
		return nil, "it is empty, or starts or ends with white space"
	}
	if strings.IndexFunc(value, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return nil, "it contains an invisible character"
	}
	parsed, problem := parseWebURL(value)
	if problem != "" {
		return nil, problem
	}
	if strings.ContainsAny(value, "?#") {
		return nil, "it has a query or a fragment, which makes Octopus ignore the last part of the path and use the token for more than this URL"
	}
	if strings.Contains(value, `\`) {
		return nil, "it contains a backslash"
	}
	// Go drops what is in front of an IPv6 address, so compare its host with the one that is written.
	if authority, _, _ := strings.Cut(value[len(parsed.Scheme)+len("://"):], "/"); authority != parsed.Host {
		return nil, "its host is not valid"
	}
	if strings.Contains(parsed.Host, "[") {
		if address, err := netip.ParseAddr(parsed.Hostname()); err != nil || address.Zone() != "" {
			return nil, "its host is not valid"
		}
	} else if !azureDevOpsHost.MatchString(parsed.Hostname()) {
		return nil, "its host is not valid"
	}
	for _, label := range strings.Split(parsed.Hostname(), ".") {
		if len(label) > 63 {
			return nil, "its host is not valid"
		}
	}
	if strings.HasSuffix(parsed.Host, ":") {
		return nil, "its port is empty"
	}
	if port := parsed.Port(); port != "" {
		if number, err := strconv.Atoi(port); err != nil || number > 65535 {
			return nil, "its port is not valid"
		}
	}
	segments := strings.Split(strings.TrimSuffix(strings.TrimPrefix(parsed.Path, "/"), "/"), "/")
	for _, segment := range segments {
		if segment == "." || segment == ".." || segment == "" && len(segments) > 1 {
			return nil, "its path has an empty part, or a part that is only dots"
		}
	}
	return parsed, ""
}

var azureDevOpsHost = regexp.MustCompile(`^[\pL\pN]([\pL\pN_-]*[\pL\pN])?(\.[\pL\pN]([\pL\pN_-]*[\pL\pN])?)*\.?$`)

// normalizeAzureDevOpsURL answers the same text for two URLs that Octopus treats alike. Octopus adds a slash to the base
// URLs in its cache when it reads work items, and answers them like that afterwards.
func normalizeAzureDevOpsURL(value string) string {
	if parsed, problem := parseAzureDevOpsURL(value); problem == "" {
		scheme, host := strings.ToLower(parsed.Scheme), strings.ToLower(parsed.Host)
		if scheme == "https" {
			host = strings.TrimSuffix(host, ":443")
		} else {
			host = strings.TrimSuffix(host, ":80")
		}
		value = scheme + "://" + host + parsed.EscapedPath()
	}
	return strings.TrimSuffix(value, "/")
}

// accessTokenValidator refuses a token that can never be accepted, such as one that file() read with its line break.
type accessTokenValidator struct{}

var _ validator.String = accessTokenValidator{}

func (v accessTokenValidator) Description(context.Context) string {
	return "must not contain white space, control characters or characters outside ASCII"
}

func (v accessTokenValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v accessTokenValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if strings.IndexFunc(req.ConfigValue.ValueString(), func(r rune) bool { return r <= ' ' || r > '~' }) >= 0 {
		resp.Diagnostics.AddError("Invalid personal access token",
			fmt.Sprintf("Attribute %s %s. Octopus stores such a token and Azure DevOps then refuses it. Use trimspace() around file() to remove a line break at the end.", req.Path, v.Description(ctx)))
	}
}

// releaseNotePrefixValidator warns about a prefix that Octopus never finds.
type releaseNotePrefixValidator struct{}

var _ validator.String = releaseNotePrefixValidator{}

func (v releaseNotePrefixValidator) Description(context.Context) string {
	return "should not start with white space"
}

func (v releaseNotePrefixValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v releaseNotePrefixValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if value := req.ConfigValue.ValueString(); strings.TrimLeftFunc(value, unicode.IsSpace) != value {
		resp.Diagnostics.AddWarning("Release note prefix is never found",
			fmt.Sprintf("Attribute %s %s. Octopus trims each comment before it looks for the prefix, so no comment matches and the title of the work item is used.", req.Path, v.Description(ctx)))
	}
}
