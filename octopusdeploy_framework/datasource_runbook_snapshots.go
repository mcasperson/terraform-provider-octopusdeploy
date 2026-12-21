package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type runbookSnapshotsDataSource struct {
	*Config
}

var _ datasource.DataSource = &runbookSnapshotsDataSource{}
var _ datasource.DataSourceWithConfigure = &runbookSnapshotsDataSource{}

func NewRunbookSnapshotsDataSource() datasource.DataSource {
	return &runbookSnapshotsDataSource{}
}

func (d *runbookSnapshotsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.RunbookSnapshotDataSourceName)
}

func (d *runbookSnapshotsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.RunbookSnapshotSchema{}.GetDatasourceSchema()
}

func (d *runbookSnapshotsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *runbookSnapshotsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.RunbookSnapshotsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.RunbookSnapshotDataSourceName, struct {
		IDs         []string
		Name        string
		PartialName string
		ProjectID   string
		RunbookID   string
	}{ids, name, partialName, data.ProjectID.ValueString(), data.RunbookID.ValueString()})

	spaceID := resolveRunbookSnapshotSpaceID(d.Client, data.SpaceID)

	found, err := listRunbookSnapshots(d.Client, spaceID, data.ProjectID.ValueString(), data.RunbookID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to load runbook snapshots", err.Error())
		return
	}

	matched := filterRunbookSnapshots(found, ids, name, partialName)
	matched = pageRunbookSnapshots(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.RunbookSnapshotDataSourceName, len(matched))

	flattenedSnapshots := []interface{}{}
	for _, snapshot := range matched {
		value, diags := flattenRunbookSnapshotForDataSource(snapshot)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}

		flattenedSnapshots = append(flattenedSnapshots, value)
	}

	data.ID = types.StringValue("Runbook Snapshots " + time.Now().UTC().String())
	data.RunbookSnapshots, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.RunbookSnapshotObjectType()}, flattenedSnapshots)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// listRunbookSnapshots reads the snapshots of a space, of one project, or of one
// runbook, whichever of the three collection endpoints the filters ask for.
//
// Every one of them is asked for more than a page because none of them filters
// the way the data source needs to: the space wide endpoint is templated
// {?skip,take} and ignores the ids and name it is advertised as accepting, while
// the project and runbook scoped endpoints accept a name but match it as a
// substring. The whole result set is read so that the filters can be applied
// uniformly:
//
//	curl -s -H "X-Octopus-ApiKey: $OCTOPUS_API_KEY" \
//	  "$OCTOPUS_URL/api/$SPACE_ID/runbookSnapshots?take=2147483647" | jq -c '{TotalResults, ids: [.Items[].Id]}'
//
//	curl -s -H "X-Octopus-ApiKey: $OCTOPUS_API_KEY" \
//	  "$OCTOPUS_URL/api/$SPACE_ID/runbookSnapshots?ids=$RUNBOOK_SNAPSHOT_ID" \
//	  | jq -c '{TotalResults, ids: [.Items[].Id]}'
func listRunbookSnapshots(client newclient.Client, spaceID string, projectID string, runbookID string) ([]*runbookSnapshot, error) {
	path := runbookSnapshotsPath(spaceID)
	switch {
	case runbookID != "":
		path = fmt.Sprintf("/api/%s/runbooks/%s/runbookSnapshots", spaceID, runbookID)
	case projectID != "":
		path = fmt.Sprintf("/api/%s/projects/%s/runbookSnapshots", spaceID, projectID)
	}

	path = fmt.Sprintf("%s?skip=0&take=%d", path, math.MaxInt32)

	response, err := newclient.Get[resources.Resources[*runbookSnapshot]](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	return response.Items, nil
}

// filterRunbookSnapshots narrows a result set to the requested ids, exact name
// and partial name.
//
// The name filter is an exact match, which is what distinguishes it from the
// case-insensitive partial name match.
func filterRunbookSnapshots(found []*runbookSnapshot, ids []string, name string, partialName string) []*runbookSnapshot {
	filtered := make([]*runbookSnapshot, 0, len(found))

	for _, snapshot := range found {
		if len(ids) > 0 && !slices.Contains(ids, snapshot.ID) {
			continue
		}
		if strings.TrimSpace(name) != "" && snapshot.Name != name {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(snapshot.Name), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, snapshot)
	}

	return filtered
}

// pageRunbookSnapshots applies skip and take to a result set that was filtered
// locally, matching the way the server applies them after its own filters.
func pageRunbookSnapshots(found []*runbookSnapshot, skip int64, take int64) []*runbookSnapshot {
	if skip >= int64(len(found)) {
		return []*runbookSnapshot{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}
