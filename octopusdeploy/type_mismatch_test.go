package octopusdeploy

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"
)

const testGUID = "00000000-0000-0000-0000-000000000001"

// accountDocuments holds an account of every type the client knows.
var accountDocuments = map[string]string{
	"AmazonWebServicesAccount":     `"AccessKey":"a","SecretKey":{"HasValue":true}`,
	"AmazonWebServicesOidcAccount": `"RoleArn":"arn"`,
	"AzureServicePrincipal":        `"SubscriptionNumber":"` + testGUID + `","ClientId":"` + testGUID + `","TenantId":"` + testGUID + `","Password":{"HasValue":true}`,
	"AzureOidc":                    `"SubscriptionNumber":"` + testGUID + `","ClientId":"` + testGUID + `","TenantId":"` + testGUID + `"`,
	"AzureSubscription":            `"SubscriptionNumber":"` + testGUID + `"`,
	"GoogleCloudAccount":           `"JsonKey":{"HasValue":true}`,
	"GenericOidcAccount":           `"Audience":"a"`,
	"SshKeyPair":                   `"Username":"u","PrivateKeyFile":{"HasValue":true}`,
	"Token":                        `"Token":{"HasValue":true}`,
	"UsernamePassword":             `"Username":"u"`,
	"SomethingNew":                 `"Username":"u"`,
}

// typedResources maps each resource that shares a collection with resources of
// other types to the type it manages.
var typedResources = map[string]struct {
	managed    string
	attributes map[string]string
}{
	"octopusdeploy_aws_openid_connect_account": {"AmazonWebServicesOidcAccount", map[string]string{"role_arn": "arn"}},
	"octopusdeploy_azure_service_principal":    {"AzureServicePrincipal", map[string]string{"application_id": testGUID, "tenant_id": testGUID, "subscription_id": testGUID, "password": "first"}},
	"octopusdeploy_azure_openid_connect":       {"AzureOidc", map[string]string{"application_id": testGUID, "tenant_id": testGUID, "subscription_id": testGUID}},
	"octopusdeploy_gcp_account":                {"GoogleCloudAccount", map[string]string{"json_key": "first"}},
	"octopusdeploy_ssh_key_account":            {"SshKeyPair", map[string]string{"username": "u", "private_key_file": "first"}},
	"octopusdeploy_token_account":              {"Token", map[string]string{"token": "first"}},
	"octopusdeploy_static_worker_pool":         {"StaticWorkerPool", nil},
	"octopusdeploy_dynamic_worker_pool":        {"DynamicWorkerPool", map[string]string{"worker_type": "Ubuntu2204"}},
}

// fakeOctopus answers every read of an account, pool, target or worker with the document, and refuses every change.
func fakeOctopus(t *testing.T, document *string) *client.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method != http.MethodGet:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"ErrorMessage":"refused"}`))
		case strings.Contains(r.URL.Path, "/accounts/") || strings.Contains(r.URL.Path, "/workerpools/"),
			strings.Contains(r.URL.Path, "/machines/") || strings.Contains(r.URL.Path, "/workers/"):
			_, _ = w.Write([]byte(*document))
		default:
			_, _ = w.Write([]byte(`{"Application":"Octopus Deploy","Version":"2027.1.0","Links":{}}`))
		}
	}))
	t.Cleanup(server.Close)

	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	octopus, err := client.NewClient(nil, address, "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "Spaces-1")
	require.NoError(t, err)
	return octopus
}

// An import can name an entity of any type in the collection. Asserting the type
// without checking it crashed the provider.
func TestReadReportsAnEntityOfAnotherType(t *testing.T) {
	var document string
	octopus := fakeOctopus(t, &document)

	for name, r := range Provider().ResourcesMap {
		expected, isTyped := typedResources[name]
		if !isTyped {
			// a new account or worker pool resource has to be added to the list
			require.False(t, strings.HasSuffix(name, "_account") || strings.HasSuffix(name, "_worker_pool"), name)
			continue
		}

		documents := map[string]string{}
		if strings.HasSuffix(name, "_worker_pool") {
			for _, poolType := range []string{"StaticWorkerPool", "DynamicWorkerPool"} {
				documents[poolType] = fmt.Sprintf(`{"Id":"Things-1","Name":"n","SpaceId":"Spaces-1","WorkerPoolType":%q,"WorkerType":"Ubuntu2204"}`, poolType)
			}
		} else {
			for accountType, fields := range accountDocuments {
				documents[accountType] = fmt.Sprintf(`{"Id":"Things-1","Name":"n","SpaceId":"Spaces-1","AccountType":%q,%s}`, accountType, fields)
			}
		}

		for entityType, body := range documents {
			t.Run(name+"/"+entityType, func(t *testing.T) {
				document = body
				d := r.TestResourceData()
				d.SetId("things-1")

				diags := r.ReadContext(context.Background(), d, octopus)

				if entityType == expected.managed {
					require.False(t, diags.HasError(), "%v", diags)
					require.Equal(t, "Things-1", d.Id(), "the ID must be spelled as Octopus answers it")
					return
				}
				require.True(t, diags.HasError())
				if entityType == "SomethingNew" {
					// the client refuses a type it does not know before the resource sees it
					require.Contains(t, diags[0].Summary, "AccountType")
				} else {
					require.Contains(t, diags[0].Summary, "Things-1 is a "+entityType)
				}
				require.NotEmpty(t, d.Id(), "a failed read must not remove the resource from the state")
			})
		}
	}
}

// SDK v2 stores the planned values of a failed update, so a secret that Octopus
// refused looked applied and the next plan was empty.
func TestFailedUpdateKeepsPriorState(t *testing.T) {
	document := `{}`
	octopus := fakeOctopus(t, &document)

	for name, r := range Provider().ResourcesMap {
		expected, isTyped := typedResources[name]
		if !isTyped {
			continue
		}
		t.Run(name, func(t *testing.T) {
			prior := &terraform.InstanceState{ID: "Things-1", Attributes: map[string]string{"id": "Things-1", "name": "n", "space_id": "Spaces-1", "description": "first"}}
			diff := &terraform.InstanceDiff{Attributes: map[string]*terraform.ResourceAttrDiff{"description": {Old: "first", New: "second"}}}
			for attribute, value := range expected.attributes {
				prior.Attributes[attribute] = value
				if value == "first" {
					diff.Attributes[attribute] = &terraform.ResourceAttrDiff{Old: "first", New: "second"}
				}
			}

			state, diags := r.Apply(context.Background(), prior, diff, octopus)

			require.True(t, diags.HasError())
			for attribute, value := range prior.Attributes {
				require.Equal(t, value, state.Attributes[attribute], attribute)
			}
		})
	}
}

// The client answers a nil account for a blank name.
func TestCreateReportsABlankName(t *testing.T) {
	document := `{}`
	octopus := fakeOctopus(t, &document)

	for name, r := range Provider().ResourcesMap {
		expected, isTyped := typedResources[name]
		if !isTyped {
			continue
		}
		t.Run(name, func(t *testing.T) {
			raw := map[string]interface{}{"name": " "}
			for attribute, value := range expected.attributes {
				raw[attribute] = value
			}
			d := schema.TestResourceDataRaw(t, r.Schema, raw)
			require.True(t, r.CreateContext(context.Background(), d, octopus).HasError())
			require.Empty(t, d.Id())
		})
	}
}

func TestExpandSSHKeyAccountKeepsTheSpace(t *testing.T) {
	d := schema.TestResourceDataRaw(t, getSSHKeyAccountSchema(), map[string]interface{}{
		"name": "n", "username": "u", "private_key_file": "a", "space_id": "Spaces-2",
	})
	account, err := expandSSHKeyAccount(d)
	require.NoError(t, err)
	require.Equal(t, "Spaces-2", account.GetSpaceID())
}
