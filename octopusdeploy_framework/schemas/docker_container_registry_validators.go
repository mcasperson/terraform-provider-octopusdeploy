package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Octopus uses a value of only white space as it is, and ignores an empty one.
var emptyOrNotBlank = regexp.MustCompile(`^$|\S`)

// octopusDateSecretValidator is octopusDateValidator for a secret. Its error has no path, because Terraform would then
// print that line of the configuration.
type octopusDateSecretValidator struct{}

var _ validator.String = octopusDateSecretValidator{}

func (octopusDateSecretValidator) Description(ctx context.Context) string {
	return octopusDateValidator{}.Description(ctx)
}

func (v octopusDateSecretValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v octopusDateSecretValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if internal.OctopusDate.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddError("The value looks like a date",
			fmt.Sprintf("Attribute %s %s. Octopus stores such a text in another form, for example 01/01/2024 00:00:00, and the registry refuses that.", req.Path, v.Description(ctx)))
	}
}

// containerRegistryCredentialWarning warns about a username or password that Octopus stores and then changes on the way
// to the registry. It never shows the value.
type containerRegistryCredentialWarning struct {
	problems func(string) []string
}

var _ validator.String = containerRegistryCredentialWarning{}

func (containerRegistryCredentialWarning) Description(context.Context) string {
	return "should only have characters that reach the registry unchanged"
}

func (v containerRegistryCredentialWarning) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v containerRegistryCredentialWarning) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	// The surrounding white space has a warning of its own, or is removed.
	value := strings.TrimSpace(req.ConfigValue.ValueString())
	problems := v.problems(value)
	if strings.ContainsFunc(value, func(r rune) bool { return r > unicode.MaxASCII }) {
		problems = append(problems, "It has characters outside of ASCII, and Octopus sends each of them as a question mark when it looks up versions.")
	}
	if len(problems) > 0 {
		resp.Diagnostics.AddWarning(fmt.Sprintf("The registry may refuse the %s", req.Path),
			fmt.Sprintf("Octopus stores the %s, but cannot use it everywhere. %s", req.Path, strings.Join(problems, " ")))
	}
}

// A deployment runs docker login in a script that does not quote the username and the password.
var containerRegistryUsernameWarning = containerRegistryCredentialWarning{problems: func(value string) []string {
	var problems []string
	if strings.ContainsFunc(value, unicode.IsSpace) {
		problems = append(problems, "It has white space inside. The script that logs in to the registry on Linux then fails and is ignored, so the image is pulled without credentials.")
	}
	if strings.Contains(value, ":") {
		problems = append(problems, "It has a colon, and a registry takes everything after the first one as the password.")
	}
	if strings.ContainsAny(value, "&|<>^%\"") {
		problems = append(problems, `It has one of the characters & | < > ^ % ", which the script that logs in to the registry on Windows passes to cmd without quotes.`)
	}
	return problems
}}

var repeatedWhiteSpace = regexp.MustCompile(`\s\s|[^\S ]`)

var containerRegistryPasswordWarning = containerRegistryCredentialWarning{problems: func(value string) []string {
	if repeatedWhiteSpace.MatchString(value) {
		return []string{"It has repeated spaces, a tab or a line break inside. The script that logs in to the registry on Linux turns each of these into a single space."}
	}
	return nil
}}

// dockerRegistryPathWarning is containerRegistryPathWarning for a registry that is not in Azure. Docker also refuses upper
// case after the host.
var dockerRegistryPathWarning = feedStringWarning{
	description: "should start with the host name of the registry, such as registry.example.org, without https:// and without a slash at the end, and be in lower case after the host",
	summary:     containerRegistryPathWarning.summary,
	detail: "Octopus pulls <registry_path>/<package>:<version>, instead of using feed_uri. Docker looks for a name without a host " +
		"on Docker Hub, and refuses one that is malformed. Leave registry_path out to pull from feed_uri.",
	isValid: func(value string) bool {
		_, repository, _ := strings.Cut(value, "/")
		return hasHTTPHost(strings.TrimPrefix(value, "https://")) || isContainerRegistryPath(value) && repository == strings.ToLower(repository)
	},
}

// Octopus adds https:// to a registry_path, unless the text starts with http.
var dockerRegistryPathProtocolWarning = feedStringWarning{
	description: "should have https:// in front when the name of the host starts with http",
	summary:     "Deployments cannot pull from this registry",
	detail:      "Octopus takes the start of the host name for the protocol, so a deployment fails with \"is not a valid URI\". Put https:// in front, or leave registry_path out to pull from feed_uri.",
	isValid:     func(value string) bool { return !hasHTTPHost(value) },
}

func hasHTTPHost(value string) bool {
	return strings.HasPrefix(value, "http") && !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://")
}

// ContainerRegistryURLPath answers the path of the URL that deployments put in front of the name of an image. Octopus
// ignores the one of Docker Hub.
func ContainerRegistryURLPath(address types.String) string {
	parsed, problem := parseWebURL(strings.TrimSpace(address.ValueString()))
	// containerRegistryURLValidator refuses a URL with a problem.
	if problem != "" || strings.EqualFold(parsed.Hostname(), "index.docker.io") {
		return ""
	}
	return strings.Trim(parsed.Path, "/")
}
