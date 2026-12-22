package octopusdeploy_framework

import (
	"context"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type platformHubAzureSubscriptionAccountsDataSource struct {
	*Config
}

var _ datasource.DataSource = &platformHubAzureSubscriptionAccountsDataSource{}
var _ datasource.DataSourceWithConfigure = &platformHubAzureSubscriptionAccountsDataSource{}

func NewPlatformHubAzureSubscriptionAccountsDataSource() datasource.DataSource {
	return &platformHubAzureSubscriptionAccountsDataSource{}
}

func (d *platformHubAzureSubscriptionAccountsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubAzureSubscriptionAccountDataSourceName)
}

func (d *platformHubAzureSubscriptionAccountsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubAzureSubscriptionAccountSchema{}.GetDatasourceSchema()
}

func (d *platformHubAzureSubscriptionAccountsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read lists every Platform Hub Azure Subscription account and filters them locally: the Platform Hub
// accounts endpoint has no ids filter and matches its name filter without
// regard to case. Octopus never returns account secrets, and the data source
// exposes none.
func (d *platformHubAzureSubscriptionAccountsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.PlatformHubAzureSubscriptionAccountsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.PlatformHubAzureSubscriptionAccountDataSourceName, struct {
		IDs         []string
		Name        string
		PartialName string
	}{ids, name, partialName})

	found, err := listPlatformHubAzureSubscriptionAccounts(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load Platform Hub Azure Subscription accounts", err.Error())
		return
	}

	matched := filterPlatformHubAzureSubscriptionAccounts(found, ids, name, partialName)
	matched = pagePlatformHubAccounts(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.PlatformHubAzureSubscriptionAccountDataSourceName, len(matched))

	flattened := []interface{}{}
	for _, account := range matched {
		value, diags := flattenPlatformHubAzureSubscriptionAccountForDataSource(account)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		flattened = append(flattened, value)
	}

	data.ID = types.StringValue("Platform Hub Azure Subscription accounts " + time.Now().UTC().String())
	accounts, diags := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.PlatformHubAzureSubscriptionAccountObjectType()}, flattened)
	resp.Diagnostics.Append(diags...)
	data.Accounts = accounts
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
