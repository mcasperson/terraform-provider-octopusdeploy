package octopusdeploy_framework

import (
	"net/url"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

// The guard that keeps a secret of a list element from following the element's address to another server is measured
// end to end in TestAccJiraServiceManagementIntegrationConfigurationRefusesBaseURLChangeWithoutToken. These are the
// shapes of the write it decides on.

func listSecretTestSection() schemas.ConfigurationSection {
	return schemas.ConfigurationSection{
		ResourceName: "list_secrets_test",
		ListSecretAddresses: []schemas.ConfigurationListSecretAddress{{
			List: "connections", Secret: "token", Address: "base_url",
			SameServer: func(a, b string) bool {
				host := func(v string) string {
					parsed, err := url.Parse(v)
					if err != nil {
						return v
					}
					return parsed.Host
				}
				return host(a) == host(b)
			},
		}},
		Fields: []schemas.ConfigurationField{
			{Name: "connections", JSON: "Connections", Kind: schemas.ConfigurationObjectList, Fields: []schemas.ConfigurationField{
				{Name: "connection_name", JSON: "ConnectionName", Kind: schemas.ConfigurationString, Key: true},
				{Name: "base_url", JSON: "BaseUrl", Kind: schemas.ConfigurationString},
				{Name: "token", JSON: "Token", Kind: schemas.ConfigurationSecret},
			}},
		},
	}
}

func listSecretTestConfigured(elements ...tftypes.Value) map[string]tftypes.Value {
	objectType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"connection_name": tftypes.String,
		"base_url":        tftypes.String,
		"token":           tftypes.String,
	}}
	list := tftypes.NewValue(tftypes.List{ElementType: objectType}, elements)
	return map[string]tftypes.Value{"connections": list}
}

func listSecretTestElement(name, base string, tokenNamed bool, token string) tftypes.Value {
	attrs := map[string]tftypes.Value{
		"connection_name": tftypes.NewValue(tftypes.String, name),
		"base_url":        tftypes.NewValue(tftypes.String, base),
	}
	if tokenNamed {
		attrs["token"] = tftypes.NewValue(tftypes.String, token)
	} else {
		attrs["token"] = tftypes.NewValue(tftypes.String, nil)
	}
	return tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"connection_name": tftypes.String,
		"base_url":        tftypes.String,
		"token":           tftypes.String,
	}}, attrs)
}

func listSecretTestServer(tokens map[string]bool, bases map[string]string) map[string]any {
	connections := []any{}
	for name, base := range bases {
		connections = append(connections, map[string]any{
			"ConnectionName": name,
			"BaseUrl":        base,
			"Token":          map[string]any{"HasValue": tokens[name]},
		})
	}
	return map[string]any{"Connections": connections}
}

func TestConfigurationListSecretAddressMoves(t *testing.T) {
	r := &configurationSectionResource{section: listSecretTestSection()}
	server := listSecretTestServer(
		map[string]bool{"Prod": true, "NoToken": false, "Gone": false},
		map[string]string{"Prod": "https://a.example.com", "NoToken": "https://a.example.com", "Gone": "https://a.example.com"},
	)

	// The address of the element that holds a token moves while the configuration leaves the token out.
	problems := r.configurationListSecretAddressMoves(
		listSecretTestConfigured(listSecretTestElement("Prod", "https://b.example.com", false, "")), server)
	require.Len(t, problems, 1)
	require.Contains(t, problems[0], "connections.base_url changes from https://a.example.com to https://b.example.com")
	require.Contains(t, problems[0], `"Prod"`)
	require.Contains(t, problems[0], "connections.token")

	// Naming the token, or clearing it with "", gives Octopus the author's choice, so the move is allowed.
	require.Empty(t, r.configurationListSecretAddressMoves(
		listSecretTestConfigured(listSecretTestElement("Prod", "https://b.example.com", true, "new-token")), server))
	require.Empty(t, r.configurationListSecretAddressMoves(
		listSecretTestConfigured(listSecretTestElement("Prod", "https://b.example.com", true, "")), server))

	// An element without a stored token has no secret to follow, and a new element holds nothing Octopus keeps.
	require.Empty(t, r.configurationListSecretAddressMoves(
		listSecretTestConfigured(listSecretTestElement("NoToken", "https://b.example.com", false, "")), server))
	require.Empty(t, r.configurationListSecretAddressMoves(
		listSecretTestConfigured(listSecretTestElement("New", "https://b.example.com", false, "")), server))

	// A different spelling of the same server is not a move.
	require.Empty(t, r.configurationListSecretAddressMoves(
		listSecretTestConfigured(listSecretTestElement("Prod", "https://a.example.com/other", false, "")), server))

	// An empty address clears it, which the global SecretAddress check also allows.
	require.Empty(t, r.configurationListSecretAddressMoves(
		listSecretTestConfigured(listSecretTestElement("Prod", "", false, "")), server))

	// The configuration leaving the list out sends the stored elements back unchanged, so nothing moves.
	require.Empty(t, r.configurationListSecretAddressMoves(map[string]tftypes.Value{}, server))

	// Octopus that does not report whether it holds a secret cannot be shown to leak one, so the write is allowed.
	require.Empty(t, r.configurationListSecretAddressMoves(
		listSecretTestConfigured(listSecretTestElement("Prod", "https://b.example.com", false, "")),
		map[string]any{"Connections": []any{map[string]any{"ConnectionName": "Prod", "BaseUrl": "https://a.example.com"}}}))
}