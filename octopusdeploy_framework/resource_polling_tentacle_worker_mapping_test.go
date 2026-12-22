package octopusdeploy_framework

import (
	"context"
	"net/url"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pollingTentacleWorkerModel(uri string, thumbprint string) *schemas.PollingTentacleWorkerResourceModel {
	model := &schemas.PollingTentacleWorkerResourceModel{
		Name:            types.StringValue("Polling worker"),
		SpaceID:         types.StringValue("Spaces-1"),
		IsDisabled:      types.BoolValue(true),
		MachinePolicyID: types.StringValue("MachinePolicies-1"),
		Uri:             types.StringValue(uri),
		Thumbprint:      types.StringValue(thumbprint),
		WorkerPoolIDs: types.SetValueMust(types.StringType, []attr.Value{
			types.StringValue("WorkerPools-1"),
			types.StringValue("WorkerPools-2"),
		}),
	}
	model.ID = types.StringNull()
	return model
}

func pollingTentacleWorkerFromServer(uri string, thumbprint string) *machines.Worker {
	parsed, _ := url.Parse(uri)
	worker := machines.NewWorker("Polling worker", machines.NewPollingTentacleEndpoint(parsed, thumbprint))
	worker.ID = "Workers-42"
	worker.SpaceID = "Spaces-1"
	worker.IsDisabled = true
	worker.MachinePolicyID = "MachinePolicies-1"
	worker.WorkerPoolIDs = []string{"WorkerPools-2", "WorkerPools-1"}
	worker.HealthStatus = "Unknown"
	return worker
}

func TestExpandPollingTentacleWorkerBuildsAPollingEndpoint(t *testing.T) {
	worker, diags := expandPollingTentacleWorker(context.Background(), pollingTentacleWorkerModel(" poll://abcdefghij0123456789/ ", " ABCDEF "))
	require.False(t, diags.HasError(), "%v", diags)

	assert.Equal(t, "Polling worker", worker.Name)
	assert.Equal(t, "Spaces-1", worker.SpaceID)
	assert.True(t, worker.IsDisabled)
	assert.Equal(t, "MachinePolicies-1", worker.MachinePolicyID)
	assert.ElementsMatch(t, []string{"WorkerPools-1", "WorkerPools-2"}, worker.WorkerPoolIDs)

	endpoint, ok := worker.Endpoint.(*machines.PollingTentacleEndpoint)
	require.True(t, ok, "endpoint is %T", worker.Endpoint)
	assert.Equal(t, schemas.PollingTentacleCommunicationStyle, endpoint.GetCommunicationStyle())
	assert.Equal(t, "poll://abcdefghij0123456789/", endpoint.URI.String())
	assert.Equal(t, "ABCDEF", endpoint.Thumbprint)
}

func TestFlattenPollingTentacleWorkerKeepsAConfiguredUriOctopusOnlyNormalised(t *testing.T) {
	data := pollingTentacleWorkerModel("poll://ABCDEFGHIJ0123456789", "ABCDEF")

	diags := flattenPollingTentacleWorker(context.Background(), data, "Spaces-1", pollingTentacleWorkerFromServer("poll://abcdefghij0123456789/", "ABCDEF"))
	require.False(t, diags.HasError(), "%v", diags)

	assert.Equal(t, "Workers-42", data.ID.ValueString())
	assert.Equal(t, "poll://ABCDEFGHIJ0123456789", data.Uri.ValueString(), "a configured URI that only differs in case and trailing slash is kept as written")
	assert.Equal(t, "ABCDEF", data.Thumbprint.ValueString())

	var pools []string
	require.False(t, data.WorkerPoolIDs.ElementsAs(context.Background(), &pools, false).HasError())
	assert.ElementsMatch(t, []string{"WorkerPools-1", "WorkerPools-2"}, pools)
}

func TestFlattenPollingTentacleWorkerTakesTheServerValueWhenItReallyDiffers(t *testing.T) {
	data := pollingTentacleWorkerModel("poll://configured/", "ABCDEF")

	diags := flattenPollingTentacleWorker(context.Background(), data, "Spaces-1", pollingTentacleWorkerFromServer("poll://changedelsewhere/", "123456"))
	require.False(t, diags.HasError(), "%v", diags)

	assert.Equal(t, "poll://changedelsewhere/", data.Uri.ValueString())
	assert.Equal(t, "123456", data.Thumbprint.ValueString())
}

func TestFlattenPollingTentacleWorkerFillsAnImportedModel(t *testing.T) {
	data := &schemas.PollingTentacleWorkerResourceModel{
		Uri:        types.StringNull(),
		Thumbprint: types.StringNull(),
	}
	data.ID = types.StringValue("Workers-42")

	diags := flattenPollingTentacleWorker(context.Background(), data, "Spaces-1", pollingTentacleWorkerFromServer("poll://abcdefghij0123456789/", "ABCDEF"))
	require.False(t, diags.HasError(), "%v", diags)

	assert.Equal(t, "poll://abcdefghij0123456789/", data.Uri.ValueString())
	assert.Equal(t, "ABCDEF", data.Thumbprint.ValueString())
	assert.Equal(t, "Polling worker", data.Name.ValueString())
	assert.Equal(t, "MachinePolicies-1", data.MachinePolicyID.ValueString())
	assert.True(t, data.IsDisabled.ValueBool())
}

func TestFlattenPollingTentacleWorkerRejectsAnotherCommunicationStyle(t *testing.T) {
	listeningUri, _ := url.Parse("https://listening.test/")
	worker := machines.NewWorker("Listening worker", machines.NewListeningTentacleEndpoint(listeningUri, "ABCDEF"))
	worker.ID = "Workers-7"

	diags := flattenPollingTentacleWorker(context.Background(), pollingTentacleWorkerModel("poll://x/", "ABCDEF"), "Spaces-1", worker)

	require.True(t, diags.HasError())
	assert.Contains(t, diags.Errors()[0].Detail(), "TentaclePassive")
}

func TestPollingTentacleUrisEquivalent(t *testing.T) {
	cases := []struct {
		configured string
		answered   string
		equivalent bool
	}{
		{"poll://abc/", "poll://abc/", true},
		{"poll://abc", "poll://abc/", true},
		{"poll://ABC", "poll://abc/", true},
		{" poll://abc/ ", "poll://abc/", true},
		{"poll://abc/", "poll://abd/", false},
		{"poll://abc/path", "poll://abc/Path", false},
		{"", "", true},
		{"", "poll://abc/", false},
	}
	for _, c := range cases {
		assert.Equal(t, c.equivalent, pollingTentacleUrisEquivalent(c.configured, c.answered), "%q vs %q", c.configured, c.answered)
	}
}

func TestPollingTentacleWorkersQueryPinsTheCommunicationStyle(t *testing.T) {
	data := schemas.PollingTentacleWorkersDataSourceModel{
		IDs:            types.ListValueMust(types.StringType, []attr.Value{types.StringValue("Workers-1")}),
		Name:           types.StringValue("exact"),
		PartialName:    types.StringValue("part"),
		Skip:           types.Int64Value(5),
		Take:           types.Int64Value(10),
		SpaceID:        types.StringValue("Spaces-1"),
		HealthStatuses: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("Healthy")}),
		ShellNames:     types.ListValueMust(types.StringType, []attr.Value{types.StringValue("PowerShell")}),
		Thumbprint:     types.StringValue("ABCDEF"),
		IsDisabled:     types.BoolValue(true),
	}

	query := pollingTentacleWorkersQuery(data)

	assert.Equal(t, []string{"TentacleActive"}, query.CommunicationStyles)
	assert.Equal(t, []string{"Workers-1"}, query.IDs)
	assert.Equal(t, "exact", query.Name)
	assert.Equal(t, "part", query.PartialName)
	assert.Equal(t, 5, query.Skip)
	assert.Equal(t, 10, query.Take)
	assert.Equal(t, []string{"Healthy"}, query.HealthStatuses)
	assert.Equal(t, []string{"PowerShell"}, query.ShellNames)
	assert.Equal(t, "ABCDEF", query.Thumbprint)
	assert.True(t, query.IsDisabled)
}

func TestFlattenPollingTentacleWorkersSkipsOtherCommunicationStyles(t *testing.T) {
	listeningUri, _ := url.Parse("https://listening.test/")
	listening := machines.NewWorker("Listening worker", machines.NewListeningTentacleEndpoint(listeningUri, "ABCDEF"))

	elements := flattenPollingTentacleWorkers([]*machines.Worker{
		pollingTentacleWorkerFromServer("poll://abcdefghij0123456789/", "ABCDEF"),
		listening,
		nil,
	})

	require.Len(t, elements, 1)
	object := elements[0].(types.Object)
	assert.Equal(t, `"Workers-42"`, object.Attributes()["id"].String())
	assert.Equal(t, `"poll://abcdefghij0123456789/"`, object.Attributes()["uri"].String())
	assert.Equal(t, `"ABCDEF"`, object.Attributes()["thumbprint"].String())
	assert.Equal(t, `"Unknown"`, object.Attributes()["health_status"].String())

	_, err := types.ListValue(types.ObjectType{AttrTypes: schemas.PollingTentacleWorkerObjectType()}, elements)
	assert.False(t, err.HasError(), "elements match the declared object type")
}

func TestPollingTentacleWorkerSchemaRejectsANonPollingUri(t *testing.T) {
	uri, ok := schemas.PollingTentacleWorkerSchema{}.GetResourceSchema().Attributes["uri"].(resourceSchema.StringAttribute)
	require.True(t, ok)
	require.NotEmpty(t, uri.Validators)

	validate := func(value string) bool {
		resp := &validator.StringResponse{}
		for _, v := range uri.Validators {
			v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("uri"), ConfigValue: types.StringValue(value)}, resp)
		}
		return !resp.Diagnostics.HasError()
	}

	assert.True(t, validate("poll://abcdefghij0123456789/"))
	assert.True(t, validate("  poll://abc/"), "the server trims before it checks")
	assert.False(t, validate("POLL://ABC/"), "the server's StartsWith(\"poll\") check is case-sensitive")
	assert.False(t, validate("https://listening.test/"))
	assert.False(t, validate(""))
}
