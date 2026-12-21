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

type approvalRulesDataSource struct {
	*Config
}

var _ datasource.DataSource = &approvalRulesDataSource{}
var _ datasource.DataSourceWithConfigure = &approvalRulesDataSource{}

func NewApprovalRulesDataSource() datasource.DataSource {
	return &approvalRulesDataSource{}
}

func (d *approvalRulesDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.ApprovalRuleDataSourceName)
}

func (d *approvalRulesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schemas.ApprovalRuleSchema{}.GetDatasourceSchema()
}

func (d *approvalRulesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.Config = DataSourceConfiguration(req, resp)
}

func (d *approvalRulesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data schemas.ApprovalRulesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids := util.GetIds(data.IDs)
	name := data.Name.ValueString()
	partialName := data.PartialName.ValueString()

	util.DatasourceReading(ctx, schemas.ApprovalRuleDataSourceName, struct {
		IDs         []string
		Name        string
		PartialName string
	}{ids, name, partialName})

	spaceID := resolveApprovalRuleSpaceID(d.Client, data.SpaceID)

	found, err := listApprovalRules(d.Client, spaceID)
	if err != nil {
		resp.Diagnostics.AddError("unable to load approval rules", err.Error())
		return
	}

	matched := filterApprovalRules(found, ids, name, partialName)
	matched = pageApprovalRules(matched, data.Skip.ValueInt64(), data.Take.ValueInt64())

	util.DatasourceResultCount(ctx, schemas.ApprovalRuleDataSourceName, len(matched))

	flattenedRules := []interface{}{}
	for _, rule := range matched {
		value, diags := flattenApprovalRuleForDataSource(rule)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}

		flattenedRules = append(flattenedRules, value)
	}

	data.ID = types.StringValue("Approval Rules " + time.Now().UTC().String())
	data.ApprovalRules, _ = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: schemas.ApprovalRuleObjectType()}, flattenedRules)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// filterApprovalRules narrows a result set to the requested ids, exact name and
// partial name.
//
// The collection endpoint is templated {?skip,take,partialName}: it has no ids
// filter and no exact name filter, so every filter except the partial name is
// applied here. The name filter is an exact match, which is what distinguishes
// it from the case-insensitive partial name match.
func filterApprovalRules(found []*approvalRule, ids []string, name string, partialName string) []*approvalRule {
	filtered := make([]*approvalRule, 0, len(found))

	for _, rule := range found {
		if len(ids) > 0 && !slices.Contains(ids, rule.ID) {
			continue
		}
		if strings.TrimSpace(name) != "" && rule.Name != name {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(rule.Name), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, rule)
	}

	return filtered
}

// pageApprovalRules applies skip and take to a result set that was filtered
// locally, matching the way the server applies them after its own filters.
func pageApprovalRules(found []*approvalRule, skip int64, take int64) []*approvalRule {
	if skip >= int64(len(found)) {
		return []*approvalRule{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}
