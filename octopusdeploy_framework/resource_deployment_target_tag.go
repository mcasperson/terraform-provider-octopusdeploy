package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type deploymentTargetTagResource struct {
	*Config
}

var _ resource.Resource = &deploymentTargetTagResource{}
var _ resource.ResourceWithImportState = &deploymentTargetTagResource{}

func NewDeploymentTargetTagResource() resource.Resource {
	return &deploymentTargetTagResource{}
}

func (r *deploymentTargetTagResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.DeploymentTargetTagResourceName)
}

func (r *deploymentTargetTagResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.DeploymentTargetTagSchema{}.GetResourceSchema()
}

func (r *deploymentTargetTagResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *deploymentTargetTagResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *deploymentTargetTagResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.DeploymentTargetTagResourceDescription)

	var plan schemas.DeploymentTargetTagResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveDeploymentTargetTagSpaceID(r.Client, plan.SpaceID)

	// Octopus registers tags case-insensitively and answers a duplicate with the
	// raw SQL primary key violation, which is not actionable. The tag is looked
	// up first so that the author is told which tag is in the way; tags are
	// commonly registered by deployment targets before Terraform gets to them.
	existing, err := getDeploymentTargetTag(r.Client, spaceID, plan.Tag.ValueString())
	if err != nil {
		if apiError, ok := err.(*core.APIError); !ok || apiError.StatusCode != http.StatusNotFound {
			resp.Diagnostics.AddError("unable to create deployment target tag", err.Error())
			return
		}
	} else {
		resp.Diagnostics.AddError("unable to create deployment target tag", fmt.Sprintf("the tag '%s' already exists in space %s; import the existing tag instead of creating it", existing.Tag, existing.SpaceID))
		return
	}

	tag, err := createDeploymentTargetTag(r.Client, spaceID, plan.Tag.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to create deployment target tag", err.Error())
		return
	}

	var state schemas.DeploymentTargetTagResourceModel
	flattenDeploymentTargetTag(tag, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *deploymentTargetTagResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.DeploymentTargetTagResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tag, err := getDeploymentTargetTag(r.Client, resolveDeploymentTargetTagSpaceID(r.Client, state.SpaceID), state.GetID())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.DeploymentTargetTagResourceDescription); err != nil {
			resp.Diagnostics.AddError("unable to load deployment target tag", err.Error())
		}
		return
	}

	var refreshed schemas.DeploymentTargetTagResourceModel
	flattenDeploymentTargetTag(tag, &refreshed)

	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *deploymentTargetTagResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// A tag carries nothing but its own value and its space, both of which
	// require replacement, so Octopus exposes no modify endpoint for it.
	resp.Diagnostics.AddError(
		"update not supported",
		"a deployment target tag cannot be updated; every change to its tag or space replaces it",
	)
}

func (r *deploymentTargetTagResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.DeploymentTargetTagResourceDescription)

	var state schemas.DeploymentTargetTagResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deleteDeploymentTargetTag(r.Client, resolveDeploymentTargetTagSpaceID(r.Client, state.SpaceID), state.GetID()); err != nil {
		resp.Diagnostics.AddError("unable to delete deployment target tag", err.Error())
	}
}

// deploymentTargetTag is the DeploymentTargetTagResource returned by the
// deployment target tag endpoints. The tag is the document ID, so there is no
// separate identifier.
type deploymentTargetTag struct {
	Tag     string `json:"Tag"`
	SpaceID string `json:"SpaceId"`
}

// deploymentTargetTagRequest is the body accepted by the create endpoint. The
// space is taken from the URL, so it is not sent.
type deploymentTargetTagRequest struct {
	Tag string `json:"Tag"`
}

// deploymentTargetTagList is the response of the collection endpoint, which
// does not use the paged envelope that most Octopus collections return.
type deploymentTargetTagList struct {
	DeploymentTargetTags []*deploymentTargetTag `json:"DeploymentTargetTags"`
	Count                int                    `json:"Count"`
}

// resolveDeploymentTargetTagSpaceID falls back to the space the provider client
// is bound to, which Octopus resolves to the default space when the provider
// has no space configured.
func resolveDeploymentTargetTagSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

func deploymentTargetTagsPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/deploymenttargettags", spaceID)
}

// deploymentTargetTagPath addresses one tag. Tags are free text, so the value is
// escaped; the schema rejects the one character - a forward slash - that the
// server cannot address even when escaped.
func deploymentTargetTagPath(spaceID string, tag string) string {
	return fmt.Sprintf("%s/%s", deploymentTargetTagsPath(spaceID), url.PathEscape(tag))
}

func createDeploymentTargetTag(client newclient.Client, spaceID string, tag string) (*deploymentTargetTag, error) {
	return newclient.Post[deploymentTargetTag](client.HttpSession(), deploymentTargetTagsPath(spaceID), &deploymentTargetTagRequest{Tag: tag})
}

func getDeploymentTargetTag(client newclient.Client, spaceID string, tag string) (*deploymentTargetTag, error) {
	return newclient.Get[deploymentTargetTag](client.HttpSession(), deploymentTargetTagPath(spaceID, tag))
}

func deleteDeploymentTargetTag(client newclient.Client, spaceID string, tag string) error {
	return newclient.Delete(client.HttpSession(), deploymentTargetTagPath(spaceID, tag))
}

// listDeploymentTargetTags reads the tags of a space. The collection endpoint
// filters by tag and by deployment target only - it has no name or partial name
// filter, and ignores those parameters when they are sent - so callers that
// filter by name read every tag and narrow the result themselves.
func listDeploymentTargetTags(client newclient.Client, spaceID string, machineIDs []string) ([]*deploymentTargetTag, error) {
	path := fmt.Sprintf("%s?skip=0&take=%d", deploymentTargetTagsPath(spaceID), math.MaxInt32)
	if len(machineIDs) > 0 {
		path = fmt.Sprintf("%s&machineIds=%s", path, url.QueryEscape(strings.Join(machineIDs, ",")))
	}

	response, err := newclient.Get[deploymentTargetTagList](client.HttpSession(), path)
	if err != nil {
		return nil, err
	}

	return response.DeploymentTargetTags, nil
}

func flattenDeploymentTargetTag(tag *deploymentTargetTag, model *schemas.DeploymentTargetTagResourceModel) {
	model.ID = types.StringValue(tag.Tag)
	model.SpaceID = types.StringValue(tag.SpaceID)
	model.Tag = types.StringValue(tag.Tag)
}

func flattenDeploymentTargetTagForDataSource(tag *deploymentTargetTag) (attr.Value, diag.Diagnostics) {
	value, diags := types.ObjectValue(schemas.DeploymentTargetTagObjectType(), map[string]attr.Value{
		"id":       types.StringValue(tag.Tag),
		"space_id": types.StringValue(tag.SpaceID),
		"tag":      types.StringValue(tag.Tag),
	})

	return value, diags
}
