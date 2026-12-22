package octopusdeploy_framework

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ---- octopusdeploy_ssh_key_git_credentials --------------------------------------

type sshKeyGitCredentialsDataSource struct {
	*Config
}

var _ datasource.DataSource = &sshKeyGitCredentialsDataSource{}
var _ datasource.DataSourceWithConfigure = &sshKeyGitCredentialsDataSource{}

func NewSshKeyGitCredentialsDataSource() datasource.DataSource {
	return &sshKeyGitCredentialsDataSource{}
}

func (d *sshKeyGitCredentialsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.SshKeyGitCredentialDataSourceName)
}

func (d *sshKeyGitCredentialsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.SshKeyGitCredentialSchema{}.GetDatasourceSchema()
}

func (d *sshKeyGitCredentialsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *sshKeyGitCredentialsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.SshKeyGitCredentialsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	filter := sshKeyGitCredentialFilter{
		IDs:         util.GetIds(data.IDs),
		Name:        data.Name.ValueString(),
		PartialName: data.PartialName.ValueString(),
		Skip:        data.Skip.ValueInt64(),
		Take:        data.Take.ValueInt64(),
	}
	spaceID := resolveSshKeyGitCredentialSpaceID(d.Client, data.SpaceID)
	util.DatasourceReading(ctx, schemas.SshKeyGitCredentialDataSourceName, filter)

	found, err := listSshKeyGitCredentials(d.Client, spaceID, filter.serverName())
	if err != nil {
		resp.Diagnostics.AddError("unable to load SSH key Git credentials", err.Error())
		return
	}

	list, diags := flattenSshKeyGitCredentialList(ctx, filter.apply(found), true)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.ID = types.StringValue("SSH Key Git Credentials " + time.Now().UTC().String())
	data.Credentials = list
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// ---- octopusdeploy_platform_hub_ssh_key_git_credentials -------------------------

type platformHubSshKeyGitCredentialsDataSource struct {
	*Config
}

var _ datasource.DataSource = &platformHubSshKeyGitCredentialsDataSource{}
var _ datasource.DataSourceWithConfigure = &platformHubSshKeyGitCredentialsDataSource{}

func NewPlatformHubSshKeyGitCredentialsDataSource() datasource.DataSource {
	return &platformHubSshKeyGitCredentialsDataSource{}
}

func (d *platformHubSshKeyGitCredentialsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubSshKeyGitCredentialDataSourceName)
}

func (d *platformHubSshKeyGitCredentialsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubSshKeyGitCredentialSchema{}.GetDatasourceSchema()
}

func (d *platformHubSshKeyGitCredentialsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *platformHubSshKeyGitCredentialsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.PlatformHubSshKeyGitCredentialsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	filter := sshKeyGitCredentialFilter{
		IDs:         util.GetIds(data.IDs),
		Name:        data.Name.ValueString(),
		PartialName: data.PartialName.ValueString(),
		Skip:        data.Skip.ValueInt64(),
		Take:        data.Take.ValueInt64(),
	}
	util.DatasourceReading(ctx, schemas.PlatformHubSshKeyGitCredentialDataSourceName, filter)

	found, err := listPlatformHubSshKeyGitCredentials(d.Client, filter.serverName())
	if err != nil {
		resp.Diagnostics.AddError("unable to load Platform Hub SSH key Git credentials", err.Error())
		return
	}

	list, diags := flattenSshKeyGitCredentialList(ctx, filter.apply(found), false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.ID = types.StringValue("Platform Hub SSH Key Git Credentials " + time.Now().UTC().String())
	data.Credentials = list
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// ---- shared filtering -----------------------------------------------------------

// sshKeyGitCredentialFilter holds a data source's filters. The collection
// endpoints filter by partial name only and page before the provider can drop
// the username/password credentials, so every filter and the paging are applied
// locally to the full SSH key result.
type sshKeyGitCredentialFilter struct {
	IDs         []string
	Name        string
	PartialName string
	Skip        int64
	Take        int64
}

// serverName is the value handed to the endpoint's partial name filter, which
// narrows the download without changing the result: an exact name is also a
// partial match of itself.
func (f sshKeyGitCredentialFilter) serverName() string {
	if strings.TrimSpace(f.PartialName) != "" {
		return f.PartialName
	}
	return f.Name
}

func (f sshKeyGitCredentialFilter) apply(found []*sshKeyGitCredential) []*sshKeyGitCredential {
	filtered := make([]*sshKeyGitCredential, 0, len(found))
	for _, credential := range found {
		if !credential.isSshKey() {
			continue
		}
		if len(f.IDs) > 0 && !slices.Contains(f.IDs, credential.ID) {
			continue
		}
		if strings.TrimSpace(f.Name) != "" && !strings.EqualFold(credential.Name, f.Name) {
			continue
		}
		if strings.TrimSpace(f.PartialName) != "" && !strings.Contains(strings.ToLower(credential.Name), strings.ToLower(f.PartialName)) {
			continue
		}
		filtered = append(filtered, credential)
	}

	if f.Skip >= int64(len(filtered)) {
		return []*sshKeyGitCredential{}
	}
	if f.Skip > 0 {
		filtered = filtered[f.Skip:]
	}
	if f.Take > 0 && f.Take < int64(len(filtered)) {
		filtered = filtered[:f.Take]
	}
	return filtered
}

func flattenSshKeyGitCredentialList(ctx context.Context, credentials []*sshKeyGitCredential, spaceScoped bool) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	elementType := types.ObjectType{AttrTypes: schemas.SshKeyGitCredentialObjectType(spaceScoped)}

	values := make([]attr.Value, 0, len(credentials))
	for _, credential := range credentials {
		value, valueDiags := flattenSshKeyGitCredentialForDataSource(ctx, credential, spaceScoped)
		diags.Append(valueDiags...)
		values = append(values, value)
	}
	if diags.HasError() {
		return types.ListNull(elementType), diags
	}

	list, listDiags := types.ListValue(elementType, values)
	diags.Append(listDiags...)
	return list, diags
}
