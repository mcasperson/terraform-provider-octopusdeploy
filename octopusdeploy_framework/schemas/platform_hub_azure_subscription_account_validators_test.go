package schemas

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
	"software.sslmate.com/src/go-pkcs12"
)

// The throwaway certificates the tests need, generated here so the validators are checked
// against real PFX archives: a passwordless one with a private key, one with a password, one
// without a private key, and base64 with the line breaks Octopus ignores.
func platformHubSubscriptionTestPFX(t *testing.T, password string, withKey bool) string {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "terraform-provider-octopusdeploy validator test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	certificate, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	var archive []byte
	if withKey {
		archive, err = pkcs12.Encode(rand.Reader, key, certificate, nil, password)
	} else {
		archive, err = pkcs12.EncodeTrustStore(rand.Reader, []*x509.Certificate{certificate}, password)
	}
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(archive)
}

func TestPlatformHubAzureSubscriptionAccountNameValidator(t *testing.T) {
	validatorInstance := platformHubAzureSubscriptionAccountNameValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantSummaryIn string
	}{
		{name: "a plain name is accepted", value: "my-account"},
		{name: "a blank name is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank Azure Subscription Account Name"},
		{name: "a padded name is refused", value: " my-account ", wantErrors: 1, wantSummaryIn: "Padded Azure Subscription Account Name"},
		{name: "a name over 200 UTF-16 characters is refused", value: strings.Repeat("a", 201), wantErrors: 1, wantSummaryIn: "Azure Subscription Account Name Too Long"},
		{name: "a name of exactly 200 characters is accepted", value: strings.Repeat("a", 200)},
		{name: "all is refused", value: "all", wantErrors: 1, wantSummaryIn: "Reserved Azure Subscription Account Name"},
		{name: "ALL is refused", value: "ALL", wantErrors: 1, wantSummaryIn: "Reserved Azure Subscription Account Name"},
		{name: "a date-like name is refused", value: "2024-01-01T00:00:00", wantErrors: 1, wantSummaryIn: "Azure Subscription Account Name Looks Like a Date"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			errors, warnings, summaries := runStringValidator(validatorInstance, types.StringValue(testCase.value))
			require.Equal(t, testCase.wantErrors, errors)
			require.Zero(t, warnings)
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

func TestPlatformHubAzureSubscriptionAccountDescriptionValidator(t *testing.T) {
	validatorInstance := platformHubAzureSubscriptionAccountDescriptionValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantSummaryIn string
	}{
		{name: "a plain description is accepted", value: "a description"},
		{name: "an empty description is accepted", value: ""},
		{name: "a padded description is refused", value: " a description ", wantErrors: 1, wantSummaryIn: "Padded Azure Subscription Account Description"},
		{name: "a description over 10240 characters is refused", value: strings.Repeat("a", 10241), wantErrors: 1, wantSummaryIn: "Azure Subscription Account Description Too Long"},
		{name: "a description of exactly 10240 characters is accepted", value: strings.Repeat("a", 10240)},
		{name: "a date-like description is refused", value: "2024-01-01T00:00:00", wantErrors: 1, wantSummaryIn: "Azure Subscription Account Description Looks Like a Date"},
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

func TestPlatformHubAzureSubscriptionAccountSubscriptionIDValidator(t *testing.T) {
	validatorInstance := platformHubAzureSubscriptionAccountSubscriptionIDValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantSummaryIn string
	}{
		{name: "a GUID is accepted", value: "00000000-0000-0000-0000-000000000001"},
		{name: "a lower-case GUID is accepted", value: "abcdef01-2345-6789-abcd-ef0123456789"},
		{name: "a blank id is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank Azure Subscription Account Subscription ID"},
		{name: "a padded id is refused", value: " 00000000-0000-0000-0000-000000000001 ", wantErrors: 1, wantSummaryIn: "Padded Azure Subscription Account Subscription ID"},
		{name: "a value that is not a GUID is refused", value: "not-a-guid", wantErrors: 1, wantSummaryIn: "Invalid Azure Subscription Account Subscription ID"},
		{name: "a GUID without hyphens is refused", value: "00000000000000000000000000000001", wantErrors: 1, wantSummaryIn: "Invalid Azure Subscription Account Subscription ID"},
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
}

func TestPlatformHubAzureSubscriptionAccountSlugValidator(t *testing.T) {
	validatorInstance := platformHubAzureSubscriptionAccountSlugValidator{}

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantSummaryIn string
	}{
		{name: "a plain slug is accepted", value: "my-account"},
		{name: "a slug of numbers is accepted", value: "123"},
		{name: "an empty slug is accepted", value: ""},
		{name: "an upper-case slug is refused", value: "My-Account", wantErrors: 1, wantSummaryIn: "Invalid Azure Subscription Account Slug"},
		{name: "a slug with an underscore is refused", value: "my_account", wantErrors: 1, wantSummaryIn: "Invalid Azure Subscription Account Slug"},
		{name: "a slug with a leading dash is refused", value: "-account", wantErrors: 1, wantSummaryIn: "Invalid Azure Subscription Account Slug"},
		{name: "a slug with a trailing dash is refused", value: "account-", wantErrors: 1, wantSummaryIn: "Invalid Azure Subscription Account Slug"},
		{name: "a slug with consecutive dashes is refused", value: "my--account", wantErrors: 1, wantSummaryIn: "Invalid Azure Subscription Account Slug"},
		{name: "a slug with a space is refused", value: "my account", wantErrors: 1, wantSummaryIn: "Invalid Azure Subscription Account Slug"},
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

func TestPlatformHubAzureSubscriptionAccountTextValidator(t *testing.T) {
	for _, validatorInstance := range []platformHubAzureSubscriptionAccountTextValidator{
		platformHubAzureSubscriptionAccountAzureEnvironmentValidator,
		platformHubAzureSubscriptionAccountManagementEndpointValidator,
		platformHubAzureSubscriptionAccountStorageSuffixValidator,
	} {
		t.Run(validatorInstance.attribute, func(t *testing.T) {
			for _, testCase := range []struct {
				name          string
				value         string
				wantErrors    int
				wantSummaryIn string
			}{
				{name: "a plain value is accepted", value: "AzureCloud"},
				// A blank value is allowed here: the public cloud names no environment, and
				// Octopus uses the default endpoint of the environment when none is stored.
				{name: "a blank value is accepted", value: ""},
				{name: "a padded value is refused", value: " AzureCloud ", wantErrors: 1, wantSummaryIn: "Padded Azure Subscription Account"},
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

func TestPlatformHubAzureSubscriptionAccountCertificateValidator(t *testing.T) {
	validatorInstance := platformHubAzureSubscriptionAccountCertificateValidator{}
	passwordless := platformHubSubscriptionTestPFX(t, "", true)
	withLineBreaks := passwordless[:40] + "\n" + passwordless[40:]

	for _, testCase := range []struct {
		name          string
		value         string
		wantErrors    int
		wantSummaryIn string
	}{
		{name: "a passwordless PFX with a private key is accepted", value: passwordless},
		{name: "base64 with line breaks is accepted", value: withLineBreaks},
		{name: "a blank certificate is refused", value: "   ", wantErrors: 1, wantSummaryIn: "Blank Azure Subscription Account Certificate"},
		{name: "an empty certificate is refused", value: "", wantErrors: 1, wantSummaryIn: "Blank Azure Subscription Account Certificate"},
		{name: "a value that is not base64 is refused", value: "not-a-certificate!!", wantErrors: 1, wantSummaryIn: "Is Not Base64"},
		{name: "base64 of something that is not a PFX is refused", value: base64.StdEncoding.EncodeToString([]byte("not a pfx")), wantErrors: 1, wantSummaryIn: "Is Not a Passwordless PFX"},
		{name: "a password-protected PFX is refused", value: platformHubSubscriptionTestPFX(t, "octopus-test", true), wantErrors: 1, wantSummaryIn: "Is Not a Passwordless PFX"},
		{name: "a PFX without a private key is refused", value: platformHubSubscriptionTestPFX(t, "", false), wantErrors: 1, wantSummaryIn: "Has No Private Key"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			errors, warnings, summaries := runStringValidator(validatorInstance, types.StringValue(testCase.value))
			require.Equal(t, testCase.wantErrors, errors)
			require.Zero(t, warnings)
			if testCase.wantSummaryIn != "" {
				require.Contains(t, strings.Join(summaries, "|"), testCase.wantSummaryIn)
			}
		})
	}

	t.Run("the diagnostics never print the certificate", func(t *testing.T) {
		for _, value := range []string{"not-a-certificate!!", base64.StdEncoding.EncodeToString([]byte("not a pfx")), platformHubSubscriptionTestPFX(t, "octopus-test", true)} {
			errors, _, summaries := runStringValidator(validatorInstance, types.StringValue(value))
			require.True(t, errors > 0)
			require.NotContains(t, strings.Join(summaries, "|"), value)
		}
	})

	t.Run("a null certificate is skipped", func(t *testing.T) {
		errors, warnings, _ := runStringValidator(validatorInstance, types.StringNull())
		require.Zero(t, errors)
		require.Zero(t, warnings)
	})
}

// runEnvironmentEndpointsValidator runs the isolated-environment endpoint validator against an
// azure_environment value and the two endpoint values the configuration holds, and answers the
// errors and the summaries it produces. The endpoint values are any() so a test can pass a string,
// a null or an unknown value.
func runEnvironmentEndpointsValidator(t *testing.T, environment, managementEndpoint, storageSuffix any) (errors int, summaries []string) {
	t.Helper()

	objectType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"azure_environment":       tftypes.String,
		"management_endpoint":     tftypes.String,
		"storage_endpoint_suffix": tftypes.String,
	}}
	config := tfsdk.Config{
		Schema: resourceSchema.Schema{Attributes: map[string]resourceSchema.Attribute{
			"azure_environment":       resourceSchema.StringAttribute{Optional: true},
			"management_endpoint":     resourceSchema.StringAttribute{Optional: true},
			"storage_endpoint_suffix": resourceSchema.StringAttribute{Optional: true},
		}},
		Raw: tftypes.NewValue(objectType, map[string]tftypes.Value{
			"azure_environment":       tftypes.NewValue(tftypes.String, environment),
			"management_endpoint":     tftypes.NewValue(tftypes.String, managementEndpoint),
			"storage_endpoint_suffix": tftypes.NewValue(tftypes.String, storageSuffix),
		}),
	}

	request := validator.StringRequest{Config: config, Path: path.Root("azure_environment"), PathExpression: path.MatchRoot("azure_environment")}
	require.Empty(t, config.GetAttribute(context.Background(), request.Path, &request.ConfigValue))
	response := validator.StringResponse{}
	platformHubAzureSubscriptionAccountEnvironmentEndpointsValidator{}.ValidateString(context.Background(), request, &response)
	for _, diagnostic := range response.Diagnostics {
		summaries = append(summaries, diagnostic.Summary())
	}
	return response.Diagnostics.ErrorsCount(), summaries
}

func TestPlatformHubAzureSubscriptionAccountEnvironmentEndpointsValidator(t *testing.T) {
	unknown := any(tftypes.UnknownValue)
	null := any(nil)

	for _, testCase := range []struct {
		name          string
		environment   any
		management    any
		storage       any
		wantErrors    int
		wantSummaryIn string
	}{
		// The public Azure cloud names no environment, whatever the endpoints hold.
		{name: "a blank environment with null endpoints is accepted", environment: "", management: null, storage: null},
		{name: "a blank environment with blank endpoints is accepted", environment: "", management: "", storage: ""},
		{name: "a null environment is skipped", environment: null, management: null, storage: null},
		{name: "an unknown environment is skipped", environment: unknown, management: null, storage: null},
		// A named environment needs both endpoints set to a non-blank value.
		{name: "a named environment with both endpoints is accepted", environment: "AzureChinaCloud", management: "https://management.core.chinacloudapi.cn/", storage: "core.chinacloudapi.cn"},
		{name: "a named environment with a null management endpoint is refused", environment: "AzureChinaCloud", management: null, storage: "core.chinacloudapi.cn", wantErrors: 1, wantSummaryIn: "Has No Service Management Endpoint Base URI"},
		{name: "a named environment with a null storage suffix is refused", environment: "AzureChinaCloud", management: "https://management.core.chinacloudapi.cn/", storage: null, wantErrors: 1, wantSummaryIn: "Has No Service Management Endpoint Suffix"},
		{name: "a named environment with two null endpoints is refused twice", environment: "AzureChinaCloud", management: null, storage: null, wantErrors: 2},
		{name: "a named environment with a blank management endpoint is refused", environment: "AzureChinaCloud", management: "   ", storage: "core.chinacloudapi.cn", wantErrors: 1, wantSummaryIn: "Has No Service Management Endpoint Base URI"},
		{name: "a named environment with two blank endpoints is refused twice", environment: "AzureChinaCloud", management: "", storage: "", wantErrors: 2},
		// An endpoint that is not known yet defers the check to the apply.
		{name: "an unknown management endpoint defers the check", environment: "AzureChinaCloud", management: unknown, storage: "core.chinacloudapi.cn"},
		{name: "an unknown storage suffix defers the check", environment: "AzureChinaCloud", management: "https://management.core.chinacloudapi.cn/", storage: unknown},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			errors, summaries := runEnvironmentEndpointsValidator(t, testCase.environment, testCase.management, testCase.storage)
			require.Equal(t, testCase.wantErrors, errors)
			if testCase.wantSummaryIn != "" {
				require.Contains(t, strings.Join(summaries, "|"), testCase.wantSummaryIn)
			}
		})
	}
}
