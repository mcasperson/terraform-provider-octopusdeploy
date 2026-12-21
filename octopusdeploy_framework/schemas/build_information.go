package schemas

import (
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

// "build information" has no plural of its own, so the description reads as a
// countable record, which is what one of these documents is, and the data source
// shares the name of the resource, as the space resource and data source do.
const (
	BuildInformationResourceDescription = "build information record"

	BuildInformationResourceName   = "build_information"
	BuildInformationDataSourceName = "build_information"
)

type BuildInformationCommitModel struct {
	Comment types.String `tfsdk:"comment"`
	ID      types.String `tfsdk:"id"`
	LinkURL types.String `tfsdk:"link_url"`
}

type BuildInformationWorkItemModel struct {
	Description types.String `tfsdk:"description"`
	ID          types.String `tfsdk:"id"`
	LinkURL     types.String `tfsdk:"link_url"`
	Source      types.String `tfsdk:"source"`
}

type BuildInformationResourceModel struct {
	PackageID             types.String `tfsdk:"package_id"`
	Version               types.String `tfsdk:"version"`
	SpaceID               types.String `tfsdk:"space_id"`
	Branch                types.String `tfsdk:"branch"`
	BuildEnvironment      types.String `tfsdk:"build_environment"`
	BuildNumber           types.String `tfsdk:"build_number"`
	BuildURL              types.String `tfsdk:"build_url"`
	Commits               types.List   `tfsdk:"commits"`
	VcsCommitNumber       types.String `tfsdk:"vcs_commit_number"`
	VcsCommitURL          types.String `tfsdk:"vcs_commit_url"`
	VcsRoot               types.String `tfsdk:"vcs_root"`
	VcsType               types.String `tfsdk:"vcs_type"`
	Created               types.String `tfsdk:"created"`
	IncompleteDataWarning types.String `tfsdk:"incomplete_data_warning"`
	IssueTrackerName      types.String `tfsdk:"issue_tracker_name"`
	WorkItems             types.List   `tfsdk:"work_items"`

	ResourceModel
}

type BuildInformationDataSourceModel struct {
	ID               types.String `tfsdk:"id"`
	IDs              types.List   `tfsdk:"ids"`
	PackageID        types.String `tfsdk:"package_id"`
	PartialName      types.String `tfsdk:"partial_name"`
	Skip             types.Int64  `tfsdk:"skip"`
	SpaceID          types.String `tfsdk:"space_id"`
	Take             types.Int64  `tfsdk:"take"`
	BuildInformation types.List   `tfsdk:"build_information"`
}

type BuildInformationSchema struct{}

var _ EntitySchema = BuildInformationSchema{}

func (b BuildInformationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(BuildInformationResourceDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"space_id": resourceSchema.StringAttribute{
				Description: "The space ID associated with this " + BuildInformationResourceDescription + ". A record belongs to one space, so changing this replaces it.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"package_id": resourceSchema.StringAttribute{
				Description: "The name of the package the record describes. Octopus identifies a build information record by its package and version together, so changing this replaces the record.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"version": resourceSchema.StringAttribute{
				Description: "The version of the package the record describes. Octopus rejects a version it cannot parse as a semantic version, and the version is part of the identity of the record, so changing this replaces the record.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"branch": resourceSchema.StringAttribute{
				Description: "The branch the package was built from.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"build_environment": resourceSchema.StringAttribute{
				Description: "The name of the build server that produced the package, which is where Octopus links the package from in the deployment UI.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"build_number": resourceSchema.StringAttribute{
				Description: "The number the build server gave the build that produced the package.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"build_url": resourceSchema.StringAttribute{
				Description: "The URL of the build that produced the package.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"vcs_type": resourceSchema.StringAttribute{
				Description: "The version control system the package came from, which decides how Octopus links the branch and the commits. Only a type Octopus has a link mapper for produces a `vcs_commit_url`.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"vcs_root": resourceSchema.StringAttribute{
				Description: "The URL of the repository the package was built from, which Octopus combines with each commit to build its `link_url`.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"vcs_commit_number": resourceSchema.StringAttribute{
				Description: "The commit the package was built from.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"commits": resourceSchema.ListNestedAttribute{
				Description: "The commits that are in the package. Octopus stores the commits exactly as they are declared here and answers with them in the same order, so declaring them in commit order keeps the list stable.",
				Optional:    true,
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"id": resourceSchema.StringAttribute{
							Description: "The ID of the commit.",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"comment": resourceSchema.StringAttribute{
							Description: "The commit message.",
							Optional:    true,
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
						"link_url": resourceSchema.StringAttribute{
							Description: "The URL Octopus links the commit to, which it builds from `vcs_root` and `vcs_type`, so it is empty when neither produces a usable link.",
							Computed:    true,
						},
					},
				},
			},
			"vcs_commit_url": resourceSchema.StringAttribute{
				Description: "The URL Octopus links the commit named by `vcs_commit_number` to, which it builds from `vcs_root` and `vcs_type`.",
				Computed:    true,
			},
			"created": resourceSchema.StringAttribute{
				Description: "The date and time the record was created, in the RFC3339 format Octopus reports it in. Octopus keeps the original value when a record is overwritten, so this does not change when the record is updated.",
				Computed:    true,
			},
			"incomplete_data_warning": resourceSchema.StringAttribute{
				Description: "The reason Octopus could not read the work items named by the commits, which it reports when an installed issue tracker fails to parse them. It is empty when every issue tracker parsed the commits or none is installed.",
				Computed:    true,
			},
			"issue_tracker_name": resourceSchema.StringAttribute{
				Description: "The issue tracker Octopus read the work items from, which is the `source` of the first work item it recognised in the commits. It is empty when the commits name no work items.",
				Computed:    true,
			},
			"work_items": resourceSchema.ListNestedAttribute{
				Description: "The work items Octopus recognised in the commits of the package. Octopus derives them from the commits through the issue trackers it has installed, so this cannot be set and is empty when no tracker recognised them.",
				Computed:    true,
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"id": resourceSchema.StringAttribute{
							Description: "The ID of the work item.",
							Computed:    true,
						},
						"link_url": resourceSchema.StringAttribute{
							Description: "The URL of the work item in the system it came from.",
							Computed:    true,
						},
						"source": resourceSchema.StringAttribute{
							Description: "The issue tracker the work item came from, which is what `issue_tracker_name` reports.",
							Computed:    true,
						},
						"description": resourceSchema.StringAttribute{
							Description: "A short description of the work item.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func (b BuildInformationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(BuildInformationResourceDescription + "s"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id":       GetIdDatasourceSchema(true),
			"ids":      GetQueryIDsDatasourceSchema(),
			"skip":     GetQuerySkipDatasourceSchema(),
			"space_id": GetSpaceIdDatasourceSchema(BuildInformationResourceDescription, false),
			"take":     GetQueryTakeDatasourceSchema(),
			"package_id": datasourceSchema.StringAttribute{
				Description: "A filter to search by the whole package ID. Octopus matches it without regard to case, and the provider applies it itself, because the endpoint answers with every version of a package rather than one record per package.",
				Optional:    true,
			},
			"partial_name": datasourceSchema.StringAttribute{
				Description: "A filter to search by part of a package ID, which Octopus matches without regard to case. Use `package_id` to match one package exactly.",
				Optional:    true,
			},
			"build_information": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about the build information records of the space.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":       GetIdDatasourceSchema(true),
						"space_id": GetSpaceIdDatasourceSchema(BuildInformationResourceDescription, true),
						"package_id": datasourceSchema.StringAttribute{
							Description: "The name of the package the record describes.",
							Computed:    true,
						},
						"version": datasourceSchema.StringAttribute{
							Description: "The version of the package the record describes.",
							Computed:    true,
						},
						"branch": datasourceSchema.StringAttribute{
							Description: "The branch the package was built from.",
							Computed:    true,
						},
						"build_environment": datasourceSchema.StringAttribute{
							Description: "The name of the build server that produced the package.",
							Computed:    true,
						},
						"build_number": datasourceSchema.StringAttribute{
							Description: "The number the build server gave the build that produced the package.",
							Computed:    true,
						},
						"build_url": datasourceSchema.StringAttribute{
							Description: "The URL of the build that produced the package.",
							Computed:    true,
						},
						"vcs_type": datasourceSchema.StringAttribute{
							Description: "The version control system the package came from.",
							Computed:    true,
						},
						"vcs_root": datasourceSchema.StringAttribute{
							Description: "The URL of the repository the package was built from.",
							Computed:    true,
						},
						"vcs_commit_number": datasourceSchema.StringAttribute{
							Description: "The commit the package was built from.",
							Computed:    true,
						},
						"vcs_commit_url": datasourceSchema.StringAttribute{
							Description: "The URL Octopus links the commit named by `vcs_commit_number` to.",
							Computed:    true,
						},
						"commits": datasourceSchema.ListNestedAttribute{
							Description: "The commits that are in the package.",
							Computed:    true,
							NestedObject: datasourceSchema.NestedAttributeObject{
								Attributes: map[string]datasourceSchema.Attribute{
									"id": datasourceSchema.StringAttribute{
										Description: "The ID of the commit.",
										Computed:    true,
									},
									"comment": datasourceSchema.StringAttribute{
										Description: "The commit message.",
										Computed:    true,
									},
									"link_url": datasourceSchema.StringAttribute{
										Description: "The URL Octopus links the commit to.",
										Computed:    true,
									},
								},
							},
						},
						"created": datasourceSchema.StringAttribute{
							Description: "The date and time the record was created, in the RFC3339 format Octopus reports it in.",
							Computed:    true,
						},
						"incomplete_data_warning": datasourceSchema.StringAttribute{
							Description: "The reason Octopus could not read the work items named by the commits.",
							Computed:    true,
						},
						"issue_tracker_name": datasourceSchema.StringAttribute{
							Description: "The issue tracker Octopus read the work items from.",
							Computed:    true,
						},
						"work_items": datasourceSchema.ListNestedAttribute{
							Description: "The work items Octopus recognised in the commits of the package.",
							Computed:    true,
							NestedObject: datasourceSchema.NestedAttributeObject{
								Attributes: map[string]datasourceSchema.Attribute{
									"id": datasourceSchema.StringAttribute{
										Description: "The ID of the work item.",
										Computed:    true,
									},
									"link_url": datasourceSchema.StringAttribute{
										Description: "The URL of the work item in the system it came from.",
										Computed:    true,
									},
									"source": datasourceSchema.StringAttribute{
										Description: "The issue tracker the work item came from.",
										Computed:    true,
									},
									"description": datasourceSchema.StringAttribute{
										Description: "A short description of the work item.",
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

// BuildInformationCommitObjectType is the attribute type of a single element of
// the commits list carried by a build information record.
func BuildInformationCommitObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"comment":  types.StringType,
		"id":       types.StringType,
		"link_url": types.StringType,
	}
}

// BuildInformationWorkItemObjectType is the attribute type of a single element
// of the work_items list carried by a build information record.
func BuildInformationWorkItemObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"description": types.StringType,
		"id":          types.StringType,
		"link_url":    types.StringType,
		"source":      types.StringType,
	}
}

// BuildInformationObjectType is the attribute type of a single element of the
// build_information list exposed by the data source.
func BuildInformationObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                      types.StringType,
		"space_id":                types.StringType,
		"package_id":              types.StringType,
		"version":                 types.StringType,
		"branch":                  types.StringType,
		"build_environment":       types.StringType,
		"build_number":            types.StringType,
		"build_url":               types.StringType,
		"commits":                 types.ListType{ElemType: types.ObjectType{AttrTypes: BuildInformationCommitObjectType()}},
		"vcs_commit_number":       types.StringType,
		"vcs_commit_url":          types.StringType,
		"vcs_root":                types.StringType,
		"vcs_type":                types.StringType,
		"created":                 types.StringType,
		"incomplete_data_warning": types.StringType,
		"issue_tracker_name":      types.StringType,
		"work_items":              types.ListType{ElemType: types.ObjectType{AttrTypes: BuildInformationWorkItemObjectType()}},
	}
}
