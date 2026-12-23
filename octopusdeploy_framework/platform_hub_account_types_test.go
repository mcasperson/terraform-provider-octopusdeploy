package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// Offline tests for the Platform Hub Azure Subscription and GCP OpenID Connect
// accounts. They need no Octopus instance.

func TestPlatformHubAccountPaths(t *testing.T) {
	require.Equal(t, "/api/platformhub/accounts", platformHubAccountsPath())
	require.Equal(t, "/api/platformhub/accounts/Accounts-1", platformHubAccountPath("Accounts-1"))
	require.Equal(t, "/api/platformhub/accounts/a%2Fb", platformHubAccountPath("a/b"))
	require.Equal(t, "/api/platformhub/accounts?skip=0&take=2147483647&accountType=AzureSubscription", platformHubAccountsOfTypePath(schemas.PlatformHubAzureSubscriptionAccountType))
	require.Equal(t, "/api/platformhub/accounts?skip=0&take=2147483647&accountType=GoogleCloudOidcAccount", platformHubAccountsOfTypePath(schemas.GcpOpenIDConnectAccountType))
}

func toJSONMap(t *testing.T, value any) map[string]any {
	t.Helper()
	body, err := json.Marshal(value)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(body, &decoded))
	return decoded
}

func azureSubscriptionModel() schemas.PlatformHubAzureSubscriptionAccountModel {
	model := schemas.PlatformHubAzureSubscriptionAccountModel{
		Name:                  types.StringValue("Management"),
		Description:           types.StringValue("Classic deployments"),
		Slug:                  types.StringUnknown(),
		SubscriptionID:        types.StringValue("00000000-0000-0000-0000-000000000001"),
		Certificate:           types.StringValue("MIIC-base64"),
		CertificateThumbprint: types.StringUnknown(),
		AzureEnvironment:      types.StringValue(""),
		ManagementEndpoint:    types.StringValue(""),
		StorageEndpointSuffix: types.StringValue(""),
	}
	model.ID = types.StringUnknown()
	return model
}

// The wire format is one flat object: Octopus moves the account details to the
// top level (AccountCommandConverter), so nothing is nested under Details.
func TestExpandPlatformHubAzureSubscriptionAccountIsFlat(t *testing.T) {
	body := toJSONMap(t, expandPlatformHubAzureSubscriptionAccount(azureSubscriptionModel(), false))

	require.Equal(t, "AzureSubscription", body["AccountType"])
	require.Equal(t, "Management", body["Name"])
	require.Equal(t, "Classic deployments", body["Description"])
	require.Equal(t, "00000000-0000-0000-0000-000000000001", body["SubscriptionNumber"])
	require.Contains(t, body, "AzureEnvironment")
	require.Contains(t, body, "ServiceManagementEndpointBaseUri")
	require.Contains(t, body, "ServiceManagementEndpointSuffix")
	require.NotContains(t, body, "Details")
	// Octopus computes the thumbprint, and a thumbprint sent without a
	// certificate would overwrite the stored one.
	require.NotContains(t, body, "CertificateThumbprint")
}

// A create carries no ID or slug of its own; a modify carries both.
func TestExpandPlatformHubAzureSubscriptionAccountIdentity(t *testing.T) {
	body := toJSONMap(t, expandPlatformHubAzureSubscriptionAccount(azureSubscriptionModel(), false))
	require.NotContains(t, body, "Id")
	require.NotContains(t, body, "Slug")

	model := azureSubscriptionModel()
	model.ID = types.StringValue("Accounts-7")
	model.Slug = types.StringValue("management")
	body = toJSONMap(t, expandPlatformHubAzureSubscriptionAccount(model, true))
	require.Equal(t, "Accounts-7", body["Id"])
	require.Equal(t, "management", body["Slug"])
}

// Octopus cannot generate a certificate for a Platform Hub account, so both a
// create and a modify always send the configured one.
func TestExpandPlatformHubAzureSubscriptionAccountSendsTheCertificate(t *testing.T) {
	for _, modify := range []bool{false, true} {
		model := azureSubscriptionModel()
		model.ID = types.StringValue("Accounts-7")
		model.Certificate = types.StringValue("MIIC-base64")

		body := toJSONMap(t, expandPlatformHubAzureSubscriptionAccount(model, modify))

		certificate, ok := body["CertificateBytes"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, true, certificate["HasValue"])
		require.Equal(t, "MIIC-base64", certificate["NewValue"])
	}
}

const platformHubAzureSubscriptionAccountDocument = `{
	"Id": "Accounts-7",
	"Name": "Management",
	"Description": "Classic deployments",
	"Slug": "management",
	"AccountType": "AzureSubscription",
	"SubscriptionNumber": "00000000-0000-0000-0000-000000000001",
	"CertificateBytes": {"HasValue": true, "NewValue": null},
	"CertificateThumbprint": "5F7E885545F7E55A999712B765D338349D8CED8C",
	"AzureEnvironment": "AzureChinaCloud",
	"ServiceManagementEndpointBaseUri": "https://management.core.chinacloudapi.cn/",
	"ServiceManagementEndpointSuffix": "core.chinacloudapi.cn",
	"Links": {"Self": "/api/platformhub/accounts/Accounts-7"}
}`

func TestFlattenPlatformHubAzureSubscriptionAccountKeepsTheCertificate(t *testing.T) {
	var account platformHubAzureSubscriptionAccount
	require.NoError(t, json.Unmarshal([]byte(platformHubAzureSubscriptionAccountDocument), &account))

	model := azureSubscriptionModel()
	model.Certificate = types.StringValue("MIIC-base64")
	flattenPlatformHubAzureSubscriptionAccount(&account, &model)

	require.Equal(t, "Accounts-7", model.ID.ValueString())
	require.Equal(t, "Management", model.Name.ValueString())
	require.Equal(t, "management", model.Slug.ValueString())
	require.Equal(t, "00000000-0000-0000-0000-000000000001", model.SubscriptionID.ValueString())
	require.Equal(t, "5F7E885545F7E55A999712B765D338349D8CED8C", model.CertificateThumbprint.ValueString())
	require.Equal(t, "AzureChinaCloud", model.AzureEnvironment.ValueString())
	require.Equal(t, "https://management.core.chinacloudapi.cn/", model.ManagementEndpoint.ValueString())
	require.Equal(t, "core.chinacloudapi.cn", model.StorageEndpointSuffix.ValueString())
	// Octopus never returns the certificate, so the configured one is kept.
	require.Equal(t, "MIIC-base64", model.Certificate.ValueString())
}

func TestFlattenPlatformHubAzureSubscriptionAccountForDataSourceHasNoCertificate(t *testing.T) {
	var account platformHubAzureSubscriptionAccount
	require.NoError(t, json.Unmarshal([]byte(platformHubAzureSubscriptionAccountDocument), &account))

	value, diags := flattenPlatformHubAzureSubscriptionAccountForDataSource(&account)
	require.False(t, diags.HasError())

	attributes := value.(types.Object).Attributes()
	require.NotContains(t, attributes, "certificate")
	require.Equal(t, types.StringValue("5F7E885545F7E55A999712B765D338349D8CED8C"), attributes["certificate_thumbprint"])
	require.Equal(t, types.StringValue("management"), attributes["slug"])
}

func gcpModel() schemas.PlatformHubGcpOpenIDConnectAccountModel {
	model := schemas.PlatformHubGcpOpenIDConnectAccountModel{
		Name:                   types.StringValue("Workload identity"),
		Description:            types.StringValue(""),
		Slug:                   types.StringUnknown(),
		Audience:               types.StringValue("//iam.googleapis.com/projects/1/locations/global/workloadIdentityPools/octopus/providers/octopus"),
		TokenLifetimeSeconds:   types.Int64Value(1800),
		ExecutionSubjectKeys:   types.ListValueMust(types.StringType, []attr.Value{types.StringValue("space"), types.StringValue("project")}),
		HealthSubjectKeys:      types.ListValueMust(types.StringType, []attr.Value{}),
		AccountTestSubjectKeys: types.ListNull(types.StringType),
		CustomClaims:           types.MapValueMust(types.StringType, map[string]attr.Value{"team": types.StringValue("platform")}),
	}
	model.ID = types.StringUnknown()
	return model
}

func TestExpandPlatformHubGcpOpenIDConnectAccount(t *testing.T) {
	body := toJSONMap(t, expandPlatformHubGcpOpenIDConnectAccount(gcpModel(), false))

	require.Equal(t, "GoogleCloudOidcAccount", body["AccountType"])
	require.Equal(t, "Workload identity", body["Name"])
	// Octopus stores the lifetime as a string.
	require.Equal(t, "1800", body["TokenLifetimeSeconds"])
	require.Equal(t, []any{"space", "project"}, body["DeploymentSubjectKeys"])
	// Empty and null lists are sent as empty arrays so that keys can be cleared.
	require.Equal(t, []any{}, body["HealthCheckSubjectKeys"])
	require.Equal(t, []any{}, body["AccountTestSubjectKeys"])
	require.Equal(t, map[string]any{"team": "platform"}, body["CustomClaims"])
	require.NotContains(t, body, "Id")
	require.NotContains(t, body, "Slug")
	require.NotContains(t, body, "Details")
	// Platform Hub accounts have no space scoping.
	require.NotContains(t, body, "EnvironmentIds")
	require.NotContains(t, body, "TenantIds")
}

func TestExpandPlatformHubGcpOpenIDConnectAccountForModify(t *testing.T) {
	model := gcpModel()
	model.ID = types.StringValue("Accounts-9")
	model.Slug = types.StringValue("workload-identity")

	body := toJSONMap(t, expandPlatformHubGcpOpenIDConnectAccount(model, true))

	require.Equal(t, "Accounts-9", body["Id"])
	require.Equal(t, "workload-identity", body["Slug"])
}

func TestFlattenPlatformHubGcpOpenIDConnectAccount(t *testing.T) {
	document := `{
		"Id": "Accounts-9", "Name": "Workload identity", "Description": "", "Slug": "workload-identity",
		"AccountType": "GoogleCloudOidcAccount", "Audience": "aud", "TokenLifetimeSeconds": "1800",
		"DeploymentSubjectKeys": ["space"], "HealthCheckSubjectKeys": null,
		"CustomClaims": {"team": "platform"}
	}`
	var account platformHubGcpOpenIDConnectAccount
	require.NoError(t, json.Unmarshal([]byte(document), &account))

	var model schemas.PlatformHubGcpOpenIDConnectAccountModel
	diags := flattenPlatformHubGcpOpenIDConnectAccount(&account, &model)
	require.False(t, diags.HasError())

	require.Equal(t, "Accounts-9", model.ID.ValueString())
	require.Equal(t, "workload-identity", model.Slug.ValueString())
	require.Equal(t, int64(1800), model.TokenLifetimeSeconds.ValueInt64())
	require.Equal(t, types.ListValueMust(types.StringType, []attr.Value{types.StringValue("space")}), model.ExecutionSubjectKeys)
	// Missing lists and claims read back as the empty values the schema
	// defaults to, so they do not show as a change.
	require.Equal(t, types.ListValueMust(types.StringType, []attr.Value{}), model.HealthSubjectKeys)
	require.Equal(t, types.ListValueMust(types.StringType, []attr.Value{}), model.AccountTestSubjectKeys)
	require.Equal(t, types.MapValueMust(types.StringType, map[string]attr.Value{"team": types.StringValue("platform")}), model.CustomClaims)
}

func TestFlattenPlatformHubGcpOpenIDConnectAccountTokenLifetime(t *testing.T) {
	var model schemas.PlatformHubGcpOpenIDConnectAccountModel

	missing := platformHubGcpOpenIDConnectAccount{ID: "Accounts-9"}
	require.False(t, flattenPlatformHubGcpOpenIDConnectAccount(&missing, &model).HasError())
	require.Equal(t, schemas.DefaultGcpOpenIDConnectAccountTokenLifetimeSeconds, model.TokenLifetimeSeconds.ValueInt64())
	require.Equal(t, types.MapValueMust(types.StringType, map[string]attr.Value{}), model.CustomClaims)

	invalid := platformHubGcpOpenIDConnectAccount{ID: "Accounts-9", TokenLifetimeSeconds: "an hour"}
	require.True(t, flattenPlatformHubGcpOpenIDConnectAccount(&invalid, &model).HasError())
}

func TestFlattenPlatformHubGcpOpenIDConnectAccountForDataSource(t *testing.T) {
	account := platformHubGcpOpenIDConnectAccount{ID: "Accounts-9", Name: "Workload identity", Slug: "workload-identity", Audience: "aud", TokenLifetimeSeconds: "600"}

	value, diags := flattenPlatformHubGcpOpenIDConnectAccountForDataSource(&account)
	require.False(t, diags.HasError())

	attributes := value.(types.Object).Attributes()
	require.Len(t, attributes, len(schemas.PlatformHubGcpOpenIDConnectAccountObjectType()))
	require.Equal(t, types.Int64Value(600), attributes["token_lifetime_seconds"])
}

func TestExpandPlatformHubGenericOidcAccountUsesDeploymentSubjectKeys(t *testing.T) {
	model := schemas.PlatformHubGenericOidcAccountModel{
		Name:                 types.StringValue("Generic"),
		Description:          types.StringValue("Generic OIDC"),
		ExecutionSubjectKeys: types.SetValueMust(types.StringType, []attr.Value{types.StringValue("space"), types.StringValue("project")}),
		Audience:             types.StringValue("api://default"),
	}
	model.ID = types.StringUnknown()

	request, diags := expandPlatformHubGenericOidcAccount(context.Background(), &model, false)
	require.False(t, diags.HasError())
	body := toJSONMap(t, request)

	require.Equal(t, "GenericOidcAccount", body["AccountType"])
	require.Equal(t, []any{"space", "project"}, body["DeploymentSubjectKeys"])
	require.NotContains(t, body, "ExecutionSubjectKeys")
	require.NotContains(t, body, "Id")

	model.ID = types.StringValue("Accounts-10")
	request, diags = expandPlatformHubGenericOidcAccount(context.Background(), &model, true)
	require.False(t, diags.HasError())
	require.Equal(t, "Accounts-10", toJSONMap(t, request)["Id"])
}

func TestFlattenPlatformHubGenericOidcAccountReadsDeploymentSubjectKeys(t *testing.T) {
	document := `{
		"Id": "Accounts-10", "Name": "Generic", "Description": "Generic OIDC",
		"AccountType": "GenericOidcAccount", "Audience": "api://default",
		"DeploymentSubjectKeys": ["space", "project"]
	}`
	var account platformHubGenericOidcAccount
	require.NoError(t, json.Unmarshal([]byte(document), &account))

	var model schemas.PlatformHubGenericOidcAccountModel
	flattenPlatformHubGenericOidcAccount(context.Background(), &account, &model)

	require.Equal(t, "Accounts-10", model.ID.ValueString())
	require.Equal(t, "GenericOidcAccount", account.AccountType)
	require.Equal(t, types.SetValueMust(types.StringType, []attr.Value{types.StringValue("space"), types.StringValue("project")}), model.ExecutionSubjectKeys)
	require.Equal(t, "api://default", model.Audience.ValueString())
}

func TestFilterAndPagePlatformHubAccounts(t *testing.T) {
	accounts := []*platformHubGcpOpenIDConnectAccount{
		{ID: "Accounts-1", Name: "Alpha"},
		{ID: "Accounts-2", Name: "alphabet"},
		{ID: "Accounts-3", Name: "Beta"},
	}

	ids := func(found []*platformHubGcpOpenIDConnectAccount) []string {
		result := []string{}
		for _, account := range found {
			result = append(result, account.ID)
		}
		return result
	}

	require.Equal(t, []string{"Accounts-1", "Accounts-2", "Accounts-3"}, ids(filterPlatformHubGcpOpenIDConnectAccounts(accounts, nil, "", "")))
	require.Equal(t, []string{"Accounts-3"}, ids(filterPlatformHubGcpOpenIDConnectAccounts(accounts, []string{"Accounts-3"}, "", "")))
	// The exact name is matched case sensitively, the partial name is not.
	require.Equal(t, []string{"Accounts-1"}, ids(filterPlatformHubGcpOpenIDConnectAccounts(accounts, nil, "Alpha", "")))
	require.Equal(t, []string{"Accounts-1", "Accounts-2"}, ids(filterPlatformHubGcpOpenIDConnectAccounts(accounts, nil, "", "ALPHA")))

	require.Equal(t, []string{"Accounts-2", "Accounts-3"}, ids(pagePlatformHubAccounts(accounts, 1, 0)))
	require.Equal(t, []string{"Accounts-2"}, ids(pagePlatformHubAccounts(accounts, 1, 1)))
	require.Equal(t, []string{}, ids(pagePlatformHubAccounts(accounts, 5, 0)))

	azure := []*platformHubAzureSubscriptionAccount{{ID: "Accounts-4", Name: "Management"}}
	require.Len(t, filterPlatformHubAzureSubscriptionAccounts(azure, nil, "Management", ""), 1)
	require.Empty(t, filterPlatformHubAzureSubscriptionAccounts(azure, nil, "management", ""))
}
