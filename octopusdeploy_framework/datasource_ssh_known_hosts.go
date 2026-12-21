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

type sshKnownHostsDataSource struct {
	*Config
}

var _ datasource.DataSource = &sshKnownHostsDataSource{}
var _ datasource.DataSourceWithConfigure = &sshKnownHostsDataSource{}

func NewSSHKnownHostsDataSource() datasource.DataSource {
	return &sshKnownHostsDataSource{}
}

func (d *sshKnownHostsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.SSHKnownHostDataSourceName)
}

func (d *sshKnownHostsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.SSHKnownHostSchema{}.GetDatasourceSchema()
}

func (d *sshKnownHostsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *sshKnownHostsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.SSHKnownHostsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	host := data.Host.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.SSHKnownHostDataSourceName, struct {
		IDs         []string
		Host        string
		PartialName string
	}{ids, host, partialName})

	found, err := listSshKnownHosts(d.Client)
	if err != nil {
		resp.Diagnostics.AddError("unable to load SSH known hosts", err.Error())
		return
	}

	matched := filterSshKnownHosts(found, ids, host, partialName)
	matched = pageSshKnownHosts(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.SSHKnownHostDataSourceName, len(matched))

	flattenedKnownHosts := []interface{}{}
	for _, knownHost := range matched {
		value, diags := flattenSSHKnownHostForDataSource(knownHost)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}

		flattenedKnownHosts = append(flattenedKnownHosts, value)
	}

	data.ID = types.StringValue("SSH Known Hosts " + time.Now().UTC().String())
	data.SSHKnownHosts, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.SSHKnownHostObjectType()}, flattenedKnownHosts)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// filterSshKnownHosts narrows a result set to the requested ids, exact host and
// partial name.
//
// The collection endpoint has no id filter and its only other filter matches
// any part of a host, so the exact host is applied here; that is what
// distinguishes it from the partial name. Every comparison ignores case because
// that is how Octopus matches hosts.
func filterSshKnownHosts(found []*sshKnownHost, ids []string, host string, partialName string) []*sshKnownHost {
	filtered := make([]*sshKnownHost, 0, len(found))

	for _, knownHost := range found {
		if len(ids) > 0 && !containsSshKnownHostID(ids, knownHost.ID) {
			continue
		}
		if strings.TrimSpace(host) != "" && !strings.EqualFold(knownHost.Host, host) {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(knownHost.Host), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, knownHost)
	}

	return filtered
}

// pageSshKnownHosts applies skip and take to a result set that was filtered
// locally, matching the way the server applies them after its own filters.
func pageSshKnownHosts(found []*sshKnownHost, skip int64, take int64) []*sshKnownHost {
	if skip >= int64(len(found)) {
		return []*sshKnownHost{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}

// containsSshKnownHostID compares IDs exactly, because Octopus allocates them
// rather than deriving them from the contents of a known host.
func containsSshKnownHostID(values []string, id string) bool {
	return slices.Contains(values, id)
}
