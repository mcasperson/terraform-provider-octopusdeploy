package octopusdeploy

import (
	"encoding/base64"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
)

// A JSON service account key, base64 encoded the way the account test of Octopus decodes it.
var gcpTestKey = base64.StdEncoding.EncodeToString([]byte(`{"type":"service_account","project_id":"p"}`))

func TestExpandGoogleCloudPlatformAccount(t *testing.T) {
	data := schema.TestResourceDataRaw(t, getGoogleCloudPlatformAccountSchema(), map[string]interface{}{
		"name":            "a GCP account",
		"json_key":        gcpTestKey,
		"description":     "desc",
		"environments":    []interface{}{"Environments-1"},
		"tenants":         []interface{}{"Tenants-1"},
		"tenant_tags":     []interface{}{"Region/APAC"},
		"space_id":        "Spaces-1",
		"tenanted_deployment_participation": "Tenanted",
	})

	account, err := expandGoogleCloudPlatformAccount(data)
	require.NoError(t, err)
	require.Equal(t, "a GCP account", account.GetName())
	require.Equal(t, "desc", account.GetDescription())
	require.Equal(t, []string{"Environments-1"}, account.GetEnvironmentIDs())
	require.Equal(t, []string{"Tenants-1"}, account.GetTenantIDs())
	require.Equal(t, []string{"Region/APAC"}, account.GetTenantTags())
	require.Equal(t, "Spaces-1", account.GetSpaceID())
	require.Equal(t, "Tenanted", string(account.GetTenantedDeploymentMode()))
	require.True(t, account.JsonKey.HasValue)
	require.Equal(t, gcpTestKey, *account.JsonKey.NewValue)
}

// The client constructor answers a nil account for a name it refuses, and the error has to be
// returned before the account is touched.
func TestExpandGoogleCloudPlatformAccountReturnsConstructorError(t *testing.T) {
	data := schema.TestResourceDataRaw(t, getGoogleCloudPlatformAccountSchema(), map[string]interface{}{
		"name":     "",
		"json_key": gcpTestKey,
	})

	account, err := expandGoogleCloudPlatformAccount(data)
	require.Error(t, err)
	require.Nil(t, account)
}

func TestAsGoogleCloudPlatformAccountRejectsAnotherAccountType(t *testing.T) {
	account, err := accounts.NewUsernamePasswordAccount("a username and password account")
	require.NoError(t, err)
	account.SetID("Accounts-1")

	typed, err := internal.AsAccount[*accounts.GoogleCloudPlatformAccount](account)
	require.Error(t, err)
	require.Nil(t, typed)
	require.Contains(t, err.Error(), "Accounts-1 is a UsernamePassword account, which this resource cannot manage")
}

// Octopus stores a key that is a date and time in another form, so the account would then
// hold something the configuration does not say.
func TestCheckGoogleCloudPlatformKey(t *testing.T) {
	for _, key := range []string{gcpTestKey, "not a date", "2024-01-01"} {
		require.NoError(t, checkGoogleCloudPlatformKey(key), key)
	}
	for _, key := range []string{"2024-01-01T00:00:00Z", "2024-01-01T00:00:00+02:00", "/Date(1704067200000)/"} {
		err := checkGoogleCloudPlatformKey(key)
		require.Error(t, err, key)
		// The error must not name the attribute, because Terraform would print the key.
		require.NotContains(t, err.Error(), "2024")
	}
}

// An import with ignore_changes leaves an empty key, and Octopus refuses a write that clears
// it, so an empty one has to be sent as "keep".
func TestKeepUnknownGoogleCloudPlatformKey(t *testing.T) {
	account := func() *accounts.GoogleCloudPlatformAccount {
		account, err := accounts.NewGoogleCloudPlatformAccount("a", core.NewSensitiveValue(gcpTestKey))
		require.NoError(t, err)
		return account
	}

	unknown := account()
	unknown.JsonKey = nil
	keepUnknownGoogleCloudPlatformKey(unknown)
	require.True(t, unknown.JsonKey.HasValue)
	require.Nil(t, unknown.JsonKey.NewValue)

	empty := account()
	empty.JsonKey = &core.SensitiveValue{HasValue: false}
	keepUnknownGoogleCloudPlatformKey(empty)
	require.True(t, empty.JsonKey.HasValue)
	require.Nil(t, empty.JsonKey.NewValue)

	known := account()
	keepUnknownGoogleCloudPlatformKey(known)
	require.Equal(t, gcpTestKey, *known.JsonKey.NewValue)
}

// Octopus stores any text as the key and only fails when the account is used, so the plan
// warns about a value that is not the base64 of a JSON key file.
func TestWarnAboutGoogleCloudPlatformKey(t *testing.T) {
	for value, expected := range map[string]string{
		gcpTestKey: "",
		"eyJ0eXBlIjoidGVzdCJ9": "", // valid base64 of a JSON object
		"": "",
		"  ": "",
		"not base64!": "warning",
		base64.StdEncoding.EncodeToString([]byte("plain text")): "warning",
		"/Date(1704067200000)/": "warning",
	} {
		requireSeverity(t, expected, warnAboutGoogleCloudPlatformKey(value, nil), value)
	}
}

// The decoder has to agree with the one of Octopus: it ignores white space and accepts the
// URL-safe alphabet.
func TestDecodeGoogleCloudPlatformKey(t *testing.T) {
	decoded, err := decodeGoogleCloudPlatformKey(gcpTestKey)
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"service_account","project_id":"p"}`, string(decoded))

	decoded, err = decodeGoogleCloudPlatformKey("  eyJ0eXBl\nIjoidGVzdCJ9\n  ")
	require.NoError(t, err)
	require.Equal(t, `{"type":"test"}`, string(decoded))

	urlSafe := base64.URLEncoding.EncodeToString([]byte{0xfb, 0xff, 0xfe})
	decoded, err = decodeGoogleCloudPlatformKey(urlSafe)
	require.NoError(t, err)
	require.Equal(t, []byte{0xfb, 0xff, 0xfe}, decoded)

	_, err = decodeGoogleCloudPlatformKey("not base64!")
	require.Error(t, err)
}

// Octopus reads an empty environment list as "every environment", so an account created
// without environments is open rather than closed.
func TestWarnAboutUnlimitedEnvironments(t *testing.T) {
	account, err := accounts.NewGoogleCloudPlatformAccount("a", core.NewSensitiveValue(gcpTestKey))
	require.NoError(t, err)
	account.SetID("Accounts-1")

	require.Len(t, warnAboutUnlimitedEnvironments(account), 1)

	account.EnvironmentIDs = []string{"Environments-1"}
	require.Empty(t, warnAboutUnlimitedEnvironments(account))
}