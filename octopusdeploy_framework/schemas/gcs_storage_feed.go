package schemas

import (
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type GcsStorageFeedSchema struct{}

var _ EntitySchema = GcsStorageFeedSchema{}

func (g GcsStorageFeedSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: "This resource manages a Google Cloud Storage feed in Octopus Deploy.",
		Attributes: map[string]resourceSchema.Attribute{
			"id":       GetIdResourceSchema(),
			"name":     GetNameResourceSchema(true),
			"space_id": GetFeedSpaceIdResourceSchema("GCS storage feed"),
			"use_service_account_key": resourceSchema.BoolAttribute{
				Description: "Whether to authenticate with the GCP service account key in `service_account_json_key`. " +
					"When `oidc_authentication` is set, Octopus authenticates with OIDC instead and never uses the key.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
			},
			"service_account_json_key": resourceSchema.StringAttribute{
				Description: "The content of the GCP service account JSON key. Octopus stores it and never answers it, so an import " +
					"cannot read it and a plan that holds none keeps the key Octopus already has. Required when " +
					"`use_service_account_key` is true, and not used when `oidc_authentication` is set.",
				Optional:  true,
				Sensitive: true,
			},
			"project": resourceSchema.StringAttribute{
				Description: "The GCP project ID.",
				Optional:    true,
				Validators:  []validator.String{octopusDateValidator{}},
			},
			"oidc_authentication": resourceSchema.SingleNestedAttribute{
				Description: "Authenticate with an OpenID Connect token instead of a service account key. Octopus exchanges the " +
					"token for a GCS access token at deployment time.",
				Optional: true,
				Attributes: map[string]resourceSchema.Attribute{
					"audience": resourceSchema.StringAttribute{
						Description: "The intended recipient of the OIDC token, such as `https://gcs.googleapis.com`. Octopus rewrites " +
							"an absolute URL to its `//host/path` form. A feed without an audience can never download a package.",
						Optional:  true,
						Computed:  true,
						Default:   stringdefault.StaticString(""),
						Validators: []validator.String{octopusDateValidator{}},
					},
					"subject_keys": getFeedOidcSubjectKeysSchema("Keys to include in a deployment or runbook. Octopus only uses `space` and `feed`, and ignores any other key."),
				},
			},
			"download_attempts":              GetDownloadAttemptsResourceSchema(),
			"download_retry_backoff_seconds": GetDownloadRetryBackoffSecondsResourceSchema(),
		},
	}
}

func (g GcsStorageFeedSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

type GcsStorageFeedTypeResourceModel struct {
	Name                        types.String                                            `tfsdk:"name"`
	SpaceID                     types.String                                            `tfsdk:"space_id"`
	UseServiceAccountKey        types.Bool                                              `tfsdk:"use_service_account_key"`
	ServiceAccountJsonKey       types.String                                            `tfsdk:"service_account_json_key"`
	Project                     types.String                                            `tfsdk:"project"`
	OidcAuthentication          *GoogleContainerRegistryOidcAuthenticationResourceModel `tfsdk:"oidc_authentication"`
	DownloadAttempts            types.Int64                                             `tfsdk:"download_attempts"`
	DownloadRetryBackoffSeconds types.Int64                                             `tfsdk:"download_retry_backoff_seconds"`

	ResourceModel
}
