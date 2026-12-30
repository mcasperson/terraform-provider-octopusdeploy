package schemas

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestPlatformHubAzureServicePrincipalAccountNameValidator(t *testing.T) {
	validatorInstance := platformHubAzureServicePrincipalAccountNameValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantWarnings  int
		wantSummaryIn string
	}{
		{name: "a plain name is accepted", value: "my-account", wantErrors: 0, wantWarnings: 0},
		{name: "a blank name is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank Azure Service Principal Account Name"},
		{name: "a padded name is refused", value: " my-account ", wantErrors: 1, wantSummaryIn: "Padded Azure Service Principal Account Name"},
		{name: "a name over 200 UTF-16 characters is refused", value: strings.Repeat("a", 201), wantErrors: 1, wantSummaryIn: "Azure Service Principal Account Name Too Long"},
		{name: "a name of exactly 200 characters is accepted", value: strings.Repeat("a", 200), wantErrors: 0, wantWarnings: 0},
		{name: "all is refused", value: "all", wantErrors: 1, wantSummaryIn: "Reserved Azure Service Principal Account Name"},
		{name: "ALL is refused", value: "ALL", wantErrors: 1, wantSummaryIn: "Reserved Azure Service Principal Account Name"},
		{name: "a date-like name is refused", value: "2024-01-01T00:00:00", wantErrors: 1, wantSummaryIn: "Azure Service Principal Account Name Looks Like a Date"},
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

func TestPlatformHubAzureServicePrincipalAccountDescriptionValidator(t *testing.T) {
	validatorInstance := platformHubAzureServicePrincipalAccountDescriptionValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantSummaryIn string
	}{
		{name: "a plain description is accepted", value: "a description"},
		{name: "an empty description is accepted", value: ""},
		{name: "a padded description is refused", value: " a description ", wantErrors: 1, wantSummaryIn: "Padded Azure Service Principal Account Description"},
		{name: "a description over 10240 characters is refused", value: strings.Repeat("a", 10241), wantErrors: 1, wantSummaryIn: "Azure Service Principal Account Description Too Long"},
		{name: "a description of exactly 10240 characters is accepted", value: strings.Repeat("a", 10240)},
		{name: "a date-like description is refused", value: "2024-01-01T00:00:00", wantErrors: 1, wantSummaryIn: "Azure Service Principal Account Description Looks Like a Date"},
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

func TestPlatformHubAzureServicePrincipalAccountGuidValidator(t *testing.T) {
	for _, validatorInstance := range []platformHubAzureServicePrincipalAccountGuidValidator{
		platformHubAzureServicePrincipalSubscriptionIDValidator,
		platformHubAzureServicePrincipalApplicationIDValidator,
		platformHubAzureServicePrincipalTenantIDValidator,
	} {
		t.Run(validatorInstance.attribute, func(t *testing.T) {
			for _, testCase := range []struct {
				name          string
				value         string
				wantErrors    int
				wantSummaryIn string
			}{
				{name: "a GUID is accepted", value: "00000000-0000-0000-0000-000000000001"},
				{name: "a lower-case GUID is accepted", value: "abcdef01-2345-6789-abcd-ef0123456789"},
				{name: "a blank id is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank Azure Service Principal Account"},
				{name: "a padded id is refused", value: " 00000000-0000-0000-0000-000000000001 ", wantErrors: 1, wantSummaryIn: "Padded Azure Service Principal Account"},
				{name: "a value that is not a GUID is refused", value: "not-a-guid", wantErrors: 1, wantSummaryIn: "Invalid Azure Service Principal Account"},
				{name: "a GUID without hyphens is refused", value: "00000000000000000000000000000001", wantErrors: 1, wantSummaryIn: "Invalid Azure Service Principal Account"},
				{name: "a value with an Octopus expression is skipped", value: "#{var.some-guid}"},
			} {
				t.Run(testCase.name, func(t *testing.T) {
					errors, _, summaries := runStringValidator(validatorInstance, types.StringValue(testCase.value))
					require.Equal(t, testCase.wantErrors, errors)
					if testCase.wantSummaryIn != "" {
						require.Contains(t, strings.Join(summaries, "|"), testCase.wantSummaryIn)
					}
				})
			}
		})
	}
}

func TestPlatformHubAzureServicePrincipalAccountTextValidator(t *testing.T) {
	for _, validatorInstance := range []platformHubAzureServicePrincipalAccountTextValidator{
		azureServicePrincipalAzureEnvironmentValidator,
		azureServicePrincipalAuthenticationEndpointValidator,
		azureServicePrincipalResourceManagementEndpointValidator,
	} {
		t.Run(validatorInstance.attribute, func(t *testing.T) {
			for _, testCase := range []struct {
				name          string
				value         string
				wantErrors    int
				wantSummaryIn string
			}{
				{name: "a plain value is accepted", value: "AzureCloud"},
				{name: "a blank value is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank Azure Service Principal Account"},
				{name: "a padded value is refused", value: " AzureCloud ", wantErrors: 1, wantSummaryIn: "Padded Azure Service Principal Account"},
				{name: "a date-like value is refused", value: "2024-01-01T00:00:00", wantErrors: 1, wantSummaryIn: "Looks Like a Date"},
			} {
				t.Run(testCase.name, func(t *testing.T) {
					errors, _, summaries := runStringValidator(validatorInstance, types.StringValue(testCase.value))
					require.Equal(t, testCase.wantErrors, errors)
					if testCase.wantSummaryIn != "" {
						require.Contains(t, strings.Join(summaries, "|"), testCase.wantSummaryIn)
					}
				})
			}
		})
	}
}

func TestPlatformHubAzureServicePrincipalAccountPasswordValidator(t *testing.T) {
	validatorInstance := platformHubAzureServicePrincipalPasswordValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantWarnings  int
		wantSummaryIn string
	}{
		{name: "a plain password is accepted", value: "a-password", wantErrors: 0, wantWarnings: 0},
		{name: "a blank password is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank Azure Service Principal Account Password"},
		{name: "an empty password is refused", value: "", wantErrors: 1, wantSummaryIn: "Blank Azure Service Principal Account Password"},
		{name: "a padded password warns", value: " a-password ", wantErrors: 0, wantWarnings: 1, wantSummaryIn: "The password starts or ends with white space"},
		{name: "a trailing line break warns", value: "a-password\n", wantErrors: 0, wantWarnings: 1, wantSummaryIn: "The password starts or ends with white space"},
		{name: "a date-like password is refused", value: "2024-01-01T00:00:00", wantErrors: 1, wantSummaryIn: "Azure Service Principal Account Password Looks Like a Date"},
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

	t.Run("the diagnostics never print the password", func(t *testing.T) {
		for _, value := range []string{" my-secret ", "my-secret\n", "2024-01-01T00:00:00"} {
			errors, warnings, summaries := runStringValidator(validatorInstance, types.StringValue(value))
			require.True(t, errors > 0 || warnings > 0)
			joined := strings.Join(summaries, "|")
			require.NotContains(t, joined, strings.TrimSpace(value))
		}
	})

	t.Run("a null password is skipped", func(t *testing.T) {
		errors, warnings, _ := runStringValidator(validatorInstance, types.StringNull())
		require.Zero(t, errors)
		require.Zero(t, warnings)
	})
}
