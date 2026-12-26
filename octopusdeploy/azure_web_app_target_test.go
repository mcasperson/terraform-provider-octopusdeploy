package octopusdeploy

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/stretchr/testify/require"
)

func newTestWebAppTarget(webAppName string, slotName string) *machines.DeploymentTarget {
	endpoint := machines.NewAzureWebAppEndpoint()
	endpoint.WebAppName = webAppName
	endpoint.WebAppSlotName = slotName
	return machines.NewDeploymentTarget("t", endpoint, []string{"Environments-1"}, []string{"web"})
}

// The expected answers come from AzureTargetSite in the Calamari that Octopus ships: with
// each of these names it ignores the slot of the target.
func TestCheckWebAppSlot(t *testing.T) {
	for _, name := range []string{"shop/", "shop(", "shop()", "shop/blue", "shop(blue)", "#{App}/blue"} {
		require.Error(t, checkWebAppSlot(name, "staging"), name)
		require.NoError(t, checkWebAppSlot(name, ""), name)
	}
	for _, name := range []string{"shop", "#{App}", "#{App/Name}", "#{if (x)}a#{/if}-b"} {
		require.NoError(t, checkWebAppSlot(name, "staging"), name)
	}
}

func TestWebAppNamesAreValidated(t *testing.T) {
	severities := func(diags diag.Diagnostics) (found []diag.Severity) {
		for _, d := range diags {
			found = append(found, d.Severity)
		}
		return found
	}
	attributes := getAzureWebAppDeploymentTargetResourceSchema()
	for _, test := range []struct {
		attribute, value string
		expected         []diag.Severity
	}{
		{"web_app_name", "shop-1", nil},
		{"web_app_name", " shop ", nil},
		{"web_app_name", "bücher", nil},
		{"web_app_name", "#{App.Name}-eu", nil},
		{"web_app_name", "shop/blue", []diag.Severity{diag.Warning}},
		{"web_app_name", "\u200bshop", []diag.Severity{diag.Warning}},
		{"web_app_name", " ", []diag.Severity{diag.Error}},
		{"web_app_name", "2024-01-01T00:00:00Z", []diag.Severity{diag.Error, diag.Warning}},
		{"resource_group_name", "my_group.(test)-1", nil},
		{"resource_group_name", "../../other", []diag.Severity{diag.Warning}},
		{"web_app_slot_name", "", nil},
		{"web_app_slot_name", "staging", nil},
		{"web_app_slot_name", "#{Slot}", nil},
		{"web_app_slot_name", " ", []diag.Severity{diag.Error}},
		{"web_app_slot_name", " Production", []diag.Severity{diag.Warning}},
		{"web_app_slot_name", "../../other", []diag.Severity{diag.Warning}},
		{"account_id", " ", []diag.Severity{diag.Error}},
	} {
		diags := attributes[test.attribute].ValidateDiagFunc(test.value, cty.Path{})
		require.Equal(t, test.expected, severities(diags), "%s = %q", test.attribute, test.value)
	}
}

func TestWarnAboutRemovedSlot(t *testing.T) {
	require.Len(t, warnAboutRemovedSlot(newTestWebAppTarget("shop", ""), newTestWebAppTarget("shop", "staging")), 1)
	require.Empty(t, warnAboutRemovedSlot(newTestWebAppTarget("shop", "blue"), newTestWebAppTarget("shop", "staging")))
	require.Empty(t, warnAboutRemovedSlot(newTestWebAppTarget("shop", ""), newTestWebAppTarget("shop", "")))
	require.Empty(t, warnAboutRemovedSlot(newTestWebAppTarget("shop/blue", ""), newTestWebAppTarget("shop", "blue")))
}

func TestUsableAccountID(t *testing.T) {
	for id, expected := range map[string]string{"Accounts-1": "Accounts-1", "accounts-1": "", "azureserviceprincipal-old": "azureserviceprincipal-old", "": ""} {
		require.Equal(t, expected, usableAccountID(id), id)
	}
}

func TestResolveTargetAccount(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/accounts/Accounts-1"):
			_, _ = w.Write([]byte(`{"Id":"Accounts-1","Name":"a","AccountType":"AzureOidc","SubscriptionNumber":"00000000-1111-2222-3333-444444444444","ClientId":"00000000-1111-2222-3333-444444444444","TenantId":"00000000-1111-2222-3333-444444444444"}`))
		case strings.HasSuffix(r.URL.Path, "/accounts/Accounts-2"):
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"ErrorMessage":"no permission"}`))
		case strings.Contains(r.URL.Path, "/accounts/"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"ErrorMessage":"not found"}`))
		default:
			_, _ = w.Write([]byte(`{"Application":"Octopus Deploy","Version":"2027.1.1","Id":"Spaces-1","Name":"Default","Links":{}}`))
		}
	}))
	defer server.Close()
	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	octopus, err := client.NewClient(server.Client(), address, "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "Spaces-1")
	require.NoError(t, err)

	for value, expected := range map[string]string{
		"Accounts-1":   "Accounts-1",
		" accounts-1 ": "Accounts-1",
		"ACCOUNTS-2":   "Accounts-2", // not allowed to see it
	} {
		id, err := resolveTargetAccount(octopus, "Spaces-1", value)
		require.NoError(t, err, value)
		require.Equal(t, expected, id, value)
	}
	_, err = resolveTargetAccount(octopus, "Spaces-1", "My account")
	require.ErrorContains(t, err, "The name of an account does not work")
}
