package schemas

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// artifactoryURLValidator refuses an address that Octopus stores but can never use. Octopus takes every absolute URI,
// including file paths, sends no credentials that are part of it, and appends a path to the text of it.
type artifactoryURLValidator struct{}

var _ validator.String = artifactoryURLValidator{}

func (artifactoryURLValidator) Description(context.Context) string {
	return "must be an http or https URL without a user name, password, query or fragment"
}

func (v artifactoryURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v artifactoryURLValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	// Octopus removes the surrounding white space.
	value := strings.TrimSpace(req.ConfigValue.ValueString())
	parsed, problem := parseWebURL(value)
	if problem == "" && strings.ContainsAny(value, "?#") {
		problem = "it has a query or a fragment, and Octopus adds the path of the Artifactory API after it"
	}
	if problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid URL", fmt.Sprintf("Attribute %s %s: %s.", req.Path, v.Description(ctx), problem))
		return
	}

	if strings.HasSuffix(strings.ToLower(strings.TrimRight(parsed.Path, "/")), "/artifactory") {
		resp.Diagnostics.AddAttributeWarning(req.Path, "The URL probably should not end in /artifactory",
			"Octopus adds /artifactory/api/search/aql to this URL itself, so it is going to call .../artifactory/artifactory/api/search/aql. "+
				"Leave /artifactory out, unless your Artifactory really answers there.")
	}
}

// artifactoryLayoutValidator warns about a layout that finds no package versions. Octopus checks the syntax, which Go
// can't do for a .NET expression.
type artifactoryLayoutValidator struct{}

var _ validator.String = artifactoryLayoutValidator{}

// .NET also writes a named group as (?'name'...).
var artifactoryLayoutGroups = map[string]*regexp.Regexp{
	"module":  regexp.MustCompile(`\(\?[<']module[>'-]`),
	"baseRev": regexp.MustCompile(`\(\?[<']baseRev[>'-]`),
}

func (artifactoryLayoutValidator) Description(context.Context) string {
	return "should have the named groups module and baseRev"
}

func (v artifactoryLayoutValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (artifactoryLayoutValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	// Octopus uses its own layout when this is empty.
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() || req.ConfigValue.ValueString() == "" {
		return
	}

	var missing []string
	for _, group := range []string{"module", "baseRev"} {
		if !artifactoryLayoutGroups[group].MatchString(req.ConfigValue.ValueString()) {
			missing = append(missing, group)
		}
	}
	if len(missing) > 0 {
		resp.Diagnostics.AddAttributeWarning(req.Path, "The layout finds no package versions",
			fmt.Sprintf("Octopus reads the name of a package from the named group module, and its version from baseRev. The expression has no group %s, "+
				"so a deployment can't find any version of a package in this feed.", strings.Join(missing, " and no group ")))
	}
}

// artifactoryAcquisitionLocationsValidator accepts only what Octopus answers for every Artifactory feed. It ignores
// what is sent, so anything else failed after the feed was written.
type artifactoryAcquisitionLocationsValidator struct{}

var _ validator.List = artifactoryAcquisitionLocationsValidator{}

func (artifactoryAcquisitionLocationsValidator) Description(context.Context) string {
	return `must be left out, or be ["Server", "ExecutionTarget"]`
}

func (v artifactoryAcquisitionLocationsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v artifactoryAcquisitionLocationsValidator) ValidateList(ctx context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	for _, element := range req.ConfigValue.Elements() {
		if element.IsUnknown() {
			return
		}
	}
	if !slices.Equal(util.StringElements(req.ConfigValue), []string{"Server", "ExecutionTarget"}) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid package acquisition locations",
			fmt.Sprintf("Attribute %s %s. Octopus fixes the locations of an Artifactory Generic feed and ignores what is sent.", req.Path, v.Description(ctx)))
	}
}
