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

type buildInformationResource struct {
	*Config
}

var _ resource.Resource = &buildInformationResource{}
var _ resource.ResourceWithImportState = &buildInformationResource{}

func NewBuildInformationResource() resource.Resource {
	return &buildInformationResource{}
}

func (r *buildInformationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.BuildInformationResourceName)
}

func (r *buildInformationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.BuildInformationSchema{}.GetResourceSchema()
}

func (r *buildInformationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ImportState takes the identifier Octopus gave the record, because the build
// information endpoint is scoped to the space alone; the space comes from the
// provider when the resource does not name one.
func (r *buildInformationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *buildInformationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.BuildInformationResourceDescription)

	var plan schemas.BuildInformationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveBuildInformationSpaceID(r.Client, plan.SpaceID)

	// The create endpoint defaults to failing when the package and version
	// already have a record, which is what makes a second resource claiming
	// the same pair an error rather than a silent overwrite.
	record, err := createBuildInformation(r.Client, spaceID, buildInformationRequestFromPlan(plan, ""))
	if err != nil {
		resp.Diagnostics.AddError("unable to create build information", err.Error())
		return
	}

	var state schemas.BuildInformationResourceModel
	flattenBuildInformation(record, spaceID, plan.Commits, &state)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *buildInformationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.BuildInformationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveBuildInformationSpaceID(r.Client, state.SpaceID)

	record, err := getBuildInformation(r.Client, spaceID, state.GetID())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, schemas.BuildInformationResourceDescription); err != nil {
			resp.Diagnostics.AddError("unable to load build information", err.Error())
		}
		return
	}

	var refreshed schemas.BuildInformationResourceModel
	flattenBuildInformation(record, spaceID, state.Commits, &refreshed)

	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *buildInformationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.BuildInformationResourceDescription)

	var plan schemas.BuildInformationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spaceID := resolveBuildInformationSpaceID(r.Client, plan.SpaceID)

	// There is no modify endpoint: the create endpoint replaces the whole
	// record when it is told to overwrite the one the package and version
	// already have, so the plan is sent in full and the identifier survives.
	// The package and version cannot change without replacing the record, so
	// they identify the record being overwritten.
	record, err := createBuildInformation(r.Client, spaceID, buildInformationRequestFromPlan(plan, buildInformationOverwriteExisting))
	if err != nil {
		resp.Diagnostics.AddError("unable to update build information", err.Error())
		return
	}

	var updated schemas.BuildInformationResourceModel
	flattenBuildInformation(record, spaceID, plan.Commits, &updated)

	resp.Diagnostics.Append(resp.State.Set(ctx, &updated)...)
}

func (r *buildInformationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.BuildInformationResourceDescription)

	var state schemas.BuildInformationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deleteBuildInformation(r.Client, resolveBuildInformationSpaceID(r.Client, state.SpaceID), state.GetID()); err != nil {
		resp.Diagnostics.AddError("unable to delete build information", err.Error())
	}
}

// buildInformationOverwriteExisting is the overwrite mode that makes the create
// endpoint replace the record a package and version already have instead of
// refusing it.
const buildInformationOverwriteExisting = "OverwriteExisting"

// buildInformation is the OctopusPackageVersionBuildInformationMappedResource
// the build information endpoints answer with. Created is kept as the text
// Octopus reports so that a refresh never reformats a timestamp.
type buildInformation struct {
	ID                    string                     `json:"Id"`
	PackageID             string                     `json:"PackageId"`
	Version               string                     `json:"Version"`
	Branch                string                     `json:"Branch"`
	BuildEnvironment      string                     `json:"BuildEnvironment"`
	BuildNumber           string                     `json:"BuildNumber"`
	BuildURL              string                     `json:"BuildUrl"`
	VcsType               string                     `json:"VcsType"`
	VcsRoot               string                     `json:"VcsRoot"`
	VcsCommitNumber       string                     `json:"VcsCommitNumber"`
	VcsCommitURL          string                     `json:"VcsCommitUrl"`
	IssueTrackerName      string                     `json:"IssueTrackerName"`
	IncompleteDataWarning string                     `json:"IncompleteDataWarning"`
	Created               string                     `json:"Created"`
	Commits               []buildInformationCommit   `json:"Commits"`
	WorkItems             []buildInformationWorkItem `json:"WorkItems"`
}

// buildInformationCommit is one commit of a package. Octopus answers with the
// commits in the order they were sent, and adds the link URL itself.
type buildInformationCommit struct {
	ID      string `json:"Id"`
	LinkURL string `json:"LinkUrl"`
	Comment string `json:"Comment"`
}

// buildInformationWorkItem is one work item Octopus recognised in the commits
// of a package, which no endpoint accepts as input.
type buildInformationWorkItem struct {
	ID          string `json:"Id"`
	LinkURL     string `json:"LinkUrl"`
	Source      string `json:"Source"`
	Description string `json:"Description"`
}

// buildInformationDetails is the part of a record that describes the build, as
// the create endpoint names it. Every property it holds is replaced on every
// call, so a property the plan leaves out has to be sent empty to clear it.
type buildInformationDetails struct {
	Branch           string                   `json:"Branch"`
	BuildEnvironment string                   `json:"BuildEnvironment"`
	BuildNumber      string                   `json:"BuildNumber"`
	BuildURL         string                   `json:"BuildUrl"`
	VcsType          string                   `json:"VcsType"`
	VcsRoot          string                   `json:"VcsRoot"`
	VcsCommitNumber  string                   `json:"VcsCommitNumber"`
	Commits          []buildInformationCommit `json:"Commits"`
}

// buildInformationRequest is the body the create endpoint accepts. The space is
// taken from the URL, and the package and version are the identity of the
// record rather than properties that can be changed on it.
type buildInformationRequest struct {
	PackageID               string                  `json:"PackageId"`
	Version                 string                  `json:"Version"`
	OctopusBuildInformation buildInformationDetails `json:"OctopusBuildInformation"`
	OverwriteMode           string                  `json:"OverwriteMode,omitempty"`
}

// buildInformationRequestFromPlan describes the whole record the plan asks for.
// An empty overwrite mode leaves Octopus with its default of refusing a package
// and version that already have a record.
func buildInformationRequestFromPlan(plan schemas.BuildInformationResourceModel, overwriteMode string) *buildInformationRequest {
	return &buildInformationRequest{
		PackageID: plan.PackageID.ValueString(),
		Version:   plan.Version.ValueString(),
		OctopusBuildInformation: buildInformationDetails{
			Branch:           plan.Branch.ValueString(),
			BuildEnvironment: plan.BuildEnvironment.ValueString(),
			BuildNumber:      plan.BuildNumber.ValueString(),
			BuildURL:         plan.BuildURL.ValueString(),
			VcsType:          plan.VcsType.ValueString(),
			VcsRoot:          plan.VcsRoot.ValueString(),
			VcsCommitNumber:  plan.VcsCommitNumber.ValueString(),
			Commits:          buildInformationCommitsFromPlan(plan.Commits),
		},
		OverwriteMode: overwriteMode,
	}
}

// buildInformationCommitsFromPlan reads the commits a plan declares. A null or
// unknown list is sent as no commits at all, which is what leaving the attribute
// out of the configuration means to Octopus.
func buildInformationCommitsFromPlan(commits types.List) []buildInformationCommit {
	if commits.IsNull() || commits.IsUnknown() {
		return nil
	}

	declared := make([]buildInformationCommit, 0, len(commits.Elements()))

	for _, element := range commits.Elements() {
		object, ok := element.(types.Object)
		if !ok {
			continue
		}

		attributes := object.Attributes()
		declared = append(declared, buildInformationCommit{
			ID:      attributes["id"].(types.String).ValueString(),
			Comment: attributes["comment"].(types.String).ValueString(),
		})
	}

	return declared
}

// resolveBuildInformationSpaceID falls back to the space the provider client is
// bound to, which Octopus resolves to the default space when the provider has
// no space configured.
func resolveBuildInformationSpaceID(client newclient.Client, spaceID types.String) string {
	if !spaceID.IsNull() && !spaceID.IsUnknown() && spaceID.ValueString() != "" {
		return spaceID.ValueString()
	}

	return client.GetSpaceID()
}

func buildInformationPath(spaceID string) string {
	return fmt.Sprintf("/api/%s/build-information", spaceID)
}

func buildInformationRecordPath(spaceID string, id string) string {
	return fmt.Sprintf("%s/%s", buildInformationPath(spaceID), id)
}

func createBuildInformation(client newclient.Client, spaceID string, request *buildInformationRequest) (*buildInformation, error) {
	return newclient.Post[buildInformation](client.HttpSession(), buildInformationPath(spaceID), request)
}

func getBuildInformation(client newclient.Client, spaceID string, id string) (*buildInformation, error) {
	return newclient.Get[buildInformation](client.HttpSession(), buildInformationRecordPath(spaceID, id))
}

func deleteBuildInformation(client newclient.Client, spaceID string, id string) error {
	return newclient.Delete(client.HttpSession(), buildInformationRecordPath(spaceID, id))
}

// buildInformationString reports an absent property as null. Octopus answers
// with an empty string for the build server properties it does not hold and
// null for the rest, while a configuration that leaves an attribute out holds
// null either way.
func buildInformationString(value string) types.String {
	if value == "" {
		return types.StringNull()
	}

	return types.StringValue(value)
}

// flattenBuildInformationCommits keeps the commits in the order Octopus reports
// them.
//
// Octopus answers with an empty list whether or not a record was created with
// commits, so the null-ness of the configured list decides what is stored:
// commits that were left out stay null, while commits that were set - including
// set to an empty list - are stored as a list.
func flattenBuildInformationCommits(recorded []buildInformationCommit, configured types.List) types.List {
	elementType := types.ObjectType{AttrTypes: schemas.BuildInformationCommitObjectType()}

	if len(recorded) == 0 && configured.IsNull() {
		return types.ListNull(elementType)
	}

	commits := make([]attr.Value, 0, len(recorded))

	for _, commit := range recorded {
		commits = append(commits, types.ObjectValueMust(schemas.BuildInformationCommitObjectType(), map[string]attr.Value{
			"id":       types.StringValue(commit.ID),
			"comment":  buildInformationString(commit.Comment),
			"link_url": buildInformationString(commit.LinkURL),
		}))
	}

	return types.ListValueMust(elementType, commits)
}

func flattenBuildInformationWorkItems(recorded []buildInformationWorkItem) types.List {
	elementType := types.ObjectType{AttrTypes: schemas.BuildInformationWorkItemObjectType()}

	workItems := make([]attr.Value, 0, len(recorded))

	for _, workItem := range recorded {
		workItems = append(workItems, types.ObjectValueMust(schemas.BuildInformationWorkItemObjectType(), map[string]attr.Value{
			"id":          types.StringValue(workItem.ID),
			"link_url":    buildInformationString(workItem.LinkURL),
			"source":      buildInformationString(workItem.Source),
			"description": buildInformationString(workItem.Description),
		}))
	}

	return types.ListValueMust(elementType, workItems)
}

func flattenBuildInformation(record *buildInformation, spaceID string, configuredCommits types.List, model *schemas.BuildInformationResourceModel) {
	model.ID = types.StringValue(record.ID)
	model.PackageID = types.StringValue(record.PackageID)
	model.Version = types.StringValue(record.Version)
	model.SpaceID = types.StringValue(spaceID)
	model.Branch = buildInformationString(record.Branch)
	model.BuildEnvironment = buildInformationString(record.BuildEnvironment)
	model.BuildNumber = buildInformationString(record.BuildNumber)
	model.BuildURL = buildInformationString(record.BuildURL)
	model.VcsType = buildInformationString(record.VcsType)
	model.VcsRoot = buildInformationString(record.VcsRoot)
	model.VcsCommitNumber = buildInformationString(record.VcsCommitNumber)
	model.VcsCommitURL = buildInformationString(record.VcsCommitURL)
	model.Commits = flattenBuildInformationCommits(record.Commits, configuredCommits)
	model.WorkItems = flattenBuildInformationWorkItems(record.WorkItems)
	model.Created = buildInformationString(record.Created)
	model.IncompleteDataWarning = buildInformationString(record.IncompleteDataWarning)
	model.IssueTrackerName = buildInformationString(record.IssueTrackerName)
}

func flattenBuildInformationForDataSource(record *buildInformation, spaceID string) (attr.Value, diag.Diagnostics) {
	// A data source has no configuration to compare a record against, so a
	// record without commits is reported as a list with nothing in it rather
	// than as nothing at all.
	anyCommits := types.ListValueMust(types.ObjectType{AttrTypes: schemas.BuildInformationCommitObjectType()}, []attr.Value{})

	value, diags := types.ObjectValue(schemas.BuildInformationObjectType(), map[string]attr.Value{
		"id":                      types.StringValue(record.ID),
		"space_id":                types.StringValue(spaceID),
		"package_id":              types.StringValue(record.PackageID),
		"version":                 types.StringValue(record.Version),
		"branch":                  buildInformationString(record.Branch),
		"build_environment":       buildInformationString(record.BuildEnvironment),
		"build_number":            buildInformationString(record.BuildNumber),
		"build_url":               buildInformationString(record.BuildURL),
		"vcs_type":                buildInformationString(record.VcsType),
		"vcs_root":                buildInformationString(record.VcsRoot),
		"vcs_commit_number":       buildInformationString(record.VcsCommitNumber),
		"vcs_commit_url":          buildInformationString(record.VcsCommitURL),
		"commits":                 flattenBuildInformationCommits(record.Commits, anyCommits),
		"created":                 buildInformationString(record.Created),
		"incomplete_data_warning": buildInformationString(record.IncompleteDataWarning),
		"issue_tracker_name":      buildInformationString(record.IssueTrackerName),
		"work_items":              flattenBuildInformationWorkItems(record.WorkItems),
	})

	return value, diags
}
