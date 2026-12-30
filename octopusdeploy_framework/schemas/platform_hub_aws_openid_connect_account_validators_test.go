package schemas

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// runStringValidator runs a single string validator against a value and answers its
// diagnostics, so a test can assert on the errors and the warnings it produces.
func runStringValidator(v validator.String, value types.String) (errors int, warnings int, summaries []string) {
	response := validator.StringResponse{}
	v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("attribute"), ConfigValue: value}, &response)
	for _, diagnostic := range response.Diagnostics {
		summaries = append(summaries, diagnostic.Summary())
	}
	return response.Diagnostics.ErrorsCount(), response.Diagnostics.WarningsCount(), summaries
}

func TestPlatformHubAwsOIDCAccountNameValidator(t *testing.T) {
	validatorInstance := platformHubAwsOIDCAccountNameValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantWarnings  int
		wantSummaryIn string
	}{
		{name: "a plain name is accepted", value: "my-account", wantErrors: 0, wantWarnings: 0},
		{name: "a blank name is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank AWS OIDC Account Name"},
		{name: "a padded name is refused", value: " my-account ", wantErrors: 1, wantSummaryIn: "Padded AWS OIDC Account Name"},
		{name: "a name over 200 UTF-16 characters is refused", value: strings.Repeat("a", 201), wantErrors: 1, wantSummaryIn: "AWS OIDC Account Name Too Long"},
		{name: "a name of exactly 200 characters is accepted", value: strings.Repeat("a", 200), wantErrors: 0, wantWarnings: 0},
		{name: "all is refused", value: "all", wantErrors: 1, wantSummaryIn: "Reserved AWS OIDC Account Name"},
		{name: "ALL is refused", value: "ALL", wantErrors: 1, wantSummaryIn: "Reserved AWS OIDC Account Name"},
		{name: "a date-like name is refused", value: "2024-01-01T00:00:00", wantErrors: 1, wantSummaryIn: "AWS OIDC Account Name Looks Like a Date"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			errors, warnings, summaries := runStringValidator(validatorInstance, types.StringValue(testCase.value))
			require.Equal(t, testCase.wantErrors, errors)
			require.Equal(t, testCase.wantWarnings, warnings)
			if testCase.wantSummaryIn != "" {
				require.Contains(t, strings.Join(summaries, "|"), testCase.wantSummaryIn)
			}
		})
	}

	t.Run("a null name is skipped", func(t *testing.T) {
		errors, warnings, _ := runStringValidator(validatorInstance, types.StringNull())
		require.Zero(t, errors)
		require.Zero(t, warnings)
	})
}

func TestPlatformHubAwsOIDCAccountDescriptionValidator(t *testing.T) {
	validatorInstance := platformHubAwsOIDCAccountDescriptionValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantSummaryIn string
	}{
		{name: "a plain description is accepted", value: "a description"},
		{name: "an empty description is accepted", value: ""},
		{name: "a padded description is refused", value: " a description ", wantErrors: 1, wantSummaryIn: "Padded AWS OIDC Account Description"},
		{name: "a description over 10240 characters is refused", value: strings.Repeat("a", 10241), wantErrors: 1, wantSummaryIn: "AWS OIDC Account Description Too Long"},
		{name: "a description of exactly 10240 characters is accepted", value: strings.Repeat("a", 10240)},
		{name: "a date-like description is refused", value: "2024-01-01T00:00:00", wantErrors: 1, wantSummaryIn: "AWS OIDC Account Description Looks Like a Date"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			errors, _, summaries := runStringValidator(validatorInstance, types.StringValue(testCase.value))
			require.Equal(t, testCase.wantErrors, errors)
			if testCase.wantSummaryIn != "" {
				require.Contains(t, strings.Join(summaries, "|"), testCase.wantSummaryIn)
			}
		})
	}
}

func TestPlatformHubAwsOIDCAccountRoleArnValidator(t *testing.T) {
	validatorInstance := platformHubAwsOIDCAccountRoleArnValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantWarnings  int
		wantSummaryIn string
	}{
		{name: "a role ARN is accepted", value: "arn:aws:iam::123456789012:role/octopus"},
		{name: "a blank role ARN is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank AWS OIDC Account Role ARN"},
		{name: "a padded role ARN is refused", value: " arn:aws:iam::123456789012:role/octopus ", wantErrors: 1, wantSummaryIn: "Padded AWS OIDC Account Role ARN"},
		{name: "a date-like role ARN is refused", value: "2024-01-01T00:00:00", wantErrors: 1, wantSummaryIn: "AWS OIDC Account Role ARN Looks Like a Date"},
		{name: "a value that is not a role ARN warns", value: "not-a-role-arn", wantWarnings: 1, wantSummaryIn: "The role ARN is not the ARN of an IAM role"},
		{name: "an Octopus expression is not checked for its shape", value: "#{var.role_arn}"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			errors, warnings, summaries := runStringValidator(validatorInstance, types.StringValue(testCase.value))
			require.Equal(t, testCase.wantErrors, errors)
			require.Equal(t, testCase.wantWarnings, warnings)
			if testCase.wantSummaryIn != "" {
				require.Contains(t, strings.Join(summaries, "|"), testCase.wantSummaryIn)
			}
		})
	}
}

func TestPlatformHubAwsOIDCAccountSessionDurationValidator(t *testing.T) {
	validatorInstance := platformHubAwsOIDCAccountSessionDurationValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantWarnings  int
		wantSummaryIn string
	}{
		{name: "the default is accepted", value: "3600"},
		{name: "a value in the AWS range is accepted", value: "7200"},
		{name: "the lower bound is accepted", value: "900"},
		{name: "the upper bound is accepted", value: "43200"},
		{name: "a blank value is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank AWS OIDC Account Session Duration"},
		{name: "an empty value is refused", value: "", wantErrors: 1, wantSummaryIn: "Blank AWS OIDC Account Session Duration"},
		{name: "a padded value is refused", value: " 3600 ", wantErrors: 1, wantSummaryIn: "Padded AWS OIDC Account Session Duration"},
		{name: "a value that is not a number is refused", value: "abc", wantErrors: 1, wantSummaryIn: "Invalid AWS OIDC Account Session Duration"},
		{name: "a value above the int32 range is refused", value: "99999999999", wantErrors: 1, wantSummaryIn: "AWS OIDC Account Session Duration Too Large"},
		{name: "a value below the AWS range warns", value: "60", wantWarnings: 1, wantSummaryIn: "AWS does not accept this session duration"},
		{name: "zero warns", value: "0", wantWarnings: 1, wantSummaryIn: "AWS does not accept this session duration"},
		{name: "a value above the AWS range warns", value: "50000", wantWarnings: 1, wantSummaryIn: "AWS does not accept this session duration"},
		{name: "a negative value warns", value: "-100", wantWarnings: 1, wantSummaryIn: "AWS does not accept this session duration"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			errors, warnings, summaries := runStringValidator(validatorInstance, types.StringValue(testCase.value))
			require.Equal(t, testCase.wantErrors, errors)
			require.Equal(t, testCase.wantWarnings, warnings)
			if testCase.wantSummaryIn != "" {
				require.Contains(t, strings.Join(summaries, "|"), testCase.wantSummaryIn)
			}
		})
	}

	t.Run("a null value is skipped", func(t *testing.T) {
		errors, warnings, _ := runStringValidator(validatorInstance, types.StringNull())
		require.Zero(t, errors)
		require.Zero(t, warnings)
	})
}

func TestPlatformHubSubjectKeyValidator(t *testing.T) {
	execution := newPlatformHubSubjectKeyValidator("execution_subject_keys", platformHubOIDCExecutionSubjectKeys, "defaults")

	runSetValidator := func(v validator.Set, values ...string) (warnings int, summaries []string) {
		elements := make([]attr.Value, 0, len(values))
		for _, value := range values {
			elements = append(elements, types.StringValue(value))
		}
		response := validator.SetResponse{}
		v.ValidateSet(context.Background(), validator.SetRequest{Path: path.Root("execution_subject_keys"), ConfigValue: types.SetValueMust(types.StringType, elements)}, &response)
		for _, diagnostic := range response.Diagnostics {
			summaries = append(summaries, diagnostic.Summary())
		}
		return response.Diagnostics.WarningsCount(), summaries
	}

	for _, testCase := range []struct {
		name         string
		values       []string
		wantWarnings int
		wantIn       string
	}{
		{name: "a recognised key is accepted", values: []string{"space"}},
		{name: "project-group is recognised for execution", values: []string{"project-group"}},
		{name: "every recognised key is accepted", values: platformHubOIDCExecutionSubjectKeys},
		{name: "an unrecognised key warns", values: []string{"projct"}, wantWarnings: 1, wantIn: "Octopus ignores the subject key"},
		{name: "a key in upper case warns", values: []string{"SPACE"}, wantWarnings: 1, wantIn: "Octopus ignores the subject key"},
		{name: "each unrecognised key warns once", values: []string{"space", "projct", "PROJECT"}, wantWarnings: 2},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			warnings, summaries := runSetValidator(execution, testCase.values...)
			require.Equal(t, testCase.wantWarnings, warnings)
			if testCase.wantIn != "" {
				require.Contains(t, strings.Join(summaries, "|"), testCase.wantIn)
			}
		})
	}

	t.Run("the health check keys differ from the execution keys", func(t *testing.T) {
		health := newPlatformHubSubjectKeyValidator("health_subject_keys", platformHubOIDCHealthSubjectKeys, "defaults")
		// target is valid for a health check but not for an execution.
		warnings, _ := runSetValidator(health, "target")
		require.Zero(t, warnings)
		warnings, _ = runSetValidator(execution, "target")
		require.Equal(t, 1, warnings)
	})
}
