package octopusdeploy_framework

import (
	"context"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type platformHubGcpOpenIDConnectAccountsDataSource struct {
	*Config
}

var _ datasource.DataSource = &platformHubGcpOpenIDConnectAccountsDataSource{}
var _ datasource.DataSourceWithConfigure = &platformHubGcpOpenIDConnectAccountsDataSource{}

func NewPlatformHubGcpOpenIDConnectAccountsDataSource() datasource.DataSource {
	return &platformHubGcpOpenIDConnectAccountsDataSource{}
}

func (d *platformHubGcpOpenIDConnectAccountsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubGcpOpenIDConnectAccountDataSourceName)
}

func (d *platformHubGcpOpenIDConnectAccountsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubGcpOpenIDConnectAccountSchema{}.GetDatasourceSchema()
}

func (d *platformHubGcpOpenIDConnectAccountsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

// Read lists every Platform Hub GCP OpenID Connect account and filters them locally: the Platform Hub
// accounts endpoint has no ids filter and matches its name filter without
// regard to case. Octopus never returns account secrets, and the data source
// exposes none.
func (d *platformHubGcpOpenIDConnectAccountsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.PlatformHubGcpOpenIDConnectAccountsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.PlatformHubGcpOpenIDConnectAccountDataSourceName, struct {
		IDs         []string
		Name        string
		PartialName string
	}{ids, name, partialName})

	found, err := listPlatformHubGcpOpenIDConnectAccounts(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load Platform Hub GCP OpenID Connect accounts", err.Error())
		return
	}

	matched := filterPlatformHubGcpOpenIDConnectAccounts(found, ids, name, partialName)
	matched = pagePlatformHubAccounts(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.PlatformHubGcpOpenIDConnectAccountDataSourceName, len(matched))

	flattened := []interface{}{}
	for _, account := range matched {
		value, diags := flattenPlatformHubGcpOpenIDConnectAccountForDataSource(account)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		flattened = append(flattened, value)
	}

	data.ID = types.StringValue("Platform Hub GCP OpenID Connect accounts " + time.Now().UTC().String())
	accounts, diags := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.PlatformHubGcpOpenIDConnectAccountObjectType()}, flattened)
	resp.Diagnostics.Append(diags...)
	data.Accounts = accounts
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
