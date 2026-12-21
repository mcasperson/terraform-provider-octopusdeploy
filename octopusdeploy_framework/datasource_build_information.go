package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/url"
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

type buildInformationDataSource struct {
	*Config
}

var _ datasource.DataSource = &buildInformationDataSource{}
var _ datasource.DataSourceWithConfigure = &buildInformationDataSource{}

func NewBuildInformationDataSource() datasource.DataSource {
	return &buildInformationDataSource{}
}

func (d *buildInformationDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.BuildInformationDataSourceName)
}

func (d *buildInformationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.BuildInformationSchema{}.GetDatasourceSchema()
}

func (d *buildInformationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *buildInformationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.BuildInformationDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	packageID := data.PackageID.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.BuildInformationDataSourceName, struct {
		IDs         []string
		PackageID   string
		PartialName string
	}{ids, packageID, partialName})

	spaceID := resolveBuildInformationSpaceID(d.Client, data.SpaceID)

	found, err := listBuildInformations(d.Client, spaceID, packageID, partialName)
	if err != nil {
		resp.Diagnostics.AddError("unable to load build information", err.Error())
		return
	}

	matched := filterBuildInformations(found, ids, packageID, partialName)
	matched = pageBuildInformations(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.BuildInformationDataSourceName, len(matched))

	flattenedRecords := []interface{}{}
	for _, record := range matched {
		value, diags := flattenBuildInformationForDataSource(record, spaceID)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}

		flattenedRecords = append(flattenedRecords, value)
	}

	data.ID = types.StringValue("Build Information " + time.Now().UTC().String())
	data.BuildInformation, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.BuildInformationObjectType()}, flattenedRecords)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// listBuildInformations reads the records of a space. The package ID and partial
// package ID filters are handed to Octopus because it applies them itself, and
// every record a package has is returned, because a record is per version rather
// than per package. The work items are asked for so that the collection answers
// with the same derived properties that reading one record by ID answers with,
// which it does without being asked.
func listBuildInformations(client newclient.Client, spaceID string, packageID string, partialName string) ([]*buildInformation, error) {
	path := fmt.Sprintf("%s?includeWorkItems=true&skip=0&take=%d", buildInformationPath(spaceID), math.MaxInt32)

	if strings.TrimSpace(packageID) != "" {
		path = fmt.Sprintf("%s&packageId=%s", path, url.QueryEscape(strings.TrimSpace(packageID)))
	}
	if strings.TrimSpace(partialName) != "" {
		path = fmt.Sprintf("%s&partialPackageId=%s", path, url.QueryEscape(strings.TrimSpace(partialName)))
	}

	response, err := newclient.Get[resources.Resources[*buildInformation]](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	return response.Items, nil
}

// filterBuildInformations narrows a result set to the requested ids, whole
// package ID and partial package ID.
//
// The collection endpoint has no ids filter, so that filter is applied here, and
// the package ID filter is applied here as well so that the answer holds only
// the records that carry the whole ID that was asked for. Both match the package
// ID the way Octopus does, which is case-insensitively, because a package ID is
// not case sensitive to Octopus.
func filterBuildInformations(found []*buildInformation, ids []string, packageID string, partialName string) []*buildInformation {
	filtered := make([]*buildInformation, 0, len(found))

	for _, record := range found {
		if len(ids) > 0 && !slices.Contains(ids, record.ID) {
			continue
		}
		if strings.TrimSpace(packageID) != "" && !strings.EqualFold(record.PackageID, packageID) {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(record.PackageID), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, record)
	}

	return filtered
}

// pageBuildInformations applies skip and take to a result set that was filtered
// locally, matching the way the server applies them after its own filters.
func pageBuildInformations(found []*buildInformation, skip int64, take int64) []*buildInformation {
	if skip >= int64(len(found)) {
		return []*buildInformation{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}
