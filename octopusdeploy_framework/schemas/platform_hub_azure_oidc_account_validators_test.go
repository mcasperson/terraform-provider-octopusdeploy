package schemas

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestPlatformHubAzureOIDCAccountNameValidator(t *testing.T) {
	validatorInstance := platformHubAzureOIDCAccountNameValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantWarnings  int
		wantSummaryIn string
	}{
		{name: "a plain name is accepted", value: "my-account", wantErrors: 0, wantWarnings: 0},
		{name: "a blank name is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank Azure OIDC Account Name"},
		{name: "a padded name is refused", value: " my-account ", wantErrors: 1, wantSummaryIn: "Padded Azure OIDC Account Name"},
		{name: "a name over 200 UTF-16 characters is refused", value: strings.Repeat("a", 201), wantErrors: 1, wantSummaryIn: "Azure OIDC Account Name Too Long"},
		{name: "a name of exactly 200 characters is accepted", value: strings.Repeat("a", 200), wantErrors: 0, wantWarnings: 0},
		{name: "all is refused", value: "all", wantErrors: 1, wantSummaryIn: "Reserved Azure OIDC Account Name"},
		{name: "ALL is refused", value: "ALL", wantErrors: 1, wantSummaryIn: "Reserved Azure OIDC Account Name"},
		{name: "a date-like name is refused", value: "2024-01-01T00:00:00", wantErrors: 1, wantSummaryIn: "Azure OIDC Account Name Looks Like a Date"},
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

func TestPlatformHubAzureOIDCAccountDescriptionValidator(t *testing.T) {
	validatorInstance := platformHubAzureOIDCAccountDescriptionValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantSummaryIn string
	}{
		{name: "a plain description is accepted", value: "a description"},
		{name: "an empty description is accepted", value: ""},
		{name: "a padded description is refused", value: " a description ", wantErrors: 1, wantSummaryIn: "Padded Azure OIDC Account Description"},
		{name: "a description over 10240 characters is refused", value: strings.Repeat("a", 10241), wantErrors: 1, wantSummaryIn: "Azure OIDC Account Description Too Long"},
		{name: "a description of exactly 10240 characters is accepted", value: strings.Repeat("a", 10240)},
		{name: "a date-like description is refused", value: "2024-01-01T00:00:00", wantErrors: 1, wantSummaryIn: "Azure OIDC Account Description Looks Like a Date"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			errors, _, summaries := runStringValidator(validatorInstance, types.StringValue(testCase.value))
			require.Equal(t, testCase.wantErrors, errors)
			if testCase.wantSummaryIn != "" {
				require.Contains(t, strings.Join(summaries, "|"), testCase.wantSummaryIn)
			}
		})
	}

	t.Run("a null description is skipped", func(t *testing.T) {
		errors, _, _ := runStringValidator(validatorInstance, types.StringNull())
		require.Zero(t, errors)
	})
}

func TestPlatformHubAzureOIDCAccountGuidValidator(t *testing.T) {
	for _, instance := range []platformHubAzureOIDCAccountGuidValidator{
		platformHubAzureOIDCSubscriptionIDValidator,
		platformHubAzureOIDCApplicationIDValidator,
		platformHubAzureOIDCTenantIDValidator,
	} {
		t.Run(instance.label, func(t *testing.T) {
			for _, testCase := range []struct {
				name          string
				value         string
				wantErrors    int
				wantWarnings  int
				wantSummaryIn string
			}{
				{name: "a GUID is accepted", value: "00000000-0000-0000-0000-000000000001"},
				{name: "an upper-case GUID is accepted", value: "AABBCCDD-EEFF-0011-2233-445566778899"},
				{name: "a blank value is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank Azure OIDC Account " + instance.label},
				{name: "an empty value is refused", value: "", wantErrors: 1, wantSummaryIn: "Blank Azure OIDC Account " + instance.label},
				{name: "a padded value is refused", value: " 00000000-0000-0000-0000-000000000001 ", wantErrors: 1, wantSummaryIn: "Padded Azure OIDC Account " + instance.label},
				{name: "a value that is not a GUID is refused", value: "not-a-guid", wantErrors: 1, wantSummaryIn: "Invalid Azure OIDC Account " + instance.label},
				{name: "a short GUID is refused", value: "00000000-0000-0000-0000-00000000000", wantErrors: 1, wantSummaryIn: "Invalid Azure OIDC Account " + instance.label},
				{name: "an Octopus expression is not shape-checked", value: "#{var.tenant_id}"},
			} {
				t.Run(testCase.name, func(t *testing.T) {
					errors, warnings, summaries := runStringValidator(instance, types.StringValue(testCase.value))
					require.Equal(t, testCase.wantErrors, errors)
					require.Equal(t, testCase.wantWarnings, warnings)
					if testCase.wantSummaryIn != "" {
						require.Contains(t, strings.Join(summaries, "|"), testCase.wantSummaryIn)
					}
				})
			}

			t.Run("a null value is skipped", func(t *testing.T) {
				errors, warnings, _ := runStringValidator(instance, types.StringNull())
				require.Zero(t, errors)
				require.Zero(t, warnings)
			})
		})
	}
}

func TestPlatformHubAzureOIDCAccountTextValidator(t *testing.T) {
	for _, instance := range []platformHubAzureOIDCAccountTextValidator{
		azureOIDCAudienceValidator,
		azureOIDCAzureEnvironmentValidator,
		azureOIDCAuthenticationEndpointValidator,
		azureOIDCResourceManagementEndpointValidator,
	} {
		t.Run(instance.label, func(t *testing.T) {
			for _, testCase := range []struct {
				name          string
				value         string
				wantErrors    int
				wantWarnings  int
				wantSummaryIn string
			}{
				{name: "a plain value is accepted", value: "a value"},
				{name: "a blank value is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank Azure OIDC Account " + instance.label},
				{name: "an empty value is refused", value: "", wantErrors: 1, wantSummaryIn: "Blank Azure OIDC Account " + instance.label},
				{name: "a padded value is refused", value: " a value ", wantErrors: 1, wantSummaryIn: "Padded Azure OIDC Account " + instance.label},
				{name: "a date-like value is refused", value: "2024-01-01T00:00:00", wantErrors: 1, wantSummaryIn: "Azure OIDC Account " + instance.label + " Looks Like a Date"},
			} {
				t.Run(testCase.name, func(t *testing.T) {
					errors, warnings, summaries := runStringValidator(instance, types.StringValue(testCase.value))
					require.Equal(t, testCase.wantErrors, errors)
					require.Equal(t, testCase.wantWarnings, warnings)
					if testCase.wantSummaryIn != "" {
						require.Contains(t, strings.Join(summaries, "|"), testCase.wantSummaryIn)
					}
				})
			}

			t.Run("a null value is skipped", func(t *testing.T) {
				errors, warnings, _ := runStringValidator(instance, types.StringNull())
				require.Zero(t, errors)
				require.Zero(t, warnings)
			})
		})
	}
}
