package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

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

// platformHubFeedSlugPattern is the pattern the slug of a Platform Hub feed has
// to match, which the create and modify endpoints answer with "The slug contains
// invalid characters. It may only contain lowercase letters, '-'s, and numbers."
var platformHubFeedSlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

const PlatformHubFeedResourceDescription = "Platform Hub feed"

const (
	PlatformHubFeedResourceName   = "platform_hub_feed"
	PlatformHubFeedDataSourceName = "platform_hub_feeds"
)

// PlatformHubFeedNameMaxLength is the limit the create endpoint applies to the
// name, which it reports as "The field Name must be a string with a maximum
// length of 44." when it is exceeded.
const PlatformHubFeedNameMaxLength = 44

// PlatformHubFeedTypes are the feed types the Platform Hub endpoints create.
// Octopus answers any other value with "Unable to determine type to deserialize.
// FeedType `X` does not map to a known type.", and it leaves the built in feed
// and the Octopus Project feed out of that list because those are created for a
// space rather than for the Platform Hub.
var PlatformHubFeedTypes = []string{
	"NuGet",
	"Docker",
	"Maven",
	"GitHub",
	"Helm",
	"OciRegistry",
	"AwsElasticContainerRegistry",
	"S3",
	"AzureContainerRegistry",
	"GoogleContainerRegistry",
	"ArtifactoryGeneric",
	"Npm",
	"GcsStorage",
	"PyPi",
}

type PlatformHubFeedResourceModel struct {
	Name                              types.String                                    `tfsdk:"name"`
	Slug                              types.String                                    `tfsdk:"slug"`
	FeedType                          types.String                                    `tfsdk:"feed_type"`
	FeedUri                           types.String                                    `tfsdk:"feed_uri"`
	Username                          types.String                                    `tfsdk:"username"`
	Password                          types.String                                    `tfsdk:"password"`
	PackageAcquisitionLocationOptions types.List                                      `tfsdk:"package_acquisition_location_options"`
	DownloadAttempts                  types.Int64                                     `tfsdk:"download_attempts"`
	DownloadRetryBackoffSeconds       types.Int64                                     `tfsdk:"download_retry_backoff_seconds"`
	ApiVersion                        types.String                                    `tfsdk:"api_version"`
	RegistryPath                      types.String                                    `tfsdk:"registry_path"`
	AccessKey                         types.String                                    `tfsdk:"access_key"`
	SecretKey                         types.String                                    `tfsdk:"secret_key"`
	Region                            types.String                                    `tfsdk:"region"`
	UseMachineCredentials             types.Bool                                      `tfsdk:"use_machine_credentials"`
	EnhancedMode                      types.Bool                                      `tfsdk:"enhanced_mode"`
	LayoutRegex                       types.String                                    `tfsdk:"layout_regex"`
	Repository                        types.String                                    `tfsdk:"repository"`
	Project                           types.String                                    `tfsdk:"project"`
	UseServiceAccountKey              types.Bool                                      `tfsdk:"use_service_account_key"`
	ServiceAccountJsonKey             types.String                                    `tfsdk:"service_account_json_key"`
	OidcAuthentication                *PlatformHubFeedOidcAuthenticationResourceModel `tfsdk:"oidc_authentication"`

	ResourceModel
}

// PlatformHubFeedOidcAuthenticationResourceModel is the workload identity
// configuration of the feed types that authenticate with it. Octopus ignores the
// properties that belong to another feed type, so a configuration names only the
// ones its feed type reads: role_arn and session_duration for an elastic
// container registry, client_id and tenant_id for a container registry in Azure,
// and audience with subject_keys for all of them.
type PlatformHubFeedOidcAuthenticationResourceModel struct {
	Audience        types.String `tfsdk:"audience"`
	SessionDuration types.String `tfsdk:"session_duration"`
	RoleArn         types.String `tfsdk:"role_arn"`
	ClientId        types.String `tfsdk:"client_id"`
	TenantId        types.String `tfsdk:"tenant_id"`
	SubjectKeys     types.List   `tfsdk:"subject_keys"`
}

type PlatformHubFeedsDataSourceModel struct {
	ID               types.String `tfsdk:"id"`
	IDs              types.List   `tfsdk:"ids"`
	Name             types.String `tfsdk:"name"`
	PartialName      types.String `tfsdk:"partial_name"`
	FeedTypes        types.List   `tfsdk:"feed_types"`
	Skip             types.Int64  `tfsdk:"skip"`
	Take             types.Int64  `tfsdk:"take"`
	PlatformHubFeeds types.List   `tfsdk:"platform_hub_feeds"`
}

type PlatformHubFeedSchema struct{}

var _ EntitySchema = PlatformHubFeedSchema{}

func (s PlatformHubFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(PlatformHubFeedResourceDescription) + " A Platform Hub feed is system wide, so it is shared by every space rather than belonging to one. The attributes of this resource are the union of the attributes of every feed type Octopus creates in the Platform Hub; a feed type reads the attributes that apply to it and ignores the rest.",
		Attributes: map[string]resourceSchema.Attribute{
			"access_key": resourceSchema.StringAttribute{
				Description: "The AWS access key of this " + PlatformHubFeedResourceDescription + ", which an S3 bucket or an elastic container registry authenticates with.",
				Optional:    true,
			},
			"api_version": resourceSchema.StringAttribute{
				Description: "The API version this " + PlatformHubFeedResourceDescription + " requests from a container registry in Azure.",
				Optional:    true,
			},
			"download_attempts":                    GetDownloadAttemptsResourceSchema(),
			"download_retry_backoff_seconds":       GetDownloadRetryBackoffSecondsResourceSchema(),
			"enhanced_mode":                        GetOptionalBooleanResourceAttribute("Indicates if this NuGet "+PlatformHubFeedResourceDescription+" searches the packages it holds as an enhanced NuGet V3 feed.", false),
			"feed_type":                            GetPlatformHubFeedTypeResourceSchema(),
			"feed_uri":                             GetPlatformHubFeedUriResourceSchema(),
			"id":                                   GetIdResourceSchema(),
			"layout_regex":                         GetOptionalStringResourceSchema("The regular expression that reads a package name, version and file extension out of the path of an Artifactory generic " + PlatformHubFeedResourceDescription + "."),
			"name":                                 GetPlatformHubFeedNameResourceSchema(),
			"oidc_authentication":                  GetPlatformHubFeedOidcAuthenticationResourceSchema(),
			"package_acquisition_location_options": GetPlatformHubFeedPackageAcquisitionLocationOptionsResourceSchema(),
			"password":                             GetPasswordResourceSchema(false),
			"project":                              GetOptionalStringResourceSchema("The Google Cloud project this " + PlatformHubFeedResourceDescription + " reads its storage buckets from."),
			"region":                               GetOptionalStringResourceSchema("The AWS region of this " + PlatformHubFeedResourceDescription + ", which is where an S3 bucket or an elastic container registry resides."),
			"registry_path":                        GetOptionalStringResourceSchema("The path within this container registry " + PlatformHubFeedResourceDescription + " that the repository names of a package are read from."),
			"repository":                           GetOptionalStringResourceSchema("The Artifactory repository this " + PlatformHubFeedResourceDescription + " reads its packages from."),
			"secret_key":                           GetSensitiveResourceSchema("The AWS secret key of this "+PlatformHubFeedResourceDescription+", which an S3 bucket or an elastic container registry authenticates with. Octopus never returns it, so it stays in state.", false),
			"service_account_json_key":             GetSensitiveResourceSchema("The JSON key of the Google Cloud service account this "+PlatformHubFeedResourceDescription+" authenticates with. Octopus never returns it, so it stays in state.", false),
			"slug": resourceSchema.StringAttribute{
				Description: "The slug Octopus addresses this " + PlatformHubFeedResourceDescription + " by, which may only " +
					"contain lowercase letters, numbers and dashes, and may not start or end with a dash. Octopus derives it " +
					"from the name when it is left out, and refuses a feed whose slug another Platform Hub feed already has " +
					"with \"A platform hub feed with this slug already exists. Please choose a different slug.\", which is " +
					"only reported during an apply, because the provider cannot see the slugs of the other feeds while planning.",
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(platformHubFeedSlugPattern, "must contain only lowercase letters, numbers, and dashes, and must not start or end with a dash"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"use_machine_credentials": GetOptionalBooleanResourceAttribute("Indicates if this "+PlatformHubFeedResourceDescription+" authenticates with the AWS credentials configured on the worker that acquires the package.", false),
			"use_service_account_key": GetOptionalBooleanResourceAttribute("Indicates if this Google Cloud storage "+PlatformHubFeedResourceDescription+" authenticates with the service account named in service_account_json_key.", false),
			"username":                GetUsernameResourceSchema(false),
		},
	}
}

func (s PlatformHubFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(PlatformHubFeedResourceDescription + "s. A Platform Hub feed is system wide, so a space does not narrow them"),
		Attributes: map[string]datasourceSchema.Attribute{
			"feed_types": datasourceSchema.ListAttribute{
				Description: "A filter to search by feed type. Valid feed types are " + platformHubFeedTypesDescription() + ". Octopus answers a feed type it does not create in the Platform Hub with an empty list.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"id":  GetIdDatasourceSchema(true),
			"ids": GetQueryIDsDatasourceSchema(),
			"name": datasourceSchema.StringAttribute{
				Description: "A filter to search by the whole name of a feed. The provider applies this itself because Octopus takes the name it is given as a filter rather than as the whole name of one feed.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"platform_hub_feeds": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about existing Platform Hub feeds.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"access_key": datasourceSchema.StringAttribute{
							Description: "The AWS access key the feed authenticates with.",
							Computed:    true,
						},
						"api_version": datasourceSchema.StringAttribute{
							Description: "The API version the feed requests from a container registry in Azure.",
							Computed:    true,
						},
						"download_attempts": datasourceSchema.Int64Attribute{
							Description: "The number of times a deployment should attempt to download a package from the feed before failing.",
							Computed:    true,
						},
						"download_retry_backoff_seconds": datasourceSchema.Int64Attribute{
							Description: "The number of seconds applied as a linear back off between download attempts.",
							Computed:    true,
						},
						"enhanced_mode": datasourceSchema.BoolAttribute{
							Description: "Indicates if a NuGet feed searches its packages as an enhanced NuGet V3 feed.",
							Computed:    true,
						},
						"feed_type": datasourceSchema.StringAttribute{
							Description: "The type of the feed, which is one of " + platformHubFeedTypesDescription() + ".",
							Computed:    true,
						},
						"feed_uri": datasourceSchema.StringAttribute{
							Description: "The URI of the feed, which is the bucket name of an S3 feed and the project of a Google Cloud storage feed is named by project instead.",
							Computed:    true,
						},
						"id": GetIdDatasourceSchema(true),
						"layout_regex": datasourceSchema.StringAttribute{
							Description: "The regular expression that reads a package name, version and file extension out of the path of an Artifactory generic feed.",
							Computed:    true,
						},
						"name": GetReadonlyNameDatasourceSchema(),
						"oidc_authentication": datasourceSchema.SingleNestedAttribute{
							Description: "The workload identity configuration of the feed, which is null for a feed that does not authenticate with one.",
							Computed:    true,
							Attributes: map[string]datasourceSchema.Attribute{
								"audience": datasourceSchema.StringAttribute{
									Description: "The audience the feed asks an identity token for.",
									Computed:    true,
								},
								"client_id": datasourceSchema.StringAttribute{
									Description: "The client ID of the application a container registry in Azure authenticates as.",
									Computed:    true,
								},
								"role_arn": datasourceSchema.StringAttribute{
									Description: "The Amazon Resource Name of the role an elastic container registry assumes.",
									Computed:    true,
								},
								"session_duration": datasourceSchema.StringAttribute{
									Description: "How long an assumed role stays valid for, which Octopus reports as an interval.",
									Computed:    true,
								},
								"subject_keys": datasourceSchema.ListAttribute{
									Description: "The keys of the claims the identity token of a deployment or a runbook run is built from.",
									Computed:    true,
									ElementType: types.StringType,
								},
								"tenant_id": datasourceSchema.StringAttribute{
									Description: "The tenant ID of the directory a container registry in Azure authenticates against.",
									Computed:    true,
								},
							},
						},
						"package_acquisition_location_options": datasourceSchema.ListAttribute{
							Description: "Where a package from the feed is acquired, which Octopus narrows to the places its feed type can acquire one.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"project": datasourceSchema.StringAttribute{
							Description: "The Google Cloud project the feed reads its storage buckets from.",
							Computed:    true,
						},
						"region": datasourceSchema.StringAttribute{
							Description: "The AWS region the feed resides in.",
							Computed:    true,
						},
						"registry_path": datasourceSchema.StringAttribute{
							Description: "The path within the container registry that the repository names of a package are read from.",
							Computed:    true,
						},
						"repository": datasourceSchema.StringAttribute{
							Description: "The Artifactory repository the feed reads its packages from.",
							Computed:    true,
						},
						"slug": datasourceSchema.StringAttribute{
							Description: "The slug Octopus addresses the feed by.",
							Computed:    true,
						},
						"use_machine_credentials": datasourceSchema.BoolAttribute{
							Description: "Indicates if the feed authenticates with the AWS credentials configured on the worker that acquires the package.",
							Computed:    true,
						},
						"use_service_account_key": datasourceSchema.BoolAttribute{
							Description: "Indicates if a Google Cloud storage feed authenticates with a service account.",
							Computed:    true,
						},
						"username": datasourceSchema.StringAttribute{
							Description: "The username the feed authenticates with.",
							Computed:    true,
						},
					},
				},
			},
			"skip": GetQuerySkipDatasourceSchema(),
			"take": GetQueryTakeDatasourceSchema(),
		},
	}
}

// PlatformHubFeedObjectType is the attribute type of a single element of the
// platform_hub_feeds list exposed by the data source. The password, the secret
// key and the service account key are left out because Octopus reports only
// whether a feed has them, never what they are.
func PlatformHubFeedObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"access_key":                           types.StringType,
		"api_version":                          types.StringType,
		"download_attempts":                    types.Int64Type,
		"download_retry_backoff_seconds":       types.Int64Type,
		"enhanced_mode":                        types.BoolType,
		"feed_type":                            types.StringType,
		"feed_uri":                             types.StringType,
		"id":                                   types.StringType,
		"layout_regex":                         types.StringType,
		"name":                                 types.StringType,
		"oidc_authentication":                  types.ObjectType{AttrTypes: PlatformHubFeedOidcAuthenticationObjectType()},
		"package_acquisition_location_options": types.ListType{ElemType: types.StringType},
		"project":                              types.StringType,
		"region":                               types.StringType,
		"registry_path":                        types.StringType,
		"repository":                           types.StringType,
		"slug":                                 types.StringType,
		"use_machine_credentials":              types.BoolType,
		"use_service_account_key":              types.BoolType,
		"username":                             types.StringType,
	}
}

func PlatformHubFeedOidcAuthenticationObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"audience":         types.StringType,
		"client_id":        types.StringType,
		"role_arn":         types.StringType,
		"session_duration": types.StringType,
		"subject_keys":     types.ListType{ElemType: types.StringType},
		"tenant_id":        types.StringType,
	}
}

func GetPlatformHubFeedTypeResourceSchema() resourceSchema.Attribute {
	return resourceSchema.StringAttribute{
		Description: "The type of this " + PlatformHubFeedResourceDescription + ", which is one of " + platformHubFeedTypesDescription() + ". Octopus refuses to change the type of a feed once it has created it, so changing this attribute replaces the feed.",
		Required:    true,
		Validators: []validator.String{
			stringvalidator.OneOf(PlatformHubFeedTypes...),
		},
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.RequiresReplace(),
		},
	}
}

// GetPlatformHubFeedUriResourceSchema is the address of the feed. It is optional
// because a Google Cloud storage feed names its project instead, while Octopus
// requires it for the other types and answers without it with "The FeedUri field
// is required.".
func GetPlatformHubFeedUriResourceSchema() resourceSchema.Attribute {
	return resourceSchema.StringAttribute{
		Description: "The URI of this " + PlatformHubFeedResourceDescription + ", which is required by every feed type except a Google Cloud storage bucket. Octopus reads it as a URI, so it must name a scheme, except for an S3 bucket, which names the bucket itself, an OCI registry, whose URI must start with `oci://`, and an elastic container registry, which is addressed by its region.",
		Optional:    true,
		Validators: []validator.String{
			stringvalidator.LengthAtLeast(1),
		},
	}
}

// GetPlatformHubFeedPackageAcquisitionLocationOptionsResourceSchema reports the
// places a package from the feed may be acquired. It is read only because the
// Platform Hub feed endpoints ignore what they are given for it and answer with
// the places the feed type supports: a Helm chart repository is always answered
// with `ExecutionTarget`, `Server` and `NotAcquired`, while a Docker registry is
// answered with `ExecutionTarget` and `NotAcquired`.
func GetPlatformHubFeedPackageAcquisitionLocationOptionsResourceSchema() resourceSchema.Attribute {
	return resourceSchema.ListAttribute{
		Description: "The places a package from this " + PlatformHubFeedResourceDescription + " may be acquired, which Octopus reports for the type of the feed rather than reads from the configuration.",
		Computed:    true,
		ElementType: types.StringType,
	}
}

func GetPlatformHubFeedNameResourceSchema() resourceSchema.Attribute {
	return resourceSchema.StringAttribute{
		Description: "The name of this " + PlatformHubFeedResourceDescription + ", which is limited to " + strconv.Itoa(PlatformHubFeedNameMaxLength) +
			" characters and unique across the instance. Octopus stores the name exactly as it is written, and refuses a name " +
			"that is empty or white space only, one that holds a character a path segment may not hold (`/`, `{` or `}`), or one " +
			"that resolves to the current or a parent directory, such as `..`.",
		Required: true,
		Validators: []validator.String{
			stringvalidator.LengthAtLeast(1),
			stringvalidator.LengthAtMost(PlatformHubFeedNameMaxLength),
			platformHubFeedNameValidator{},
		},
	}
}

// platformHubFeedNameValidator mirrors the name checks the create and modify
// endpoints apply, so that a refusal Octopus only makes during an apply is made
// by the plan instead. Octopus stores a name exactly as it is written, and
// refuses a name that is empty or white space only with "The Name field is
// required.", and a name that holds a character a path segment may not - "/" and
// "{}" on a Linux server, along with the null character everywhere - or one that
// resolves to the current or a parent directory, with "Name '<name>' contains
// invalid characters.".
type platformHubFeedNameValidator struct{}

func (platformHubFeedNameValidator) Description(context.Context) string {
	return "must not be white space only, or hold a character a path segment may not"
}

func (v platformHubFeedNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (platformHubFeedNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	name := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(name) == "":
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Name", "The Name field is required.")
	case strings.ContainsAny(name, "/{}") || strings.ContainsRune(name, 0):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Name", fmt.Sprintf("Name '%s' contains invalid characters.", name))
	case strings.Contains(name, ".") && platformHubFeedNameIsAllDotsOrSpace(name):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Name", fmt.Sprintf("Name '%s' contains invalid characters.", name))
	}
}

// platformHubFeedNameIsAllDotsOrSpace reports a name that holds only dots and
// white space, which a name that resolves to the current or a parent directory
// is built from.
func platformHubFeedNameIsAllDotsOrSpace(name string) bool {
	for _, r := range name {
		if r != '.' && !unicode.IsSpace(r) {
			return false
		}
	}

	return true
}

func GetPlatformHubFeedOidcAuthenticationResourceSchema() resourceSchema.Attribute {
	return resourceSchema.SingleNestedAttribute{
		Description: "The workload identity configuration of this " + PlatformHubFeedResourceDescription + ", which the feed types that authenticate with a workload identity read. Octopus ignores the properties its feed type does not use.",
		Optional:    true,
		Attributes: map[string]resourceSchema.Attribute{
			"audience": resourceSchema.StringAttribute{
				Description: "The audience this " + PlatformHubFeedResourceDescription + " asks an identity token for.",
				Optional:    true,
			},
			"client_id": resourceSchema.StringAttribute{
				Description: "The client ID of the application a container registry in Azure authenticates as.",
				Optional:    true,
			},
			"role_arn": resourceSchema.StringAttribute{
				Description: "The Amazon Resource Name of the role an elastic container registry assumes.",
				Optional:    true,
			},
			"session_duration": resourceSchema.StringAttribute{
				Description: "How long an assumed role stays valid for, written as an interval such as `01:00:00`.",
				Optional:    true,
			},
			"subject_keys": GetOidcSubjectKeysSchema("The keys of the claims the identity token of a deployment or a runbook run is built from. Valid options are `space`, `feed`, `project` and `tenant`.", false),
			"tenant_id": resourceSchema.StringAttribute{
				Description: "The tenant ID of the directory a container registry in Azure authenticates against.",
				Optional:    true,
			},
		},
	}
}

// platformHubFeedTypesDescription renders the feed types Octopus creates in the
// Platform Hub so that they are named the same way wherever they are described.
func platformHubFeedTypesDescription() string {
	description := ""
	for i, feedType := range PlatformHubFeedTypes {
		if i > 0 {
			if i == len(PlatformHubFeedTypes)-1 {
				description += " or "
			} else {
				description += ", "
			}
		}

		description += "`" + feedType + "`"
	}

	return description
}
