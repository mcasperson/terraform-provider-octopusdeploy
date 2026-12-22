package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type AzureContainerRegistryFeedSchema struct{}

var _ EntitySchema = AzureContainerRegistryFeedSchema{}

func (d AzureContainerRegistryFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages Azure Container Registry feed in Octopus Deploy (alias of Docker Container Registry feed)",
		Attributes: map[string]resourceSchema.Attribute{
			"api_version": resourceSchema.StringAttribute{
				Description: "The registry API version. Octopus stores this verbatim - padding, spaces and " +
					"nonsense are all kept - and never checks it, so a wrong value only surfaces when a " +
					"step pulls an image. A registry pulled with `oidc_authentication` ignores it: Octopus " +
					"substitutes its own when it authenticates with the token.",
				Optional: true,
			},
			"download_attempts": resourceSchema.Int64Attribute{
				Default: int64default.StaticInt64(5),
				Description: "The number of times a deployment should attempt to download a package from this " +
					"feed before failing. Octopus accepts 1 to 5 inclusive, and refuses anything else with " +
					"`The field DownloadAttempts must be between 1 and 5.` It defaults to 5.",
				Optional: true,
				Computed: true,
				Validators: []validator.Int64{
					int64validator.Between(1, 5),
				},
			},
			"download_retry_backoff_seconds": resourceSchema.Int64Attribute{
				Default: int64default.StaticInt64(10),
				Description: "The number of seconds to apply as a linear back off between download attempts. " +
					"Octopus accepts 0 to 3600 inclusive, and refuses anything else with `The field " +
					"DownloadRetryBackoffSeconds must be between 0 and 3600.` It defaults to 10.",
				Optional: true,
				Computed: true,
				Validators: []validator.Int64{
					int64validator.Between(0, 3600),
				},
			},
			"feed_uri": resourceSchema.StringAttribute{
				Required: true,
				Description: "The URI of the registry. Octopus requires a non-empty valid URI, answering " +
					"`The FeedUri field is required.` and `The Feed URL must be a valid URI`. It trims this " +
					"as it stores it, so a padded URI ends with \"Provider produced inconsistent result after " +
					"apply\". Nothing contacts the registry while the feed is saved, so an unreachable URI " +
					"is stored and only fails when a step pulls an image.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"id":   GetIdResourceSchema(),
			"name": GetAzureContainerRegistryNameResourceSchema(),
			"password": resourceSchema.StringAttribute{
				Description: "The password of the registry user named by `username`. Octopus never returns a " +
					"secret, so an import has to write it back with one apply. A username and a password are " +
					"required as a pair, so a configuration naming one without the other is refused.",
				Optional:  true,
				Sensitive: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"space_id": GetSpaceIdResourceSchema("Azure container registry feed"),
			"username": resourceSchema.StringAttribute{
				Description: "The username used to authenticate with the registry, always named with " +
					"`password`. Octopus honours `oidc_authentication` only for a registry that names no " +
					"username, so the two authentication modes cannot both be configured.",
				Optional:  true,
				Sensitive: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"registry_path": resourceSchema.StringAttribute{
				Description: "A path within the registry that Octopus needs alongside `feed_uri` to locate a " +
					"package. Octopus neither validates nor trims this, so any padding is stored as written.",
				Optional: true,
			},
			"oidc_authentication": resourceSchema.SingleNestedAttribute{
				Description: "Authenticate with the OpenID Connect token Octopus mints for a deployment or a " +
					"runbook run. Octopus stores this only for a registry that names no `username`, when " +
					"creating as well as when modifying, so a configuration naming both has the block " +
					"dropped and ends with \"Provider produced inconsistent result after apply\". Switching a " +
					"registry from one mode to the other removes the attributes of the old mode in the same " +
					"apply.",
				Optional: true,
				Validators: []validator.Object{
					objectvalidator.ConflictsWith(path.MatchRoot("username")),
				},
				Attributes: map[string]resourceSchema.Attribute{
					"client_id": resourceSchema.StringAttribute{
						Description: "Unique identifier representing the application requesting authentication. " +
							"Octopus stores this without checking it against Azure, so an unknown application " +
							"only fails when a step pulls an image.",
						Optional: true,
						Computed: true,
					},
					"tenant_id": resourceSchema.StringAttribute{
						Description: "Unique identifier representing the Azure AD instance hosting the " +
							"authenticating application. Octopus stores this without checking it against " +
							"Azure, so an unknown tenant only fails when a step pulls an image.",
						Optional: true,
						Computed: true,
					},
					"audience": resourceSchema.StringAttribute{
						Description: "Audience representing the intended recipient of the OIDC token. Octopus " +
							"stores this without checking it and defaults it to empty.",
						Optional: true,
						Computed: true,
						Default:  stringdefault.StaticString(""),
					},
					"subject_keys": GetAzureContainerRegistryOidcSubjectKeysSchema(),
				},
			},
		},
	}
}

// GetAzureContainerRegistryNameResourceSchema declares the name of an Azure
// Container Registry. Octopus caps feed names at 44 characters and keeps them
// unique within a space.
func GetAzureContainerRegistryNameResourceSchema() resourceSchema.Attribute {
	return resourceSchema.StringAttribute{
		Description: "The name of this resource. Octopus caps it at 44 characters (`The field Name must be " +
			"a string with a maximum length of 44.`) and requires it to be unique in the space (`A feed " +
			"with this name already exists. Please choose a different name.`).",
		Required: true,
		Validators: []validator.String{
			stringvalidator.LengthAtLeast(1),
		},
	}
}

// GetAzureContainerRegistryOidcSubjectKeysSchema declares the subject keys of an
// Azure Container Registry. The read path always answers a list - never null -
// so the attribute has to be Computed for a configuration that leaves it out to
// plan empty rather than fail with "was null, but now cty.ListValEmpty".
func GetAzureContainerRegistryOidcSubjectKeysSchema() resourceSchema.Attribute {
	return resourceSchema.ListAttribute{
		Optional:    true,
		Computed:    true,
		ElementType: types.StringType,
		Description: "Keys to include in a deployment or runbook. Valid options are `space`, `feed`. " +
			"Octopus does not check the names it is given - a key outside that pair is stored - and answers " +
			"them in the order they were written.",
		PlanModifiers: []planmodifier.List{
			listplanmodifier.UseStateForUnknown(),
		},
	}
}

func (d AzureContainerRegistryFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

type AzureContainerRegistryFeedTypeResourceModel struct {
	APIVersion                  types.String                                           `tfsdk:"api_version"`
	DownloadAttempts            types.Int64                                            `tfsdk:"download_attempts"`
	DownloadRetryBackoffSeconds types.Int64                                            `tfsdk:"download_retry_backoff_seconds"`
	FeedUri                     types.String                                           `tfsdk:"feed_uri"`
	Name                        types.String                                           `tfsdk:"name"`
	Password                    types.String                                           `tfsdk:"password"`
	SpaceID                     types.String                                           `tfsdk:"space_id"`
	Username                    types.String                                           `tfsdk:"username"`
	RegistryPath                types.String                                           `tfsdk:"registry_path"`
	OidcAuthentication          *AzureContainerRegistryOidcAuthenticationResourceModel `tfsdk:"oidc_authentication"`

	ResourceModel
}

type AzureContainerRegistryOidcAuthenticationResourceModel struct {
	ClientId   types.String `tfsdk:"client_id"`
	TenantId   types.String `tfsdk:"tenant_id"`
	Audience   types.String `tfsdk:"audience"`
	SubjectKey types.List   `tfsdk:"subject_keys"`
}
