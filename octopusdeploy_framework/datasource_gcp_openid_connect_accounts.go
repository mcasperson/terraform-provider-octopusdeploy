package octopusdeploy_framework

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type gcpOpenIDConnectAccountsDataSource struct {
	*Config
}

var _ datasource.DataSource = &gcpOpenIDConnectAccountsDataSource{}
var _ datasource.DataSourceWithConfigure = &gcpOpenIDConnectAccountsDataSource{}

func NewGcpOpenIDConnectAccountsDataSource() datasource.DataSource {
	return &gcpOpenIDConnectAccountsDataSource{}
}

func (d *gcpOpenIDConnectAccountsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.GcpOpenIDConnectAccountDataSourceName)
}

func (d *gcpOpenIDConnectAccountsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.GcpOpenIDConnectAccountSchema{}.GetDatasourceSchema()
}

func (d *gcpOpenIDConnectAccountsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *gcpOpenIDConnectAccountsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.GcpOpenIDConnectAccountsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.GcpOpenIDConnectAccountDataSourceName, struct {
		IDs         []string
		Name        string
		PartialName string
	}{ids, name, partialName})

	spaceID := resolveGcpOpenIDConnectAccountSpaceID(d.Client, data.SpaceID)

	found, err := listGcpOpenIDConnectAccounts(d.Client, spaceID)
	if err != nil {
		resp.Diagnostics.AddError("unable to load GCP OpenID Connect accounts", err.Error())
		return
	}

	matched := filterGcpOpenIDConnectAccounts(found, ids, name, partialName)
	matched = pageGcpOpenIDConnectAccounts(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.GcpOpenIDConnectAccountDataSourceName, len(matched))

	flattenedAccounts := []interface{}{}
	for _, account := range matched {
		value, diags := flattenGcpOpenIDConnectAccountForDataSource(account)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}

		flattenedAccounts = append(flattenedAccounts, value)
	}

	data.ID = types.StringValue("GCP OpenID Connect Accounts " + time.Now().UTC().String())
	data.GcpOpenIDConnectAccounts, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.GcpOpenIDConnectAccountObjectType()}, flattenedAccounts)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// filterGcpOpenIDConnectAccounts narrows a result set to the requested ids, exact
// name and partial name.
//
// The name filter matches the whole name exactly as Octopus stores it, which is
// what distinguishes it from the case-insensitive partial name. The endpoint
// answers with every account when it is given an ids filter, and its own name
// filter ignores case, so all three are applied here.
func filterGcpOpenIDConnectAccounts(found []*gcpOpenIDConnectAccount, ids []string, name string, partialName string) []*gcpOpenIDConnectAccount {
	filtered := make([]*gcpOpenIDConnectAccount, 0, len(found))

	for _, account := range found {
		if len(ids) > 0 && !slices.Contains(ids, account.ID) {
			continue
		}
		if strings.TrimSpace(name) != "" && account.Name != name {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(account.Name), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, account)
	}

	return filtered
}

// pageGcpOpenIDConnectAccounts applies skip and take to a result set that was
// filtered locally, matching the way the server applies them after its own
// filters.
func pageGcpOpenIDConnectAccounts(found []*gcpOpenIDConnectAccount, skip int64, take int64) []*gcpOpenIDConnectAccount {
	if skip >= int64(len(found)) {
		return []*gcpOpenIDConnectAccount{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}
