package octopusdeploy

import (
	"encoding/json"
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

func newTestServiceFabricTarget(mode string) *serviceFabricTarget {
	endpoint := machines.NewAzureServiceFabricEndpoint()
	endpoint.SecurityMode = mode
	return &serviceFabricTarget{DeploymentTarget: machines.NewDeploymentTarget("t", endpoint, []string{"Environments-1"}, []string{"web"})}
}

// serviceFabricConfig is a configuration that names only these values.
func serviceFabricConfig(values map[string]cty.Value) cty.Value {
	attributes := map[string]cty.Value{}
	for name, attribute := range getAzureServiceFabricClusterDeploymentTargetResourceSchema() {
		if attribute.Type.String() == "TypeString" {
			attributes[name] = cty.NullVal(cty.String)
		}
	}
	attributes["is_disabled"] = cty.NullVal(cty.Bool)
	attributes["tenants"] = cty.NullVal(cty.List(cty.String))
	attributes["tenant_tags"] = cty.NullVal(cty.List(cty.String))
	for name, value := range values {
		attributes[name] = value
	}
	return cty.ObjectVal(attributes)
}

func TestServiceFabricTargetKeepsTheWorkerPoolAndReadsNumbers(t *testing.T) {
	var target serviceFabricTarget
	require.NoError(t, json.Unmarshal([]byte(`{"Id":"Machines-1","Name":"t","SpaceId":"Spaces-1","Endpoint":{"CommunicationStyle":"AzureServiceFabricCluster","ConnectionEndpoint":"c","SecurityMode":7,"AadCredentialType":5,"DefaultWorkerPoolId":"WorkerPools-1"}}`), &target))
	require.Equal(t, "7", target.endpoint().SecurityMode)
	require.Equal(t, "5", target.endpoint().AadCredentialType)
	require.Equal(t, "WorkerPools-1", target.DefaultWorkerPoolID)

	content, err := json.Marshal(&target)
	require.NoError(t, err)
	var document map[string]interface{}
	require.NoError(t, json.Unmarshal(content, &document))
	require.Equal(t, "Machines-1", document["Id"])
	endpoint := document["Endpoint"].(map[string]interface{})
	require.Equal(t, "WorkerPools-1", endpoint["DefaultWorkerPoolId"])
	require.Equal(t, "AzureServiceFabricCluster", endpoint["CommunicationStyle"])
	require.Equal(t, "c", endpoint["ConnectionEndpoint"])
}

func TestServiceFabricTargetReadsOtherAnswers(t *testing.T) {
	for _, answer := range []string{`{"Id":"Machines-1","Name":"t"}`, `{"Id":"Machines-1","Name":"t","Endpoint":null}`, `{"Id":"Machines-1","Name":"t","Endpoint":{"CommunicationStyle":"None"}}`} {
		var target serviceFabricTarget
		require.NoError(t, json.Unmarshal([]byte(answer), &target), answer)
		require.NotNil(t, target.DeploymentTarget, answer)
	}
}

func TestKeepUnnamedServiceFabricValues(t *testing.T) {
	current := newTestServiceFabricTarget(serviceFabricClientCertificate)
	current.DefaultWorkerPoolID = "WorkerPools-1"
	current.endpoint().ServerCertificateThumbprint = "A"
	current.endpoint().ClientCertificateVariable = "Certificates-1"
	current.endpoint().CertificateStoreName = "Special"

	// Nothing is named, or the mode is empty: a stale plan does not remove the security.
	for _, mode := range []cty.Value{cty.NullVal(cty.String), cty.StringVal(" ")} {
		target := newTestServiceFabricTarget(serviceFabricUnsecure)
		keepUnnamedServiceFabricValues(serviceFabricConfig(map[string]cty.Value{"security_mode": mode}), target, current)
		require.Equal(t, current.endpoint(), target.endpoint())
		require.Equal(t, "WorkerPools-1", target.DefaultWorkerPoolID)
	}

	// The SDK answers the state for an empty text.
	target := newTestServiceFabricTarget(serviceFabricClientCertificate)
	target.endpoint().CertificateStoreName = "Special"
	keepUnnamedServiceFabricValues(serviceFabricConfig(map[string]cty.Value{"certificate_store_name": cty.StringVal("")}), target, current)
	require.Empty(t, target.endpoint().CertificateStoreName)

	// Azure AD also uses the thumbprint, but not the certificate.
	target = newTestServiceFabricTarget(serviceFabricAzureAD)
	keepUnnamedServiceFabricValues(serviceFabricConfig(map[string]cty.Value{"security_mode": cty.StringVal(serviceFabricAzureAD)}), target, current)
	require.Equal(t, "A", target.endpoint().ServerCertificateThumbprint)
	require.Empty(t, target.endpoint().ClientCertificateVariable)
	require.Equal(t, "WorkerPools-1", target.DefaultWorkerPoolID)
}

func TestResolveServiceFabricCertificate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(strings.ToLower(r.URL.Path), "/certificates/certificates-1"):
			_, _ = w.Write([]byte(`{"Id":"Certificates-1","Name":"c"}`))
		case strings.HasSuffix(r.URL.Path, "/certificates/Certificates-2"):
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"ErrorMessage":"no permission"}`))
		case strings.Contains(r.URL.Path, "/certificates/"):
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

	for _, test := range []struct {
		value, expected string
		warnings        int
	}{
		{"", "", 0},
		{"certificates-1", "Certificates-1", 0},
		{"Certificates-2", "Certificates-2", 0}, // not allowed to see it
		{"Certificates-3", "Certificates-3", 1},
		{"Service Fabric client certificate", "Service Fabric client certificate", 1},
		{"#{Certificate}", "#{Certificate}", 1},
		{"Certificates-1/../../users", "Certificates-1/../../users", 1},
	} {
		id, warnings := resolveServiceFabricCertificate(octopus, "Spaces-1", test.value)
		require.Equal(t, test.expected, id)
		require.Len(t, warnings, test.warnings, test.value)
	}
}

func TestWarnAboutUnusedServiceFabricCredentials(t *testing.T) {
	config := serviceFabricConfig(map[string]cty.Value{"client_certificate_variable": cty.StringVal("Certificates-1"), "aad_user_credential_password": cty.StringVal("hidden")})
	warnings := warnAboutUnusedServiceFabricCredentials(config, serviceFabricUnsecure)
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0].Detail, "client_certificate_variable, aad_user_credential_password")
	require.NotContains(t, warnings[0].Detail, "hidden")
	require.Empty(t, warnAboutUnusedServiceFabricCredentials(config, serviceFabricClientCertificate))

	config = serviceFabricConfig(map[string]cty.Value{"aad_client_credential_secret": cty.StringVal("hidden")})
	warnings = warnAboutUnusedServiceFabricCredentials(config, serviceFabricAzureAD)
	require.Len(t, warnings, 1)
	require.NotContains(t, warnings[0].Detail, "hidden")
	require.Nil(t, warnings[0].AttributePath)
}

func TestValidateServiceFabricOption(t *testing.T) {
	validate := validateOption(serviceFabricSecurityModes)
	for _, value := range []string{"", " ", "Unsecure", " secureazuread "} {
		require.Empty(t, validate(value, nil), value)
	}
	for _, value := range []string{"1", "7", "SecureCluster", "SecureAzureAD, SecureClientCertificate"} {
		require.True(t, validate(value, nil).HasError(), value)
	}
}

func TestWarnAboutThumbprint(t *testing.T) {
	thumbprint := strings.Repeat("aB", 20)
	for _, value := range []string{"", thumbprint, " " + thumbprint + " ", "#{Thumbprint}"} {
		require.Empty(t, warnAboutThumbprint(value, nil), value)
	}
	for _, value := range []string{"\u200e" + thumbprint, thumbprint[1:], "x"} {
		warnings := warnAboutThumbprint(value, nil)
		require.Len(t, warnings, 1, value)
		require.Equal(t, diag.Warning, warnings[0].Severity)
	}
	require.Contains(t, warnAboutThumbprint("\u200e"+thumbprint, nil)[0].Detail, `\u200e`)
}
