package schemas

import (
	"strconv"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const RunbookSnapshotResourceDescription = "runbook snapshot"

const (
	RunbookSnapshotResourceName   = "runbook_snapshot"
	RunbookSnapshotDataSourceName = "runbook_snapshots"
)

// RunbookSnapshotNotesMaxLength is the limit both the create and the modify
// endpoints apply to the Notes property, which they report as
// "Notes must be less than 200 characters." when it is exceeded.
const RunbookSnapshotNotesMaxLength = 200

type RunbookSnapshotSelectedPackageModel struct {
	ActionName           types.String `tfsdk:"action_name"`
	PackageReferenceName types.String `tfsdk:"package_reference_name"`
	StepName             types.String `tfsdk:"step_name"`
	Version              types.String `tfsdk:"version"`
}

type RunbookSnapshotSelectedGitResourceModel struct {
	ActionName               types.String `tfsdk:"action_name"`
	GitResourceReferenceName types.String `tfsdk:"git_resource_reference_name"`
	GitRef                   types.String `tfsdk:"git_ref"`
	GitCommit                types.String `tfsdk:"git_commit"`
}

type RunbookSnapshotResourceModel struct {
	ProjectID                     types.String `tfsdk:"project_id"`
	RunbookID                     types.String `tfsdk:"runbook_id"`
	Name                          types.String `tfsdk:"name"`
	Notes                         types.String `tfsdk:"notes"`
	Assembled                     types.String `tfsdk:"assembled"`
	FrozenRunbookProcessID        types.String `tfsdk:"frozen_runbook_process_id"`
	FrozenProjectVariableSetID    types.String `tfsdk:"frozen_project_variable_set_id"`
	ProjectVariableSetSnapshotID  types.String `tfsdk:"project_variable_set_snapshot_id"`
	LibraryVariableSetSnapshotIDs types.List   `tfsdk:"library_variable_set_snapshot_ids"`
	SelectedPackages              types.List   `tfsdk:"selected_packages"`
	SelectedGitResources          types.List   `tfsdk:"selected_git_resources"`
	SpaceID                       types.String `tfsdk:"space_id"`

	ResourceModel
}

type RunbookSnapshotsDataSourceModel struct {
	ID               types.String `tfsdk:"id"`
	IDs              types.List   `tfsdk:"ids"`
	Name             types.String `tfsdk:"name"`
	PartialName      types.String `tfsdk:"partial_name"`
	ProjectID        types.String `tfsdk:"project_id"`
	RunbookID        types.String `tfsdk:"runbook_id"`
	Skip             types.Int64  `tfsdk:"skip"`
	SpaceID          types.String `tfsdk:"space_id"`
	Take             types.Int64  `tfsdk:"take"`
	RunbookSnapshots types.List   `tfsdk:"runbook_snapshots"`
}

type RunbookSnapshotSchema struct{}

var _ EntitySchema = RunbookSnapshotSchema{}

func (r RunbookSnapshotSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(RunbookSnapshotResourceDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"space_id": resourceSchema.StringAttribute{
				Description: "The space ID associated with this " + RunbookSnapshotResourceDescription + ". A snapshot belongs to the space its runbook lives in, so changing this replaces it.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"project_id": resourceSchema.StringAttribute{
				Description: "The ID of the project that owns the runbook being snapshotted. Octopus rejects a project that does not own the runbook, and a snapshot cannot be moved between projects, so changing this replaces it.",
				Required:    true,
				Validators: []validator.String{
					runbookSnapshotIDValidator{field: "project ID"},
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"runbook_id": resourceSchema.StringAttribute{
				Description: "The ID of the runbook to snapshot. The modify endpoint cannot repoint a snapshot at another runbook, so changing this replaces it. Octopus refuses runbooks of a project that keeps its runbooks in Git, because those are snapshotted automatically when they run.",
				Required:    true,
				Validators: []validator.String{
					runbookSnapshotIDValidator{field: "runbook ID"},
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name of this " + RunbookSnapshotResourceDescription + ". Octopus trims the surrounding whitespace from it and requires it to be unique among the snapshots of a project without regard to case, so a name that differs only by case is refused rather than renamed. A name with surrounding whitespace or only whitespace is refused while planning.",
				Required:    true,
				Validators: []validator.String{
					runbookSnapshotNameValidator{},
				},
			},
			"notes": resourceSchema.StringAttribute{
				Description: "The description of this " + RunbookSnapshotResourceDescription + ", which is limited to " + strconv.Itoa(RunbookSnapshotNotesMaxLength) + " characters. Leaving it out clears the notes of a snapshot that has them.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(RunbookSnapshotNotesMaxLength),
				},
			},
			"assembled": resourceSchema.StringAttribute{
				Description: "The date and time Octopus took the snapshot, in the RFC3339 format it reports it in.",
				Computed:    true,
			},
			"frozen_runbook_process_id": resourceSchema.StringAttribute{
				Description: "The ID of the runbook process Octopus froze when it took the snapshot, which is what a run of this snapshot executes rather than the runbook's current process.",
				Computed:    true,
			},
			"frozen_project_variable_set_id": resourceSchema.StringAttribute{
				Description: "The ID of the project variable set Octopus froze when it took the snapshot.",
				Computed:    true,
			},
			"project_variable_set_snapshot_id": resourceSchema.StringAttribute{
				Description: "The ID of the variable set holding this snapshot's copy of the project variables, which is the one a run of this snapshot reads.",
				Computed:    true,
			},
			"library_variable_set_snapshot_ids": resourceSchema.ListAttribute{
				Description: "The IDs of the copies Octopus took of the library variable sets the project includes. A runbook that includes no library variable set has none.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"selected_packages": resourceSchema.ListNestedAttribute{
				Description: "The package versions this snapshot runs with. Octopus works them out from the runbook process when the snapshot is taken, so they are reported here rather than declared; a snapshot of a runbook without a package step has none.",
				Computed:    true,
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"action_name": resourceSchema.StringAttribute{
							Description: "The name of the action of the runbook process that consumes the package.",
							Computed:    true,
						},
						"package_reference_name": resourceSchema.StringAttribute{
							Description: "The name of the package reference the action consumes.",
							Computed:    true,
						},
						"step_name": resourceSchema.StringAttribute{
							Description: "The name of the step of the runbook process that consumes the package, which Octopus leaves empty when the action is not part of a named step.",
							Computed:    true,
						},
						"version": resourceSchema.StringAttribute{
							Description: "The version of the package this snapshot runs with, which is the one Octopus resolved when it took the snapshot.",
							Computed:    true,
						},
					},
				},
			},
			"selected_git_resources": resourceSchema.ListNestedAttribute{
				Description: "The Git resources this snapshot runs with. Octopus works them out from the runbook process when the snapshot is taken, so they are reported here rather than declared; a snapshot of a runbook without a Git step has none. They are sent back unchanged when the snapshot is updated, because the modify endpoint replaces them with what it is given.",
				Computed:    true,
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"action_name": resourceSchema.StringAttribute{
							Description: "The name of the action of the runbook process that consumes the Git resource.",
							Computed:    true,
						},
						"git_resource_reference_name": resourceSchema.StringAttribute{
							Description: "The name of the Git resource reference the action consumes.",
							Computed:    true,
						},
						"git_ref": resourceSchema.StringAttribute{
							Description: "The Git reference Octopus resolved for the Git resource when it took the snapshot.",
							Computed:    true,
						},
						"git_commit": resourceSchema.StringAttribute{
							Description: "The Git commit Octopus resolved for the Git resource when it took the snapshot.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func (r RunbookSnapshotSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(RunbookSnapshotResourceDescription + "s"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id":       GetIdDatasourceSchema(true),
			"ids":      GetQueryIDsDatasourceSchema(),
			"skip":     GetQuerySkipDatasourceSchema(),
			"space_id": GetSpaceIdDatasourceSchema(RunbookSnapshotResourceDescription, false),
			"take":     GetQueryTakeDatasourceSchema(),
			"name": datasourceSchema.StringAttribute{
				Description: "A filter to search by the whole name of a " + RunbookSnapshotResourceDescription + ". Every collection endpoint either ignores a name or matches it as a substring, so the provider applies this exact match itself.",
				Optional:    true,
			},
			"partial_name": datasourceSchema.StringAttribute{
				Description: "A filter to search by part of the name of a " + RunbookSnapshotResourceDescription + ", which the provider matches without regard to case. Use `name` to match one snapshot exactly.",
				Optional:    true,
			},
			"project_id": datasourceSchema.StringAttribute{
				Description: "A filter to search by the ID of the project that owns the snapshots, which narrows the search to the project scoped endpoint of Octopus.",
				Optional:    true,
			},
			"runbook_id": datasourceSchema.StringAttribute{
				Description: "A filter to search by the ID of the runbook the snapshots belong to, which narrows the search to the runbook scoped endpoint of Octopus.",
				Optional:    true,
			},
			"runbook_snapshots": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about the " + RunbookSnapshotResourceDescription + "s of the space.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":       GetIdDatasourceSchema(true),
						"space_id": GetSpaceIdDatasourceSchema(RunbookSnapshotResourceDescription, true),
						"project_id": datasourceSchema.StringAttribute{
							Description: "The ID of the project that owns the runbook the snapshot was taken from.",
							Computed:    true,
						},
						"runbook_id": datasourceSchema.StringAttribute{
							Description: "The ID of the runbook the snapshot was taken from.",
							Computed:    true,
						},
						"name": datasourceSchema.StringAttribute{
							Description: "The name of this " + RunbookSnapshotResourceDescription + ", which is unique among the snapshots of a project.",
							Computed:    true,
						},
						"notes": datasourceSchema.StringAttribute{
							Description: "The description of this " + RunbookSnapshotResourceDescription + ".",
							Computed:    true,
						},
						"assembled": datasourceSchema.StringAttribute{
							Description: "The date and time Octopus took the snapshot, in the RFC3339 format it reports it in.",
							Computed:    true,
						},
						"frozen_runbook_process_id": datasourceSchema.StringAttribute{
							Description: "The ID of the runbook process Octopus froze when it took the snapshot.",
							Computed:    true,
						},
						"frozen_project_variable_set_id": datasourceSchema.StringAttribute{
							Description: "The ID of the project variable set Octopus froze when it took the snapshot.",
							Computed:    true,
						},
						"project_variable_set_snapshot_id": datasourceSchema.StringAttribute{
							Description: "The ID of the variable set holding this snapshot's copy of the project variables.",
							Computed:    true,
						},
						"library_variable_set_snapshot_ids": datasourceSchema.ListAttribute{
							Description: "The IDs of the copies Octopus took of the library variable sets the project includes.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"selected_packages": datasourceSchema.ListNestedAttribute{
							Description: "The package versions this snapshot runs with.",
							Computed:    true,
							NestedObject: datasourceSchema.NestedAttributeObject{
								Attributes: map[string]datasourceSchema.Attribute{
									"action_name": datasourceSchema.StringAttribute{
										Description: "The name of the action of the runbook process that consumes the package.",
										Computed:    true,
									},
									"package_reference_name": datasourceSchema.StringAttribute{
										Description: "The name of the package reference the action consumes.",
										Computed:    true,
									},
									"step_name": datasourceSchema.StringAttribute{
										Description: "The name of the step of the runbook process that consumes the package.",
										Computed:    true,
									},
									"version": datasourceSchema.StringAttribute{
										Description: "The version of the package this snapshot runs with.",
										Computed:    true,
									},
								},
							},
						},
						"selected_git_resources": datasourceSchema.ListNestedAttribute{
							Description: "The Git resources this snapshot runs with.",
							Computed:    true,
							NestedObject: datasourceSchema.NestedAttributeObject{
								Attributes: map[string]datasourceSchema.Attribute{
									"action_name": datasourceSchema.StringAttribute{
										Description: "The name of the action of the runbook process that consumes the Git resource.",
										Computed:    true,
									},
									"git_resource_reference_name": datasourceSchema.StringAttribute{
										Description: "The name of the Git resource reference the action consumes.",
										Computed:    true,
									},
									"git_ref": datasourceSchema.StringAttribute{
										Description: "The Git reference Octopus resolved for the Git resource.",
										Computed:    true,
									},
									"git_commit": datasourceSchema.StringAttribute{
										Description: "The Git commit Octopus resolved for the Git resource.",
										Computed:    true,
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

// RunbookSnapshotSelectedPackageObjectType is the attribute type of a single
// element of the selected_packages list carried by a runbook snapshot.
func RunbookSnapshotSelectedPackageObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"action_name":            types.StringType,
		"package_reference_name": types.StringType,
		"step_name":              types.StringType,
		"version":                types.StringType,
	}
}

// RunbookSnapshotObjectType is the attribute type of a single element of the
// runbook_snapshots list exposed by the data source.
func RunbookSnapshotObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                                types.StringType,
		"space_id":                          types.StringType,
		"project_id":                        types.StringType,
		"runbook_id":                        types.StringType,
		"name":                              types.StringType,
		"notes":                             types.StringType,
		"assembled":                         types.StringType,
		"frozen_runbook_process_id":         types.StringType,
		"frozen_project_variable_set_id":    types.StringType,
		"project_variable_set_snapshot_id":  types.StringType,
		"library_variable_set_snapshot_ids": types.ListType{ElemType: types.StringType},
		"selected_packages":                 types.ListType{ElemType: types.ObjectType{AttrTypes: RunbookSnapshotSelectedPackageObjectType()}},
		"selected_git_resources":            types.ListType{ElemType: types.ObjectType{AttrTypes: RunbookSnapshotSelectedGitResourceObjectType()}},
	}
}

// RunbookSnapshotSelectedGitResourceObjectType is the attribute type of a single
// element of the selected_git_resources list carried by a runbook snapshot.
func RunbookSnapshotSelectedGitResourceObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"action_name":                 types.StringType,
		"git_resource_reference_name": types.StringType,
		"git_ref":                     types.StringType,
		"git_commit":                  types.StringType,
	}
}
