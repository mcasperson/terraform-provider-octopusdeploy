package octopusdeploy_framework

import (
	"context"
	"fmt"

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

type runbookSnapshotResource struct {
	*Config
}

var _ resource.Resource = &runbookSnapshotResource{}
var _ resource.ResourceWithImportState = &runbookSnapshotResource{}

func NewRunbookSnapshotResource() resource.Resource {
	return &runbookSnapshotResource{}
}

func (r *runbookSnapshotResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.RunbookSnapshotResourceName)
}

func (r *runbookSnapshotResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.RunbookSnapshotSchema{}.GetResourceSchema()
}

func (r *runbookSnapshotResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState takes the identifier Octopus gave the snapshot, because the
// snapshot endpoints are scoped to the space, which the provider supplies when
// the resource does not name one.
func (r *runbookSnapshotResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *runbookSnapshotResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.RunbookSnapshotResourceDescription)

	var plan schemas.RunbookSnapshotResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveRunbookSnapshotSpaceID(r.Client, plan.SpaceID)

	// Nothing is sent for the package versions: Octopus resolves them from the
	// runbook process when it takes the snapshot, which is what a snapshot of a
	// runbook that has just changed is expected to capture.
	record, err := createRunbookSnapshot(r.Client, spaceID, runbookSnapshotCreateRequestFromPlan(plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create runbook snapshot", err.Error())
		return
	}

	var state schemas.RunbookSnapshotResourceModel
	flattenRunbookSnapshot(record, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *runbookSnapshotResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.RunbookSnapshotResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveRunbookSnapshotSpaceID(r.Client, state.SpaceID)

	record, err := getRunbookSnapshot(r.Client, spaceID, state.GetID())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.RunbookSnapshotResourceDescription); err != nil {
			resp.Diagnostics.AddError("unable to load runbook snapshot", err.Error())
		}
		return
	}

	var refreshed schemas.RunbookSnapshotResourceModel
	flattenRunbookSnapshot(record, &refreshed)

	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *runbookSnapshotResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.RunbookSnapshotResourceDescription)

	var plan schemas.RunbookSnapshotResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveRunbookSnapshotSpaceID(r.Client, plan.SpaceID)

	// The modify endpoint replaces the package and Git selections with what it
	// is given. If the plan carries neither (unknown after an import, say),
	// read the snapshot first so the selections it already runs with are sent
	// back rather than dropped.
	if plan.SelectedPackages.IsUnknown() || plan.SelectedGitResources.IsUnknown() {
		current, err := getRunbookSnapshot(r.Client, spaceID, plan.GetID())
		if err != nil {
			resp.Diagnostics.AddError("unable to load runbook snapshot before update", err.Error())
			return
		}
		if plan.SelectedPackages.IsUnknown() {
			plan.SelectedPackages = flattenRunbookSnapshotSelectedPackages(current.SelectedPackages)
		}
		if plan.SelectedGitResources.IsUnknown() {
			plan.SelectedGitResources = flattenRunbookSnapshotSelectedGitResources(current.SelectedGitResources)
		}
	}

	record, err := updateRunbookSnapshot(r.Client, spaceID, plan.GetID(), runbookSnapshotModifyRequestFromPlan(plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to update runbook snapshot", err.Error())
		return
	}

	var updated schemas.RunbookSnapshotResourceModel
	flattenRunbookSnapshot(record, &updated)

	resp.Diagnostics.Append(resp.State.Set(ctx, &updated)...)
}

func (r *runbookSnapshotResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.RunbookSnapshotResourceDescription)

	var state schemas.RunbookSnapshotResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deleteRunbookSnapshot(r.Client, resolveRunbookSnapshotSpaceID(r.Client, state.SpaceID), state.GetID()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete runbook snapshot", err.Error())
	}
}

// runbookSnapshotSelectedPackage is one entry of the SelectedPackages property
// of a runbook snapshot, which names the version of a package the snapshot runs
// with.
type runbookSnapshotSelectedPackage struct {
	ActionName           string `json:"ActionName"`
	PackageReferenceName string `json:"PackageReferenceName"`
	StepName             string `json:"StepName"`
	Version              string `json:"Version"`
}

// runbookSnapshotSelectedGitResource is one entry of the SelectedGitResources
// property of a runbook snapshot, which names the Git reference and commit the
// snapshot runs with. The modify endpoint replaces these with what it is
// given, so they are sent back unchanged on update, like SelectedPackages.
type runbookSnapshotSelectedGitResource struct {
	ActionName               string `json:"ActionName"`
	GitResourceReferenceName string `json:"GitResourceReferenceName"`
	GitReference             struct {
		GitRef    string `json:"GitRef"`
		GitCommit string `json:"GitCommit"`
	} `json:"GitReferenceResource"`
}

// runbookSnapshot is the RunbookSnapshotResource the snapshot endpoints answer
// with. Assembled is kept as the text Octopus reports so that a refresh never
// reformats a timestamp.
type runbookSnapshot struct {
	ID                            string                               `json:"Id"`
	Name                          string                               `json:"Name"`
	Notes                         string                               `json:"Notes"`
	RunbookID                     string                               `json:"RunbookId"`
	ProjectID                     string                               `json:"ProjectId"`
	SpaceID                       string                               `json:"SpaceId"`
	Assembled                     string                               `json:"Assembled"`
	FrozenRunbookProcessID        string                               `json:"FrozenRunbookProcessId"`
	FrozenProjectVariableSetID    string                               `json:"FrozenProjectVariableSetId"`
	ProjectVariableSetSnapshotID  string                               `json:"ProjectVariableSetSnapshotId"`
	LibraryVariableSetSnapshotIDs []string                             `json:"LibraryVariableSetSnapshotIds"`
	SelectedPackages              []runbookSnapshotSelectedPackage     `json:"SelectedPackages"`
	SelectedGitResources          []runbookSnapshotSelectedGitResource `json:"SelectedGitResources"`
}

// runbookSnapshotCreateRequest is the body the create endpoint accepts. The
// space comes from the URL, and the publish property it also accepts is left
// out deliberately: publishing names the snapshot that a runbook trigger and
// 'published' runs use, which is the published_runbook_snapshot_id of the
// runbook and so belongs to the runbook resource.
type runbookSnapshotCreateRequest struct {
	ProjectID string `json:"ProjectId"`
	RunbookID string `json:"RunbookId"`
	Name      string `json:"Name"`
	Notes     string `json:"Notes"`
}

// runbookSnapshotModifyRequest is the body the modify endpoint accepts. The
// project is not used to find the snapshot, and the runbook cannot be changed,
// so neither is sent.
//
// The modify endpoint replaces the package selections of a snapshot with the
// ones it is given, so the versions the snapshot already runs with are sent
// back unchanged; leaving them out would drop them from a snapshot of a runbook
// that has a package step.
type runbookSnapshotModifyRequest struct {
	Name                 string                               `json:"Name"`
	Notes                string                               `json:"Notes"`
	SelectedPackages     []runbookSnapshotSelectedPackage     `json:"SelectedPackages"`
	SelectedGitResources []runbookSnapshotSelectedGitResource `json:"SelectedGitResources"`
}

// resolveRunbookSnapshotSpaceID falls back to the space the provider client is
// bound to, which Octopus resolves to the default space when the provider has
// no space configured.
func resolveRunbookSnapshotSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

func runbookSnapshotsPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/runbookSnapshots", spaceID)
}

func runbookSnapshotPath(spaceID string, id string) string {
	return fmt.Sprintf("%s/%s", runbookSnapshotsPath(spaceID), id)
}

func createRunbookSnapshot(client newclient.Client, spaceID string, request *runbookSnapshotCreateRequest) (*runbookSnapshot, error) {
	return newclient.Post[runbookSnapshot](client.HttpSession(), runbookSnapshotsPath(spaceID), request)
}

func getRunbookSnapshot(client newclient.Client, spaceID string, id string) (*runbookSnapshot, error) {
	return newclient.Get[runbookSnapshot](client.HttpSession(), runbookSnapshotPath(spaceID, id))
}

func updateRunbookSnapshot(client newclient.Client, spaceID string, id string, request *runbookSnapshotModifyRequest) (*runbookSnapshot, error) {
	return newclient.Put[runbookSnapshot](client.HttpSession(), runbookSnapshotPath(spaceID, id), request)
}

func deleteRunbookSnapshot(client newclient.Client, spaceID string, id string) error {
	return newclient.Delete(client.HttpSession(), runbookSnapshotPath(spaceID, id))
}

func runbookSnapshotCreateRequestFromPlan(plan schemas.RunbookSnapshotResourceModel) *runbookSnapshotCreateRequest {
	return &runbookSnapshotCreateRequest{
		ProjectID: plan.ProjectID.ValueString(),
		RunbookID: plan.RunbookID.ValueString(),
		Name:      plan.Name.ValueString(),
		Notes:     plan.Notes.ValueString(),
	}
}

// runbookSnapshotModifyRequestFromPlan describes the name and the notes the plan
// asks for, together with the package and Git selections it carries, which for
// this resource are the ones Octopus reported when the snapshot was taken.
func runbookSnapshotModifyRequestFromPlan(plan schemas.RunbookSnapshotResourceModel) *runbookSnapshotModifyRequest {
	return &runbookSnapshotModifyRequest{
		Name:                 plan.Name.ValueString(),
		Notes:                plan.Notes.ValueString(),
		SelectedPackages:     runbookSnapshotSelectedPackagesFromPlan(plan.SelectedPackages),
		SelectedGitResources: runbookSnapshotSelectedGitResourcesFromPlan(plan.SelectedGitResources),
	}
}

// runbookSnapshotSelectedPackagesFromPlan reads the package selections a plan
// carries. A null or unknown list is sent as no selections at all, which is what
// a snapshot of a runbook without a package step holds.
func runbookSnapshotSelectedPackagesFromPlan(selected types.List) []runbookSnapshotSelectedPackage {
	if selected.IsNull() || selected.IsUnknown() {
		return []runbookSnapshotSelectedPackage{}
	}

	chosen := make([]runbookSnapshotSelectedPackage, 0, len(selected.Elements()))

	for _, element := range selected.Elements() {
		object, ok := element.(types.Object)
		if !ok {
			continue
		}

		attributes := object.Attributes()
		chosen = append(chosen, runbookSnapshotSelectedPackage{
			ActionName:           attributes["action_name"].(types.String).ValueString(),
			PackageReferenceName: attributes["package_reference_name"].(types.String).ValueString(),
			StepName:             attributes["step_name"].(types.String).ValueString(),
			Version:              attributes["version"].(types.String).ValueString(),
		})
	}

	return chosen
}

// runbookSnapshotSelectedGitResourcesFromPlan reads the Git selections a plan
// carries. A null or unknown list is sent as no selections at all, which is
// what a snapshot of a runbook without a Git step holds.
func runbookSnapshotSelectedGitResourcesFromPlan(selected types.List) []runbookSnapshotSelectedGitResource {
	if selected.IsNull() || selected.IsUnknown() {
		return []runbookSnapshotSelectedGitResource{}
	}

	chosen := make([]runbookSnapshotSelectedGitResource, 0, len(selected.Elements()))

	for _, element := range selected.Elements() {
		object, ok := element.(types.Object)
		if !ok {
			continue
		}

		attributes := object.Attributes()
		chosen = append(chosen, runbookSnapshotSelectedGitResource{
			ActionName:               attributes["action_name"].(types.String).ValueString(),
			GitResourceReferenceName: attributes["git_resource_reference_name"].(types.String).ValueString(),
			GitReference: struct {
				GitRef    string `json:"GitRef"`
				GitCommit string `json:"GitCommit"`
			}{
				GitRef:    attributes["git_ref"].(types.String).ValueString(),
				GitCommit: attributes["git_commit"].(types.String).ValueString(),
			},
		})
	}

	return chosen
}

// runbookSnapshotString reports an absent property as null. Octopus answers with
// an empty string for the snapshot properties it does not hold, while a
// configuration that leaves an attribute out holds null either way.
func runbookSnapshotString(value string) types.String {
	if value == "" {
		return types.StringNull()
	}

	return types.StringValue(value)
}

func flattenRunbookSnapshotSelectedPackages(chosen []runbookSnapshotSelectedPackage) types.List {
	elementType := types.ObjectType{AttrTypes: schemas.RunbookSnapshotSelectedPackageObjectType()}
	packages := make([]attr.Value, 0, len(chosen))

	for _, chosenPackage := range chosen {
		packages = append(packages, util.ObjectValue(schemas.RunbookSnapshotSelectedPackageObjectType(), map[string]attr.Value{
			"action_name":            runbookSnapshotString(chosenPackage.ActionName),
			"package_reference_name": runbookSnapshotString(chosenPackage.PackageReferenceName),
			"step_name":              runbookSnapshotString(chosenPackage.StepName),
			"version":                runbookSnapshotString(chosenPackage.Version),
		}))
	}

	return types.ListValueMust(elementType, packages)
}

func flattenRunbookSnapshotSelectedGitResources(chosen []runbookSnapshotSelectedGitResource) types.List {
	elementType := types.ObjectType{AttrTypes: schemas.RunbookSnapshotSelectedGitResourceObjectType()}
	resources := make([]attr.Value, 0, len(chosen))

	for _, chosenResource := range chosen {
		resources = append(resources, util.ObjectValue(schemas.RunbookSnapshotSelectedGitResourceObjectType(), map[string]attr.Value{
			"action_name":                 runbookSnapshotString(chosenResource.ActionName),
			"git_resource_reference_name": runbookSnapshotString(chosenResource.GitResourceReferenceName),
			"git_ref":                     runbookSnapshotString(chosenResource.GitReference.GitRef),
			"git_commit":                  runbookSnapshotString(chosenResource.GitReference.GitCommit),
		}))
	}

	return types.ListValueMust(elementType, resources)
}

// flattenRunbookSnapshot copies a snapshot read from the API into a Terraform
// model. The name is written back as Octopus reports it, because Octopus trims
// the surrounding whitespace from the name it was given.
func flattenRunbookSnapshot(record *runbookSnapshot, model *schemas.RunbookSnapshotResourceModel) {
	model.ID = types.StringValue(record.ID)
	model.ProjectID = types.StringValue(record.ProjectID)
	model.RunbookID = types.StringValue(record.RunbookID)
	model.Name = types.StringValue(record.Name)
	model.Notes = runbookSnapshotString(record.Notes)
	model.SpaceID = types.StringValue(record.SpaceID)
	model.Assembled = runbookSnapshotString(record.Assembled)
	model.FrozenRunbookProcessID = runbookSnapshotString(record.FrozenRunbookProcessID)
	model.FrozenProjectVariableSetID = runbookSnapshotString(record.FrozenProjectVariableSetID)
	model.ProjectVariableSetSnapshotID = runbookSnapshotString(record.ProjectVariableSetSnapshotID)
	model.LibraryVariableSetSnapshotIDs = util.FlattenStringList(record.LibraryVariableSetSnapshotIDs)
	model.SelectedPackages = flattenRunbookSnapshotSelectedPackages(record.SelectedPackages)
	model.SelectedGitResources = flattenRunbookSnapshotSelectedGitResources(record.SelectedGitResources)
}

func flattenRunbookSnapshotForDataSource(record *runbookSnapshot) (attr.Value, diag.Diagnostics) {
	value, diags := types.ObjectValue(schemas.RunbookSnapshotObjectType(), map[string]attr.Value{
		"id":                                types.StringValue(record.ID),
		"space_id":                          types.StringValue(record.SpaceID),
		"project_id":                        types.StringValue(record.ProjectID),
		"runbook_id":                        types.StringValue(record.RunbookID),
		"name":                              types.StringValue(record.Name),
		"notes":                             runbookSnapshotString(record.Notes),
		"assembled":                         runbookSnapshotString(record.Assembled),
		"frozen_runbook_process_id":         runbookSnapshotString(record.FrozenRunbookProcessID),
		"frozen_project_variable_set_id":    runbookSnapshotString(record.FrozenProjectVariableSetID),
		"project_variable_set_snapshot_id":  runbookSnapshotString(record.ProjectVariableSetSnapshotID),
		"library_variable_set_snapshot_ids": util.FlattenStringList(record.LibraryVariableSetSnapshotIDs),
		"selected_packages":                 flattenRunbookSnapshotSelectedPackages(record.SelectedPackages),
		"selected_git_resources":            flattenRunbookSnapshotSelectedGitResources(record.SelectedGitResources),
	})

	return value, diags
}
