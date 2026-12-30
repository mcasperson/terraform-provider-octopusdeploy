package schemas

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestPlatformHubCertificateNameValidator(t *testing.T) {
	validatorInstance := platformHubCertificateNameValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantSummaryIn string
	}{
		{name: "a plain name is accepted", value: "Signing certificate"},
		{name: "a padded name is accepted, because Octopus stores it as written", value: "  Signing certificate  "},
		{name: "200 characters are accepted", value: strings.Repeat("a", 200)},
		{name: "a blank name is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank Platform Hub Certificate Name"},
		{name: "201 characters are refused", value: strings.Repeat("a", 201), wantErrors: 1, wantSummaryIn: "Platform Hub Certificate Name Too Long"},
		{name: "200 multi-byte characters are refused, because Octopus counts UTF-16 code units", value: strings.Repeat("🀄", 200), wantErrors: 1, wantSummaryIn: "Platform Hub Certificate Name Too Long"},
		{name: "\"all\" is refused", value: "all", wantErrors: 1, wantSummaryIn: "Reserved Platform Hub Certificate Name"},
		{name: "\"ALL\" is refused", value: "ALL", wantErrors: 1, wantSummaryIn: "Reserved Platform Hub Certificate Name"},
		{name: "\"All\" is refused", value: "All", wantErrors: 1, wantSummaryIn: "Reserved Platform Hub Certificate Name"},
		{name: "a name that contains \"all\" is accepted", value: "overall signing certificate"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			errors, _, summaries := runStringValidator(validatorInstance, types.StringValue(testCase.value))
			require.Equal(t, testCase.wantErrors, errors)
			if testCase.wantSummaryIn != "" {
				require.Contains(t, strings.Join(summaries, "|"), testCase.wantSummaryIn)
			}
		})
	}

	// A null or unknown value is the plan saying it does not know yet, which
	// is not the configuration's doing.
	errors, _, _ := runStringValidator(validatorInstance, types.StringNull())
	require.Zero(t, errors)
	errors, _, _ = runStringValidator(validatorInstance, types.StringUnknown())
	require.Zero(t, errors)
}

func TestPlatformHubCertificateSlugValidator(t *testing.T) {
	validatorInstance := platformHubCertificateSlugValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantSummaryIn string
	}{
		{name: "a plain slug is accepted", value: "my-certificate"},
		{name: "a slug of numbers is accepted", value: "123"},
		{name: "210 characters are accepted", value: strings.Repeat("a", 210)},
		{name: "an empty slug is refused, because Octopus keeps the stored one", value: "", wantErrors: 1, wantSummaryIn: "Empty Platform Hub Certificate Slug"},
		{name: "an upper-case slug is refused", value: "My-Certificate", wantErrors: 1, wantSummaryIn: "Invalid Platform Hub Certificate Slug"},
		{name: "a slug with an underscore is refused", value: "my_certificate", wantErrors: 1, wantSummaryIn: "Invalid Platform Hub Certificate Slug"},
		{name: "a slug with a leading dash is refused", value: "-certificate", wantErrors: 1, wantSummaryIn: "Invalid Platform Hub Certificate Slug"},
		{name: "a slug with a trailing dash is refused", value: "certificate-", wantErrors: 1, wantSummaryIn: "Invalid Platform Hub Certificate Slug"},
		{name: "a slug with consecutive dashes is refused", value: "my--certificate", wantErrors: 1, wantSummaryIn: "Invalid Platform Hub Certificate Slug"},
		{name: "211 characters are refused", value: strings.Repeat("a", 211), wantErrors: 1, wantSummaryIn: "Platform Hub Certificate Slug Too Long"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			errors, _, summaries := runStringValidator(validatorInstance, types.StringValue(testCase.value))
			require.Equal(t, testCase.wantErrors, errors)
			if testCase.wantSummaryIn != "" {
				require.Contains(t, strings.Join(summaries, "|"), testCase.wantSummaryIn)
			}
		})
	}

	errors, _, _ := runStringValidator(validatorInstance, types.StringNull())
	require.Zero(t, errors)
	errors, _, _ = runStringValidator(validatorInstance, types.StringUnknown())
	require.Zero(t, errors)
}
