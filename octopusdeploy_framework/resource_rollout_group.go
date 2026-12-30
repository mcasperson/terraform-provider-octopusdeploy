package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type rolloutGroupResource struct {
	*Config
}

var _ resource.Resource = &rolloutGroupResource{}
var _ resource.ResourceWithImportState = &rolloutGroupResource{}

func NewRolloutGroupResource() resource.Resource {
	return &rolloutGroupResource{}
}

func (r *rolloutGroupResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.RolloutGroupResourceName)
}

func (r *rolloutGroupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.RolloutGroupSchema{}.GetResourceSchema()
}

func (r *rolloutGroupResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState takes the project and the rollout group, separated by a colon,
// because every rollout group endpoint is scoped to a project; the group ID
// alone cannot be resolved.
func (r *rolloutGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	projectID, groupID, ok := parseRolloutGroupImportID(req.ID)
	if !ok {
		resp.Diagnostics.AddError(
			"Incorrect Import Identifier",
			fmt.Sprintf("Expected import identifier with format: ProjectId:RolloutGroupId (e.g. Projects-123:RolloutGroups-1), with neither part empty. Got: %q", req.ID),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), projectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), groupID)...)
}

// parseRolloutGroupImportID splits the ProjectId:RolloutGroupId import
// identifier. An empty part would only fail later, when the read asks Octopus
// for a group of a project that does not exist.
func parseRolloutGroupImportID(id string) (string, string, bool) {
	identifiers := strings.Split(id, ":")

	if len(identifiers) != 2 || identifiers[0] == "" || identifiers[1] == "" {
		return "", "", false
	}

	return identifiers[0], identifiers[1], true
}

func (r *rolloutGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.RolloutGroupResourceDescription)

	var plan schemas.RolloutGroupResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveRolloutGroupSpaceID(r.Client, plan.SpaceID)

	group, err := createRolloutGroup(r.Client, spaceID, plan.ProjectID.ValueString(), plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to create rollout group", err.Error())
		return
	}

	var state schemas.RolloutGroupResourceModel
	flattenRolloutGroup(group, &state)
	preserveRolloutGroupIdentity(&state, plan.ProjectID, plan.SpaceID)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *rolloutGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.RolloutGroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	group, err := getRolloutGroup(r.Client, resolveRolloutGroupSpaceID(r.Client, state.SpaceID), state.ProjectID.ValueString(), state.GetID())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.RolloutGroupResourceDescription); err != nil {
			resp.Diagnostics.AddError("unable to load rollout group", err.Error())
		}
		return
	}

	var refreshed schemas.RolloutGroupResourceModel
	flattenRolloutGroup(group, &refreshed)
	preserveRolloutGroupIdentity(&refreshed, state.ProjectID, state.SpaceID)

	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *rolloutGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.RolloutGroupResourceDescription)

	var plan schemas.RolloutGroupResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state schemas.RolloutGroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The modify endpoint carries a name and nothing else, so it renames the
	// group; which feature flags are assigned to it is decided by the flags.
	group, err := modifyRolloutGroup(r.Client, resolveRolloutGroupSpaceID(r.Client, plan.SpaceID), plan.ProjectID.ValueString(), state.GetID(), plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to update rollout group", err.Error())
		return
	}

	var updated schemas.RolloutGroupResourceModel
	flattenRolloutGroup(group, &updated)
	preserveRolloutGroupIdentity(&updated, plan.ProjectID, plan.SpaceID)

	resp.Diagnostics.Append(resp.State.Set(ctx, &updated)...)
}

func (r *rolloutGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.RolloutGroupResourceDescription)

	var state schemas.RolloutGroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deleteRolloutGroup(r.Client, resolveRolloutGroupSpaceID(r.Client, state.SpaceID), state.ProjectID.ValueString(), state.GetID()); err != nil {
		resp.Diagnostics.AddError("unable to delete rollout group", err.Error())
	}
}

// rolloutGroupFeatureUsage is one feature toggle that is assigned to a rollout
// group, as the FeatureToggleUsages property of the group reports it.
type rolloutGroupFeatureUsage struct {
	ID   string `json:"Id"`
	Name string `json:"Name"`
}

// rolloutGroup is the RolloutGroupResource returned by the rollout group
// endpoints.
type rolloutGroup struct {
	ID                  string                     `json:"Id"`
	SpaceID             string                     `json:"SpaceId"`
	ProjectID           string                     `json:"ProjectId"`
	Name                string                     `json:"Name"`
	FeatureToggleUsages []rolloutGroupFeatureUsage `json:"FeatureToggleUsages"`
}

// rolloutGroupRequest is the body accepted by the create and modify endpoints.
// The space and the project are taken from the URL, and the feature flags that
// use the group are decided by the flags themselves, so the name is the only
// property either endpoint reads.
type rolloutGroupRequest struct {
	Name string `json:"Name"`
}

// resolveRolloutGroupSpaceID falls back to the space the provider client is
// bound to, which Octopus resolves to the default space when the provider has
// no space configured.
func resolveRolloutGroupSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

func rolloutGroupsPath(spaceID string, projectID string) string {
	return fmt.Sprintf("/api/%s/projects/%s/featuretoggles/rollout-groups", spaceID, projectID)
}

func rolloutGroupPath(spaceID string, projectID string, id string) string {
	return fmt.Sprintf("%s/%s", rolloutGroupsPath(spaceID, projectID), id)
}

func createRolloutGroup(client newclient.Client, spaceID string, projectID string, name string) (*rolloutGroup, error) {
	return newclient.Post[rolloutGroup](client.HttpSession(), rolloutGroupsPath(spaceID, projectID), &rolloutGroupRequest{Name: name})
}

func getRolloutGroup(client newclient.Client, spaceID string, projectID string, id string) (*rolloutGroup, error) {
	return newclient.Get[rolloutGroup](client.HttpSession(), rolloutGroupPath(spaceID, projectID, id))
}

func modifyRolloutGroup(client newclient.Client, spaceID string, projectID string, id string, name string) (*rolloutGroup, error) {
	return newclient.Put[rolloutGroup](client.HttpSession(), rolloutGroupPath(spaceID, projectID, id), &rolloutGroupRequest{Name: name})
}

func deleteRolloutGroup(client newclient.Client, spaceID string, projectID string, id string) error {
	return newclient.Delete(client.HttpSession(), rolloutGroupPath(spaceID, projectID, id))
}

// listRolloutGroups reads the groups of a project. The collection endpoint
// accepts skip, take and partialName only - it has no ids filter and no exact
// name filter - so callers that filter by anything else read every group and
// narrow the result themselves.
func listRolloutGroups(client newclient.Client, spaceID string, projectID string, partialName string) ([]*rolloutGroup, error) {
	path := fmt.Sprintf("%s?skip=0&take=%d", rolloutGroupsPath(spaceID, projectID), math.MaxInt32)
	if strings.TrimSpace(partialName) != "" {
		path = fmt.Sprintf("%s&partialName=%s", path, url.QueryEscape(strings.TrimSpace(partialName)))
	}

	response, err := newclient.Get[resources.Resources[*rolloutGroup]](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	return response.Items, nil
}

// flattenRolloutGroupFeatureFlags reports the feature flags that use a rollout
// group. An unused group answers with an empty list, which is stored as an
// empty rather than a null list so that a group that gains a flag reads as a
// change in the number of elements.
func flattenRolloutGroupFeatureFlags(usages []rolloutGroupFeatureUsage) types.List {
	flags := make([]attr.Value, 0, len(usages))

	for _, usage := range usages {
		flags = append(flags, util.ObjectValue(schemas.RolloutGroupFeatureFlagObjectType(), map[string]attr.Value{
			"id":   types.StringValue(usage.ID),
			"name": types.StringValue(usage.Name),
		}))
	}

	return types.ListValueMust(types.ObjectType{AttrTypes: schemas.RolloutGroupFeatureFlagObjectType()}, flags)
}

// preserveRolloutGroupIdentity keeps the configured spelling of the project
// and space identifiers. Octopus resolves them ignoring case and answers the
// canonical spelling, so writing the answer into state would make every
// later plan replace the group when the configuration names another case.
func preserveRolloutGroupIdentity(model *schemas.RolloutGroupResourceModel, projectID types.String, spaceID types.String) {
	if !projectID.IsNull() && !projectID.IsUnknown() && projectID.ValueString() != "" {
		model.ProjectID = projectID
	}
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		model.SpaceID = spaceID
	}
}

func flattenRolloutGroup(group *rolloutGroup, model *schemas.RolloutGroupResourceModel) {
	model.ID = types.StringValue(group.ID)
	model.Name = types.StringValue(group.Name)
	model.ProjectID = types.StringValue(group.ProjectID)
	model.SpaceID = types.StringValue(group.SpaceID)
	model.FeatureFlags = flattenRolloutGroupFeatureFlags(group.FeatureToggleUsages)
}

func flattenRolloutGroupForDataSource(group *rolloutGroup) (attr.Value, diag.Diagnostics) {
	value, diags := types.ObjectValue(schemas.RolloutGroupObjectType(), map[string]attr.Value{
		"id":            types.StringValue(group.ID),
		"space_id":      types.StringValue(group.SpaceID),
		"project_id":    types.StringValue(group.ProjectID),
		"name":          types.StringValue(group.Name),
		"feature_flags": flattenRolloutGroupFeatureFlags(group.FeatureToggleUsages),
	})

	return value, diags
}
