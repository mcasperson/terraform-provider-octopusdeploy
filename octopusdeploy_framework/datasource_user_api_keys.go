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

type userApiKeysDataSource struct {
	*Config
}

var _ datasource.DataSource = &userApiKeysDataSource{}
var _ datasource.DataSourceWithConfigure = &userApiKeysDataSource{}

func NewUserApiKeysDataSource() datasource.DataSource {
	return &userApiKeysDataSource{}
}

func (d *userApiKeysDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.UserApiKeyDataSourceName)
}

func (d *userApiKeysDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.UserApiKeySchema{}.GetDatasourceSchema()
}

func (d *userApiKeysDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *userApiKeysDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.UserApiKeysDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	userID := data.UserID.ValueString()
	purpose := data.Purpose.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.UserApiKeyDataSourceName, struct {
		IDs         []string
		UserID      string
		Purpose     string
		PartialName string
	}{ids, userID, purpose, partialName})

	found, err := listUserApiKeys(d.Client, userID)
	if err != nil {
		resp.Diagnostics.AddError("unable to load user API keys", err.Error())
		return
	}

	matched := filterUserApiKeys(found, ids, purpose, partialName)
	matched = pageUserApiKeys(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.UserApiKeyDataSourceName, len(matched))

	flattenedKeys := []interface{}{}
	for _, key := range matched {
		value, diags := flattenUserApiKeyForDataSource(key)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}

		flattenedKeys = append(flattenedKeys, value)
	}

	data.ID = types.StringValue("User API Keys " + time.Now().UTC().String())
	data.UserApiKeys, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.UserApiKeyObjectType()}, flattenedKeys)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// filterUserApiKeys narrows a result set to the requested ids, exact purpose and
// partial name.
//
// The collection endpoint has no id filter and its only other filter matches any
// part of a purpose, so the exact purpose is applied here; that is what
// distinguishes it from the partial name. Every comparison ignores case because
// that is how Octopus matches purposes.
func filterUserApiKeys(found []*userApiKey, ids []string, purpose string, partialName string) []*userApiKey {
	filtered := make([]*userApiKey, 0, len(found))

	for _, key := range found {
		if len(ids) > 0 && !containsUserApiKeyID(ids, key.ID) {
			continue
		}
		if strings.TrimSpace(purpose) != "" && !strings.EqualFold(key.Purpose, purpose) {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(key.Purpose), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, key)
	}

	return filtered
}

// pageUserApiKeys applies skip and take to a result set that was filtered
// locally, matching the way the server applies them after its own filters.
func pageUserApiKeys(found []*userApiKey, skip int64, take int64) []*userApiKey {
	if skip >= int64(len(found)) {
		return []*userApiKey{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}

// containsUserApiKeyID compares IDs exactly, because Octopus allocates them
// rather than deriving them from what a key is for.
func containsUserApiKeyID(values []string, id string) bool {
	return slices.Contains(values, id)
}
