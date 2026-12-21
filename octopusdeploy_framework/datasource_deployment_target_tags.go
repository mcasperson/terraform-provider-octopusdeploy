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

type deploymentTargetTagsDataSource struct {
	*Config
}

var _ datasource.DataSource = &deploymentTargetTagsDataSource{}
var _ datasource.DataSourceWithConfigure = &deploymentTargetTagsDataSource{}

func NewDeploymentTargetTagsDataSource() datasource.DataSource {
	return &deploymentTargetTagsDataSource{}
}

func (d *deploymentTargetTagsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.DeploymentTargetTagDataSourceName)
}

func (d *deploymentTargetTagsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.DeploymentTargetTagSchema{}.GetDatasourceSchema()
}

func (d *deploymentTargetTagsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *deploymentTargetTagsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.DeploymentTargetTagsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	machineIDs := util.GetIds(data.MachineIDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.DeploymentTargetTagDataSourceName, struct {
		IDs         []string
		MachineIDs  []string
		Name        string
		PartialName string
	}{ids, machineIDs, name, partialName})

	spaceID := resolveDeploymentTargetTagSpaceID(d.Client, data.SpaceID)

	found, err := listDeploymentTargetTags(d.Client, spaceID, machineIDs)
	if err != nil {
		resp.Diagnostics.AddError("unable to load deployment target tags", err.Error())
		return
	}

	matched := filterDeploymentTargetTags(found, ids, name, partialName)
	matched = pageDeploymentTargetTags(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.DeploymentTargetTagDataSourceName, len(matched))

	flattenedTags := []interface{}{}
	for _, tag := range matched {
		value, diags := flattenDeploymentTargetTagForDataSource(tag)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}

		flattenedTags = append(flattenedTags, value)
	}

	data.ID = types.StringValue("Deployment Target Tags " + time.Now().UTC().String())
	data.DeploymentTargetTags, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.DeploymentTargetTagObjectType()}, flattenedTags)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// filterDeploymentTargetTags narrows a result set to the requested ids, exact
// name and partial name.
//
// The collection endpoint has neither a name nor a partial name filter, so both
// are applied here; the name filter matches the whole tag, which is what
// distinguishes it from the partial name. A tag is also its document ID, so the
// id filter is applied to the tag, and every comparison ignores case because
// that is how Octopus stores tags.
func filterDeploymentTargetTags(found []*deploymentTargetTag, ids []string, name string, partialName string) []*deploymentTargetTag {
	filtered := make([]*deploymentTargetTag, 0, len(found))

	for _, tag := range found {
		if len(ids) > 0 && !containsDeploymentTargetTag(ids, tag.Tag) {
			continue
		}
		if strings.TrimSpace(name) != "" && !strings.EqualFold(tag.Tag, name) {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(tag.Tag), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, tag)
	}

	return filtered
}

// containsDeploymentTargetTag compares tags case-insensitively, as Octopus does.
func containsDeploymentTargetTag(values []string, tag string) bool {
	return slices.ContainsFunc(values, func(value string) bool {
		return strings.EqualFold(value, tag)
	})
}

// pageDeploymentTargetTags applies skip and take to a result set that was
// filtered locally, matching the way the server applies them after its own
// filters.
func pageDeploymentTargetTags(found []*deploymentTargetTag, skip int64, take int64) []*deploymentTargetTag {
	if skip >= int64(len(found)) {
		return []*deploymentTargetTag{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}
