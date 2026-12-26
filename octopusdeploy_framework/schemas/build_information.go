package schemas

import (
	"context"
	"strings"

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

// SameBuildInformationIdentity compares package IDs and versions as Octopus does, which ignores case. Letters outside
// ASCII have to be equal, because the database and Go do not agree on their case.
func SameBuildInformationIdentity(a string, b string) bool {
	lower := func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}
	return strings.Map(lower, a) == strings.Map(lower, b)
}

func replaceOtherBuildInformationIdentity() planmodifier.String {
	const description = "Replaces the record when the package or version changes in more than its case."
	return stringplanmodifier.RequiresReplaceIf(
		func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
			resp.RequiresReplace = req.PlanValue.IsUnknown() || !SameBuildInformationIdentity(req.PlanValue.ValueString(), req.StateValue.ValueString())
		}, description, description)
}

var _ EntitySchema = BuildInformationSchema{}

func (b BuildInformationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(BuildInformationResourceDescription) + " Octopus deletes a record that no release uses after 100 days, or earlier or never for a package in the built-in feed, depending on the retention of that feed. The next apply then creates it again. Changing or deleting a record requires the `BuildInformationAdminister` permission, while creating one only requires `BuildInformationPush`.",
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"space_id": resourceSchema.StringAttribute{
				Description:   "The space ID associated with this " + BuildInformationResourceDescription + ". Defaults to the space the provider is configured for. A record belongs to one space, so changing this replaces it.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{buildInformationTextValidator{"must be a space ID", spaceIDProblem}},
				PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
			},
			"package_id": resourceSchema.StringAttribute{
				Description: "The name of the package the record describes. Octopus identifies a build information record by its package and version together, so changing this replaces the record. The pair is matched without regard to case, so a space that holds `Acme.Checkout` refuses `acme.checkout`, and changing only the case updates the record. Word characters - letters of any alphabet, digits and underscores - are the name characters, joined by `_`, `.`, `/`, `-` and `:`, so `MyPackage`, `My.Package.Sample` and `ünïcode` are valid while `My Package` and `MyPackage:` are refused. At most 450 characters.",
				Required:    true,
				Validators: []validator.String{
					buildInformationTextValidator{"must be a package ID", packageIDProblem},
				},
				PlanModifiers: []planmodifier.String{
					replaceOtherBuildInformationIdentity(),
				},
			},
			"version": resourceSchema.StringAttribute{
				Description: "The version of the package the record describes, such as `1`, `1.0`, `v1.0.0`, `1.0.0.0` or `1.0.0-beta+3`. `not-a-version`, `1.0.0-` and a version with white space are refused, so use `trimspace()` for one that comes from a file. At most 350 characters. Octopus keeps `1.0` and `1.0.0` as separate records. The version is part of the identity of the record, so changing it replaces the record, unless only the case changes.",
				Required:    true,
				Validators: []validator.String{
					buildInformationTextValidator{"must be a version", packageVersionProblem},
				},
				PlanModifiers: []planmodifier.String{
					replaceOtherBuildInformationIdentity(),
				},
			},
			"branch": resourceSchema.StringAttribute{
				Description: "The branch the package was built from. The `TFVC` link mapper will not build a commit link without it.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"build_environment": resourceSchema.StringAttribute{
				Description: "The name of the build server that produced the package, which is where Octopus links the package from in the deployment UI. Nothing checks it against a list of known servers.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"build_number": resourceSchema.StringAttribute{
				Description: "The number the build server gave the build that produced the package. Nothing checks it is a number.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"build_url": resourceSchema.StringAttribute{
				Description: "The URL of the build that produced the package. Octopus shows it as a link. A `javascript:`, `vbscript:` or `data:` address and one with a password are refused. For `vcs_type = \"TFVC\"` it is also where Octopus takes the link from: the changeset URL is everything up to the `_build` segment of this URL, so leaving it out leaves the record without links.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					buildInformationURLValidator{},
				},
			},
			"vcs_type": resourceSchema.StringAttribute{
				Description: "The version control system the package was built with. Octopus stores any value, but it has a commit link mapper for exactly two names, `Git` and `TFVC`, matched exactly - `GitHub`, `GitLab`, `Bitbucket` and a `git` written in lower case all store and leave `vcs_commit_url` and every `link_url` empty.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					vcsTypeSpelling,
				},
			},
			"vcs_root": resourceSchema.StringAttribute{
				Description: "The URL of the repository the package was built from, which Octopus combines with each commit to build its `link_url`. Everyone who can see the record, or a release that uses the package, can read it, so an address with a password is refused, as are `javascript:`, `vbscript:` and `data:` addresses. The provider sends the address without a `.git` at the end, because Octopus would otherwise remove every `.git` in it, which turns `https://www.github.com/a/b.git` into `https://wwwhub.com/a/b`. A slash at the end breaks the links. An empty root leaves the record without links. For `Git` the usual link is `<vcs_root>/commit/<commit>`, with a `git@<host>:` root taken as `https://<host>/`; a root holding `/scm/` is answered in the Bitbucket Server form `<host>/projects/<project>/repos/<repo>/commits/<commit>`, and a root whose host holds `bitbucket` as `<vcs_root>/commits/<commit>`.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					buildInformationURLValidator{repository: true},
				},
			},
			"vcs_commit_number": resourceSchema.StringAttribute{
				Description: "The commit the package was built from, which is what `vcs_commit_url` links. Nothing checks it against a repository; for `TFVC` a leading `C` is dropped from the changeset number of the link.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					commitWhiteSpace,
				},
			},
			"commits": resourceSchema.ListNestedAttribute{
				Description: "The commits that are in the package. Octopus stores the commits exactly as they are declared here and answers with them in the same order, so declaring them in commit order keeps the list stable. Nothing checks a commit ID, and the list replaces the whole list on every update, so a commit left out is gone.",
				Optional:    true,
				NestedObject: resourceSchema.NestedAttributeObject{
					Attributes: map[string]resourceSchema.Attribute{
						"id": resourceSchema.StringAttribute{
							Description: "The ID of the commit.",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
								commitWhiteSpace,
							},
						},
						"comment": resourceSchema.StringAttribute{
							Description: "The commit message. Octopus replaces a variable expression such as `#{Name}` in it when the release notes of a release include the commits, so a message can show the value of a variable that is not sensitive.",
							Optional:    true,
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
								commitVariables,
							},
						},
						"link_url": resourceSchema.StringAttribute{
							Description: "The URL Octopus links the commit to, which it builds from `vcs_root`, `vcs_type` and the commit ID, so it is empty when `vcs_type` names nothing Octopus maps or `vcs_root` is empty.",
							Computed:    true,
						},
					},
				},
			},
			"vcs_commit_url": resourceSchema.StringAttribute{
				Description: "The URL Octopus links the commit named by `vcs_commit_number` to, which it builds from `vcs_root`, `vcs_type` and that commit. It is empty when `vcs_type` is not `Git` or `TFVC`, or when `vcs_root` is empty.",
				Computed:    true,
			},
			"created": resourceSchema.StringAttribute{
				Description: "The date and time the record was created, in the RFC3339 format Octopus reports it in. Octopus keeps the original value when a record is overwritten, so this does not change when the record is updated.",
				Computed:    true,
			},
			"incomplete_data_warning": resourceSchema.StringAttribute{
				Description: "What went wrong when Octopus asked an issue tracker for the work items behind the commits. It is not stored on the record but worked out from the trackers the instance has enabled every time the record is read, so it appears and disappears as the instance is configured, and a change to it is not a change to the record. An enabled tracker that cannot be queried is reported here even when no commit names a work item - a Jira integration with no credentials answers `Username/password not configured` with a trailing newline - while a tracker that is disabled, or one that found nothing in the commits, leaves this empty.",
				Computed:    true,
			},
			"issue_tracker_name": resourceSchema.StringAttribute{
				Description: "The tracker Octopus read the work items from, which is the `source` it gave the first work item of the record. It is empty when the commits name no work items, which is the case whenever the instance has no issue tracker enabled.",
				Computed:    true,
			},
			"work_items": resourceSchema.ListNestedAttribute{
				Description: "The work items Octopus recognised in the commits of the package. It reads them out of the commit messages - and out of the branch - through the trackers the instance has enabled, and asks each tracker to describe what it recognised, so this cannot be set and is empty when no tracker is enabled or nothing was recognised. The commits are answered in the order they are declared, while the work items are sorted by their own link.",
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
				Description: "A filter to search by the whole package ID, matched without regard to case, so `acme.checkout` finds the records of `Acme.Checkout`. A package with several versions answers with one record per version. Use `partial_name` to match part of an ID.",
				Optional:    true,
			},
			"partial_name": datasourceSchema.StringAttribute{
				Description: "A filter to search by part of a package ID, which Octopus matches without regard to case. Use `package_id` to match one package exactly.",
				Optional:    true,
			},
			"build_information": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about the build information records of the space. The records come back in Octopus's own order, which `ids` filters by without reordering, so a configuration that reads a specific record out of this list should match on its `id` or `package_id` rather than on its position.",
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
							Description: "The version control system the package was built from. Octopus links the commits of a record only when this is `Git` or `TFVC`.",
							Computed:    true,
						},
						"vcs_root": datasourceSchema.StringAttribute{
							Description: "The URL of the repository the package was built from, which Octopus combines with each commit to build its `link_url`.",
							Computed:    true,
						},
						"vcs_commit_number": datasourceSchema.StringAttribute{
							Description: "The commit the package was built from.",
							Computed:    true,
						},
						"vcs_commit_url": datasourceSchema.StringAttribute{
							Description: "The URL Octopus links the commit named by `vcs_commit_number` to, which is empty when the record names a version control system Octopus does not map.",
							Computed:    true,
						},
						"commits": datasourceSchema.ListNestedAttribute{
							Description: "The commits that are in the package, in the order they were recorded.",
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
										Description: "The URL Octopus links the commit to, which is empty when the record names a version control system Octopus does not map.",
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
							Description: "What went wrong when Octopus asked an issue tracker for the work items behind the commits, worked out afresh from the trackers the instance has enabled rather than stored on the record.",
							Computed:    true,
						},
						"issue_tracker_name": datasourceSchema.StringAttribute{
							Description: "The tracker Octopus read the work items from, which is empty when the instance has no issue tracker enabled or the commits name no work items.",
							Computed:    true,
						},
						"work_items": datasourceSchema.ListNestedAttribute{
							Description: "The work items Octopus recognised in the commits of the package, which are empty until an issue tracker enabled on the instance recognises them.",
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
