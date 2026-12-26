package schemas

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// feedStringWarning warns about a value that Octopus stores without checking it, and that can't work.
type feedStringWarning struct {
	description string
	summary     string
	detail      string
	isValid     func(string) bool
}

var _ validator.String = feedStringWarning{}

func (v feedStringWarning) Description(context.Context) string { return v.description }

func (v feedStringWarning) MarkdownDescription(context.Context) string { return v.description }

func (v feedStringWarning) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	// A blank value is refused by another validator.
	if strings.TrimSpace(value) != "" && !v.isValid(value) {
		resp.Diagnostics.AddAttributeWarning(req.Path, v.summary, fmt.Sprintf("Attribute %s %s, got: %q. %s", req.Path, v.description, value, v.detail))
	}
}

// feedSubjectKeysWarning warns about keys that Octopus leaves out of the token. The comparison is case-sensitive.
type feedSubjectKeysWarning struct {
	// trust is where the other side names the subject it accepts
	trust string
}

var _ validator.List = feedSubjectKeysWarning{}

func (feedSubjectKeysWarning) Description(context.Context) string {
	return "should contain only space and feed"
}

func (v feedSubjectKeysWarning) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v feedSubjectKeysWarning) ValidateList(ctx context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	var used, ignored []string
	for _, element := range req.ConfigValue.Elements() {
		// noNullListElementsValidator refuses a null
		if element.IsNull() || element.IsUnknown() {
			return
		}
	}
	for _, key := range util.StringElements(req.ConfigValue) {
		if key == "space" || key == "feed" {
			used = append(used, key)
		} else {
			ignored = append(ignored, strconv.Quote(key))
		}
	}
	if len(ignored) == 0 {
		return
	}

	subject := "space and feed, which it uses when no key is valid"
	if len(used) > 0 {
		slices.Sort(used)
		subject = "only " + strings.Join(slices.Compact(used), " and ")
	}
	resp.Diagnostics.AddAttributeWarning(req.Path, "Octopus ignores some of the subject keys",
		fmt.Sprintf("Attribute %s %s, in lower case. Octopus stores %s and ignores it, so the subject of the token names %s. Check that against %s.",
			req.Path, v.Description(ctx), strings.Join(ignored, ", "), subject, v.trust))
}

// containerRegistryURLValidator refuses an address that Octopus stores but can never use. Octopus takes every absolute URI,
// including file paths, sends no credentials that are part of it, and appends the path of the registry API to it.
type containerRegistryURLValidator struct{}

var _ validator.String = containerRegistryURLValidator{}

func (containerRegistryURLValidator) Description(context.Context) string {
	return "must be an http or https URL without a user name, password, query or fragment"
}

func (v containerRegistryURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v containerRegistryURLValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	// Octopus removes the surrounding white space.
	value := strings.TrimSpace(req.ConfigValue.ValueString())
	_, problem := parseWebURL(value)
	if problem == "" && strings.ContainsAny(value, "?#") {
		problem = "it has a query or a fragment, and Octopus adds the path of the registry API after it"
	}
	if problem == "" {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid URL", fmt.Sprintf("Attribute %s %s: %s.", req.Path, v.Description(ctx), problem))
}

// HasURLPath says whether anything follows the host of a known address, even a single slash.
func HasURLPath(address types.String) bool {
	parsed, err := url.Parse(strings.TrimSpace(address.ValueString()))
	return err == nil && parsed.Path != ""
}

// containerRegistryPathWarning warns about a value that is not the address of a registry. Octopus puts the value in front
// of the name of an image, and Docker takes a name that does not start with a host as one from Docker Hub.
var containerRegistryPathWarning = feedStringWarning{
	description: "should start with the host name of the registry, such as example.azurecr.io, without https:// and without a slash at the end",
	summary:     "The images may come from another registry",
	detail: "Octopus pulls <registry_path>/<package>:<version>, instead of using the host of feed_uri. Docker looks for a name without a host " +
		"on Docker Hub, and refuses one that is malformed. Leave registry_path out to pull from the host of feed_uri.",
	isValid: isContainerRegistryPath,
}

func isContainerRegistryPath(value string) bool {
	host, _, _ := strings.Cut(value, "/")
	return !strings.ContainsAny(value, " \t\r\n?#@") && !strings.Contains(value, "://") && !strings.HasSuffix(value, "/") &&
		(strings.ContainsAny(host, ".:") || host == "localhost")
}

var containerRegistryAPIVersionWarning = feedStringWarning{
	description: "should be v1 or v2, in lower case",
	summary:     "Octopus does not know this API version",
	detail:      "Octopus stores the value without checking it, and then fails each time it uses the feed.",
	isValid:     func(value string) bool { return value == "v1" || value == "v2" },
}

var (
	azureGUID   = regexp.MustCompile(`^(?i)[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	azureTenant = regexp.MustCompile(`^(?i)[a-z0-9-]+(\.[a-z0-9-]+)+$`)
)

var containerRegistryClientWarning = feedStringWarning{
	description: "should be the GUID of an Azure application",
	summary:     "The client is not a GUID",
	detail:      "Octopus stores the value without checking it, and Azure then refuses to issue a token.",
	isValid:     azureGUID.MatchString,
}

// Octopus puts the tenant into the path of the URL it gets the token from.
var containerRegistryTenantWarning = feedStringWarning{
	description: "should be the GUID or the domain of an Azure tenant",
	summary:     "The tenant is not a GUID or a domain",
	detail:      "Octopus stores the value without checking it, and Azure then refuses to issue a token.",
	isValid:     func(value string) bool { return azureGUID.MatchString(value) || azureTenant.MatchString(value) },
}
