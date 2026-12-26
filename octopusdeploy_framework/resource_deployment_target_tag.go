package octopusdeploy_framework

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"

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
var _ resource.ResourceWithModifyPlan = &deploymentTargetTagResource{}

// deploymentTargetTagRemovalTime is how long Create waits for a tag that the same run may be removing. Terraform does not
// order the create and the destroy of a renamed resource.
const deploymentTargetTagRemovalTime = 5 * time.Second

// deploymentTargetTagStoredMessage is part of the error that Octopus answers after it has stored a tag with a character
// that is not ASCII. It puts the tag into the Location header, which fails.
const deploymentTargetTagStoredMessage = "Invalid non-ASCII or control character in header"

const deploymentTargetTagDuplicateKey = "PK_DeploymentTargetTag"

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

// A tag can contain a colon, so only the ID of a space counts as one.
var deploymentTargetTagImportID = regexp.MustCompile(`(?s)^(?:((?i:Spaces)-[0-9]+):)?(.+)$`)

// ImportState takes a tag in the space of the provider, or <space-id>:<tag>.
func (r *deploymentTargetTagResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	match := deploymentTargetTagImportID.FindStringSubmatch(req.ID)
	if match == nil {
		resp.Diagnostics.AddError("Incorrect Import Identifier", fmt.Sprintf("Expected a tag, such as canary or Spaces-2:canary. Got: %q", req.ID))
		return
	}
	if problem := schemas.DeploymentTargetTagProblem(match[2]); problem != "" {
		resp.Diagnostics.AddError("Incorrect Import Identifier", fmt.Sprintf("The tag %q cannot be managed: %s.", match[2], problem))
		return
	}
	if match[1] != "" {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), match[1])...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), match[2])...)
}

// ModifyPlan warns that the tag has no effect, and when Octopus is going to refuse it. Terraform deletes the old tag of a
// replacement before that. It is not an error, because the same apply can remove the tag that is in the way.
func (r *deploymentTargetTagResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.Config == nil || r.Client == nil || req.Plan.Raw.IsNull() {
		return
	}
	resp.Diagnostics.AddWarning("Deployment target tags of this kind have no effect",
		"Octopus keeps the tags of octopusdeploy_deployment_target_tag in a separate list. Deployment targets, steps and the Octopus portal do not use it, and Octopus deletes such a tag even when a target has a tag with the same name. "+
			"To define a tag that deployment targets can use, add an octopusdeploy_tag to the tag set \"Default Target Tags\". The documentation of this resource has an example.")

	var plan schemas.DeploymentTargetTagResourceModel
	var configuredSpace types.String
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("space_id"), &configuredSpace)...)
	if resp.Diagnostics.HasError() || plan.Tag.IsUnknown() || configuredSpace.IsUnknown() {
		return
	}
	spaceID := resolveDeploymentTargetTagSpaceID(r.Client, plan.SpaceID)

	var state schemas.DeploymentTargetTagResourceModel
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() || strings.EqualFold(spaceID, state.SpaceID.ValueString()) && plan.Tag.Equal(state.Tag) {
			return
		}
	}

	existing, err := getDeploymentTargetTag(r.Client, spaceID, plan.Tag.ValueString())
	if err != nil || strings.EqualFold(existing.SpaceID, state.SpaceID.ValueString()) && existing.Tag == state.Tag.ValueString() {
		return
	}
	resp.Diagnostics.AddWarning("Deployment Target Tag Already Exists",
		deploymentTargetTagExistsMessage(existing)+" If nothing removes it first, the apply fails. A tag that is being replaced is deleted before that.")
}

func deploymentTargetTagExistsMessage(existing *deploymentTargetTag) string {
	return fmt.Sprintf("The tag '%[1]s' already exists in space %[2]s. Octopus ignores the case and spaces at the end when it compares tags. To manage that tag with Terraform, import it as %[2]s:%[1]s.", existing.Tag, existing.SpaceID)
}

func (r *deploymentTargetTagResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.DeploymentTargetTagResourceDescription)

	var plan schemas.DeploymentTargetTagResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tag, err := r.registerTag(ctx, resolveDeploymentTargetTagSpaceID(r.Client, plan.SpaceID), plan.Tag.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to create deployment target tag", err.Error())
		return
	}

	flattenDeploymentTargetTag(tag, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// registerTag looks for the tag first, because Octopus answers a duplicate with the message of the database.
func (r *deploymentTargetTagResource) registerTag(ctx context.Context, spaceID, tag string) (*deploymentTargetTag, error) {
	for started := time.Now(); ; {
		existing, err := getDeploymentTargetTag(r.Client, spaceID, tag)
		if errors.IsNotFound(err) {
			break
		}
		if err != nil {
			return nil, err
		}
		if time.Since(started) >= deploymentTargetTagRemovalTime || !waitFor(ctx, 500*time.Millisecond) {
			return nil, fmt.Errorf("%s To rename a resource, use a moved block. Do not use create_before_destroy when only the case of the tag changes", deploymentTargetTagExistsMessage(existing))
		}
	}

	created, err := createDeploymentTargetTag(r.Client, spaceID, tag)
	if err == nil {
		return created, nil
	}
	stored, duplicate := strings.Contains(err.Error(), deploymentTargetTagStoredMessage), strings.Contains(err.Error(), deploymentTargetTagDuplicateKey)
	if !stored && !duplicate {
		return nil, err
	}
	existing, readErr := getDeploymentTargetTag(r.Client, spaceID, tag)
	switch {
	case readErr != nil:
		return nil, err
	case duplicate:
		return nil, fmt.Errorf("%s", deploymentTargetTagExistsMessage(existing))
	}
	return existing, nil
}

func (r *deploymentTargetTagResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.DeploymentTargetTagResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Older versions of the provider imported the tags "." and ".." as an empty tag.
	if state.GetID() == "" {
		resp.State.RemoveResource(ctx)
		return
	}

	tag, err := getDeploymentTargetTag(r.Client, resolveDeploymentTargetTagSpaceID(r.Client, state.SpaceID), state.GetID())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.DeploymentTargetTagResourceDescription); err != nil {
			resp.Diagnostics.AddError("unable to load deployment target tag", err.Error())
		}
		return
	}

	flattenDeploymentTargetTag(tag, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update only stores another spelling of the space ID. Every other change replaces the tag.
func (r *deploymentTargetTagResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan schemas.DeploymentTargetTagResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *deploymentTargetTagResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.DeploymentTargetTagResourceDescription)

	var state schemas.DeploymentTargetTagResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Octopus answers 403, not 404, to a user who cannot view the tags, so a missing tag is really gone.
	err := deleteDeploymentTargetTag(r.Client, resolveDeploymentTargetTagSpaceID(r.Client, state.SpaceID), state.GetID())
	if err != nil && !errors.IsNotFound(err) {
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
// escaped; the schema rejects the tags that the server cannot address even when
// they are escaped.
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
	model.SpaceID = keepIDCase(model.SpaceID, tag.SpaceID)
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
