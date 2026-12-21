package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type platformHubCertificatesDataSource struct {
	*Config
}

var _ datasource.DataSource = &platformHubCertificatesDataSource{}
var _ datasource.DataSourceWithConfigure = &platformHubCertificatesDataSource{}

func NewPlatformHubCertificatesDataSource() datasource.DataSource {
	return &platformHubCertificatesDataSource{}
}

func (d *platformHubCertificatesDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubCertificateDataSourceName)
}

func (d *platformHubCertificatesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubCertificateSchema{}.GetDatasourceSchema()
}

func (d *platformHubCertificatesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *platformHubCertificatesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.PlatformHubCertificatesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	archived := data.Archived
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.PlatformHubCertificateDataSourceName, struct {
		IDs         []string
		Archived    types.Bool
		Name        string
		PartialName string
	}{ids, archived, name, partialName})

	found, err := listPlatformHubCertificates(d.Client, archived)
	if err != nil {
		resp.Diagnostics.AddError("unable to load Platform Hub certificates", err.Error())
		return
	}

	matched := filterPlatformHubCertificates(found, ids, name, partialName)
	matched = pagePlatformHubCertificates(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.PlatformHubCertificateDataSourceName, len(matched))

	flattenedCertificates := []interface{}{}
	for _, certificate := range matched {
		value, diags := flattenPlatformHubCertificateForDataSource(certificate)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}

		flattenedCertificates = append(flattenedCertificates, value)
	}

	data.ID = types.StringValue("Platform Hub Certificates " + time.Now().UTC().String())
	data.PlatformHubCertificates, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.PlatformHubCertificateObjectType()}, flattenedCertificates)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// listPlatformHubCertificates reads the certificates of the instance.
//
// More than a page is asked for because the endpoint has no exact name filter:
// its partial name matches any part of a name, of the subject or of a
// thumbprint, and its ids filter takes a comma delimited list rather than the
// list the data source is given. The whole result set is read so that the
// filters can be applied uniformly:
//
//	curl -s -H "X-Octopus-ApiKey: $OCTOPUS_API_KEY" \
//	  "$OCTOPUS_URL/api/platformhub/certificates?take=2147483647" | jq -c '{TotalResults, names: [.Items[].Name]}'
//
//	curl -s -H "X-Octopus-ApiKey: $OCTOPUS_API_KEY" \
//	  "$OCTOPUS_URL/api/platformhub/certificates?name=$NAME" | jq -c '{TotalResults, names: [.Items[].Name]}'
//
// Only archived certificates are read when the data source asks for them,
// because Octopus reports the certificates that are not archived unless the
// archived filter says otherwise.
func listPlatformHubCertificates(client newclient.Client, archived types.Bool) ([]*platformHubCertificate, error) {
	path := fmt.Sprintf("%s?skip=0&take=%d", platformHubCertificatesPath(), math.MaxInt32)
	if !archived.IsNull() && !archived.IsUnknown() {
		path = fmt.Sprintf("%s&archived=%s", path, strconv.FormatBool(archived.ValueBool()))
	}

	response, err := newclient.Get[resources.Resources[*platformHubCertificate]](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	return response.Items, nil
}

// filterPlatformHubCertificates narrows a result set to the requested ids, exact
// name and partial name.
//
// The name filter is an exact match, which is what distinguishes it from the
// case-insensitive partial name match the endpoint answers with, where a partial
// name also reaches the subject and the thumbprint of a certificate.
func filterPlatformHubCertificates(found []*platformHubCertificate, ids []string, name string, partialName string) []*platformHubCertificate {
	filtered := make([]*platformHubCertificate, 0, len(found))

	for _, certificate := range found {
		if len(ids) > 0 && !slices.Contains(ids, certificate.ID) {
			continue
		}
		if strings.TrimSpace(name) != "" && certificate.Name != name {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(certificate.Name), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, certificate)
	}

	return filtered
}

// pagePlatformHubCertificates applies skip and take to a result set that was
// filtered locally, matching the way the server applies them after its own
// filters.
func pagePlatformHubCertificates(found []*platformHubCertificate, skip int64, take int64) []*platformHubCertificate {
	if skip >= int64(len(found)) {
		return []*platformHubCertificate{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}
