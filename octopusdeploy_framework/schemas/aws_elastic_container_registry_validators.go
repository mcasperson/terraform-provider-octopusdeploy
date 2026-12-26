package schemas

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// ecrRegion is what can be part of the host name of an AWS endpoint. Octopus stores any text, and the AWS client it uses
// then refuses the region each time the feed is used.
var ecrRegion = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

var ecrRoleArn = regexp.MustCompile(`^arn:[a-z-]+:iam::\d{12}:role/\S+$`)

// ecrStringWarning warns about a value that Octopus stores without checking it, and that AWS refuses.
type ecrStringWarning struct {
	description string
	summary     string
	detail      string
	isValid     func(string) bool
}

var _ validator.String = ecrStringWarning{}

func (v ecrStringWarning) Description(context.Context) string { return v.description }

func (v ecrStringWarning) MarkdownDescription(context.Context) string { return v.description }

func (v ecrStringWarning) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	value := req.ConfigValue.ValueString()
	// A blank value is refused by another validator.
	if strings.TrimSpace(value) != "" && !v.isValid(value) {
		resp.Diagnostics.AddAttributeWarning(req.Path, v.summary, fmt.Sprintf("Attribute %s %s, got: %q. %s", req.Path, v.description, value, v.detail))
	}
}

var ecrRoleArnWarning = ecrStringWarning{
	description: "should have the form arn:aws:iam::<account>:role/<name>",
	summary:     "The role is not an ARN of an IAM role",
	detail:      "Octopus stores the value without checking it, and AWS refuses it when the feed is used.",
	isValid:     ecrRoleArn.MatchString,
}

var ecrSessionDurationWarning = ecrStringWarning{
	description: "should be a whole number of seconds from 900 to 43200",
	summary:     "AWS does not accept the session duration",
	detail:      "Octopus stores the value without checking it, and downloading an image on a deployment target or worker then fails.",
	isValid: func(value string) bool {
		seconds, err := strconv.Atoi(value)
		return err == nil && seconds >= 900 && seconds <= 43200
	},
}

// ecrSubjectKeysWarning warns about keys that Octopus leaves out of the token. The comparison is case-sensitive.
type ecrSubjectKeysWarning struct{}

var _ validator.List = ecrSubjectKeysWarning{}

func (ecrSubjectKeysWarning) Description(context.Context) string {
	return "should contain only space and feed"
}

func (v ecrSubjectKeysWarning) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v ecrSubjectKeysWarning) ValidateList(ctx context.Context, req validator.ListRequest, resp *validator.ListResponse) {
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
		fmt.Sprintf("Attribute %s %s, in lower case. Octopus stores %s and ignores it, so the subject of the token names %s. Check that against the trust policy of the role.",
			req.Path, v.Description(ctx), strings.Join(ignored, ", "), subject))
}
