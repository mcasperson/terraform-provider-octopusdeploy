package schemas

import (
	"regexp"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const ArgoCDGatewayResourceDescription = "Argo CD gateway"

const (
	ArgoCDGatewayResourceName   = "argocd_gateway"
	ArgoCDGatewayDataSourceName = "argocd_gateways"
)

// ArgoCDGatewayHealthStatuses are the values the health_status property of a
// gateway takes. Octopus maintains them with its own health check, which is why
// the property is read only.
var ArgoCDGatewayHealthStatuses = []string{
	"Unknown",
	"Healthy",
	"ArgoCDConnectionIssues",
	"Unavailable",
}

type ArgoCDGatewayInstallDetailsModel struct {
	ArgoCDVersion       types.String `tfsdk:"argocd_version"`
	GatewayVersion      types.String `tfsdk:"gateway_version"`
	HelmChartVersion    types.String `tfsdk:"helm_chart_version"`
	HelmReleaseName     types.String `tfsdk:"helm_release_name"`
	KubernetesNamespace types.String `tfsdk:"kubernetes_namespace"`
}

type ArgoCDGatewayResourceModel struct {
	AuthenticationToken         types.String `tfsdk:"authentication_token"`
	CertificateThumbprint       types.String `tfsdk:"certificate_thumbprint"`
	ClientID                    types.String `tfsdk:"client_id"`
	EnvironmentIDs              types.Set    `tfsdk:"environment_ids"`
	HealthCheckServerTaskID     types.String `tfsdk:"health_check_server_task_id"`
	HealthLastChecked           types.String `tfsdk:"health_last_checked"`
	HealthStatus                types.String `tfsdk:"health_status"`
	InstallDetails              types.Object `tfsdk:"install_details"`
	Name                        types.String `tfsdk:"name"`
	PreserveAuthenticationToken types.Bool   `tfsdk:"preserve_authentication_token"`
	SpaceID                     types.String `tfsdk:"space_id"`
	TenantIDs                   types.Set    `tfsdk:"tenant_ids"`
	WebUIURI                    types.String `tfsdk:"web_ui_uri"`

	ResourceModel
}

type ArgoCDGatewaysDataSourceModel struct {
	ID             types.String `tfsdk:"id"`
	ArgoCDGateways types.List   `tfsdk:"argocd_gateways"`
	EnvironmentIDs types.List   `tfsdk:"environment_ids"`
	HealthStatuses types.List   `tfsdk:"health_statuses"`
	IDs            types.List   `tfsdk:"ids"`
	Name           types.String `tfsdk:"name"`
	PartialName    types.String `tfsdk:"partial_name"`
	Skip           types.Int64  `tfsdk:"skip"`
	SpaceID        types.String `tfsdk:"space_id"`
	Take           types.Int64  `tfsdk:"take"`
}

// Octopus accepts a slug where it expects one of these IDs, but answers the ID.
var (
	argoCDGatewaySpaceID       = regexp.MustCompile(`^(?i:Spaces)-[0-9]+$`)
	argoCDGatewayEnvironmentID = regexp.MustCompile(`^(?i:Environments)-[0-9]+$`)
	argoCDGatewayTenantID      = regexp.MustCompile(`^(?i:Tenants)-[0-9]+$`)
)

type ArgoCDGatewaySchema struct{}

var _ EntitySchema = ArgoCDGatewaySchema{}

func (a ArgoCDGatewaySchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(ArgoCDGatewayResourceDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"name": resourceSchema.StringAttribute{
				Description: "The name of the gateway, which is unique in its space. At most 200 characters.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.UTF8LengthBetween(1, 200),
					stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "must not be blank"),
				},
			},
			"space_id": resourceSchema.StringAttribute{
				Description:   "The space ID associated with this " + ArgoCDGatewayResourceDescription + ". Defaults to the space the provider is configured for. Octopus holds a gateway in one space, so changing this removes the registration and registers the installation in the other space. When no other space registers the same `client_id`, Octopus removes the authentication token as well and hands out a new one, whatever `preserve_authentication_token` says.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{stringvalidator.RegexMatches(argoCDGatewaySpaceID, "must be the ID of a space, such as Spaces-1")},
				PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
			},
			"client_id": resourceSchema.StringAttribute{
				Description: "The identity the gateway installation presents to Octopus when it connects over gRPC. Octopus stores this as the ID of a gRPC client, which it creates during registration; the Argo CD gateway installation is configured with the same value, so changing it here disconnects the gateway and replaces the registration. Upper and lower case are the same.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(uuidRegex, "must be a valid UUID"),
				},
			},
			"environment_ids": util.ResourceSet(types.StringType).
				Description("The IDs of the environments this gateway can deploy to. **A gateway without environments can deploy to every environment of the space**, so an empty set does not disable a gateway but opens it. Leaving this attribute out keeps the environments the gateway already has, which is none for a new gateway. Octopus also removes an environment from the gateway when the environment is deleted, and deleting the last one opens the gateway. The provider gives a warning whenever a gateway is created without environments or loses all of them. Every environment must belong to the same space as the gateway - Octopus rejects one it cannot see in that space with `An environment '…' was not found`. Slugs are not accepted. The order is not significant.").
				Optional().
				Computed().
				PlanModifiers(
					// Leaving the attribute out of the configuration keeps the
					// environments the gateway already has; the modify endpoint
					// replaces them with whatever it is sent, so an unknown plan
					// value would otherwise be answered as an empty set, which
					// opens the gateway to every environment.
					setplanmodifier.UseNonNullStateForUnknown(),
				).
				Validators(noNullElementsValidator{}, setvalidator.ValueStringsAre(stringvalidator.RegexMatches(argoCDGatewayEnvironmentID, "must be the ID of an environment, such as Environments-1. Use the id of an octopusdeploy_environment"))).
				Build(),
			"tenant_ids": util.ResourceSet(types.StringType).
				Description("The IDs of the tenants this gateway is restricted to. A gateway without tenants serves every tenant. Leaving this attribute out keeps the tenants the gateway already has. Octopus only accepts tenants while a gateway is being registered, so changing them replaces the gateway, which gives it a new authentication token. With `preserve_authentication_token = true` the gateway is registered again in place instead: it gets a new `id` and keeps its token. The order is not significant, and slugs are not accepted.").
				Optional().
				Computed().
				// Whether a change replaces the gateway depends on
				// preserve_authentication_token, see ModifyPlan of the resource.
				PlanModifiers(setplanmodifier.UseNonNullStateForUnknown()).
				Validators(noNullElementsValidator{}, setvalidator.ValueStringsAre(stringvalidator.RegexMatches(argoCDGatewayTenantID, "must be the ID of a tenant, such as Tenants-1. Use the id of an octopusdeploy_tenant"))).
				Build(),
			"web_ui_uri": resourceSchema.StringAttribute{
				Description: "The URL of the Argo CD web interface this gateway fronts, which Octopus links to from its own user interface. It must be an `http` or `https` URL of at most 512 characters, and cannot contain a user name or password.",
				Optional:    true,
				Validators:  []validator.String{webURLValidator{maxLength: 512}},
			},
			"health_status": resourceSchema.StringAttribute{
				Description: "How Octopus currently sees the gateway. Valid values are `Unknown`, `Healthy`, `ArgoCDConnectionIssues` or `Unavailable`. Octopus maintains this with its own health check, so it is read only; a gateway whose installation has never connected is reported as `Unavailable`.",
				Computed:    true,
			},
			"health_last_checked": resourceSchema.StringAttribute{
				Description: "The date and time Octopus last ran the health check for this gateway. It is null until the first check runs.",
				Computed:    true,
			},
			"health_check_server_task_id": resourceSchema.StringAttribute{
				Description: "The ID of the Octopus task that ran the most recent health check for this gateway. It is null until Octopus queues the first check, and the task it names has usually finished by the time it is read.",
				Computed:    true,
			},
			"install_details": resourceSchema.SingleNestedAttribute{
				Description: "The versions Octopus recorded the first time the gateway installation connected to it. It is null until the gateway connects.",
				Computed:    true,
				Attributes: map[string]resourceSchema.Attribute{
					"gateway_version": resourceSchema.StringAttribute{
						Description: "The version of the Argo CD gateway that is installed.",
						Computed:    true,
					},
					"helm_chart_version": resourceSchema.StringAttribute{
						Description: "The version of the gateway Helm chart that was installed.",
						Computed:    true,
					},
					"helm_release_name": resourceSchema.StringAttribute{
						Description: "The name of the Helm release holding the gateway.",
						Computed:    true,
					},
					"kubernetes_namespace": resourceSchema.StringAttribute{
						Description: "The Kubernetes namespace the gateway is installed into.",
						Computed:    true,
					},
					"argocd_version": resourceSchema.StringAttribute{
						Description: "The version of the Argo CD instance the gateway is connected to. It is null while the gateway has no connection to Argo CD.",
						Computed:    true,
					},
				},
			},
			"authentication_token": resourceSchema.StringAttribute{
				Description: "The secret the gateway installation authenticates to Octopus with. Octopus returns it when the gateway is registered and never again, so it is null for a gateway that was imported, and for one that was created with `preserve_authentication_token` for a client ID Octopus already knew. The value is no longer valid once the same `client_id` is registered elsewhere without `preserve_authentication_token`.",
				Computed:    true,
				Sensitive:   true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"certificate_thumbprint": resourceSchema.StringAttribute{
				Description: "The thumbprint of the certificate the gateway uses to verify its connection to the Octopus server.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"preserve_authentication_token": resourceSchema.BoolAttribute{
				Description: "Whether registering the gateway keeps the authentication token that Octopus already holds for the `client_id`. Octopus holds one token for a client ID and shares it between spaces, so this is what lets the same gateway be registered in more than one space. When this is not `true`, registering a client ID that Octopus already knows replaces its token, which disconnects an installation that uses the old one; the provider gives a warning when that happens. It also decides how a change of `tenant_ids` is made. Changing only this attribute does not register the gateway again, and leaves its token alone.",
				Optional:    true,
			},
		},
	}
}

func (a ArgoCDGatewaySchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(ArgoCDGatewayResourceDescription + "s"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id":           GetIdDatasourceSchema(true),
			"ids":          GetQueryIDsDatasourceSchema(),
			"name":         GetQueryNameDatasourceSchema(),
			"partial_name": GetQueryPartialNameDatasourceSchema(),
			"skip":         GetQuerySkipDatasourceSchema(),
			"space_id":     GetSpaceIdDatasourceSchema(ArgoCDGatewayResourceDescription, false),
			"take":         GetQueryTakeDatasourceSchema(),
			"environment_ids": datasourceSchema.ListAttribute{
				Description: "A filter to search by a list of environment IDs, returning only the gateways scoped to those environments.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"health_statuses": datasourceSchema.ListAttribute{
				Description: "A filter to search by a list of health statuses. Valid values are `Unknown`, `Healthy`, `ArgoCDConnectionIssues` and `Unavailable`.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"argocd_gateways": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about existing Argo CD gateways.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id":       GetIdDatasourceSchema(true),
						"name":     GetReadonlyNameDatasourceSchema(),
						"space_id": GetSpaceIdDatasourceSchema(ArgoCDGatewayResourceDescription, true),
						"client_id": datasourceSchema.StringAttribute{
							Description: "The identity the gateway installation presents to Octopus when it connects over gRPC.",
							Computed:    true,
						},
						"environment_ids": datasourceSchema.ListAttribute{
							Description: "The IDs of the environments this gateway can deploy to. A gateway without environments can deploy to every environment of the space.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"tenant_ids": datasourceSchema.ListAttribute{
							Description: "The IDs of the tenants this gateway is restricted to. A gateway without tenants serves every tenant.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"web_ui_uri": datasourceSchema.StringAttribute{
							Description: "The URI of the Argo CD web interface this gateway fronts.",
							Computed:    true,
						},
						"application_count": datasourceSchema.Int64Attribute{
							Description: "The number of Argo CD applications Octopus has seen on this gateway.",
							Computed:    true,
						},
						"health_status": datasourceSchema.StringAttribute{
							Description: "How Octopus currently sees the gateway.",
							Computed:    true,
						},
						"health_last_checked": datasourceSchema.StringAttribute{
							Description: "The date and time Octopus last ran the health check for this gateway.",
							Computed:    true,
						},
						"health_check_server_task_id": datasourceSchema.StringAttribute{
							Description: "The ID of the Octopus task running the health check for this gateway.",
							Computed:    true,
						},
						"install_details": datasourceSchema.SingleNestedAttribute{
							Description: "The versions Octopus recorded the first time the gateway installation connected to it. It is null until the gateway connects.",
							Computed:    true,
							Attributes: map[string]datasourceSchema.Attribute{
								"gateway_version": datasourceSchema.StringAttribute{
									Description: "The version of the Argo CD gateway that is installed.",
									Computed:    true,
								},
								"helm_chart_version": datasourceSchema.StringAttribute{
									Description: "The version of the gateway Helm chart that was installed.",
									Computed:    true,
								},
								"helm_release_name": datasourceSchema.StringAttribute{
									Description: "The name of the Helm release holding the gateway.",
									Computed:    true,
								},
								"kubernetes_namespace": datasourceSchema.StringAttribute{
									Description: "The Kubernetes namespace the gateway is installed into.",
									Computed:    true,
								},
								"argocd_version": datasourceSchema.StringAttribute{
									Description: "The version of the Argo CD instance the gateway is connected to.",
									Computed:    true,
								},
							},
						},
					},
				},
			},
		},
	}
}

// ArgoCDGatewayInstallDetailsObjectType is the attribute type of the
// install_details attribute, which both the resource and the data source hold.
func ArgoCDGatewayInstallDetailsObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"argocd_version":       types.StringType,
		"gateway_version":      types.StringType,
		"helm_chart_version":   types.StringType,
		"helm_release_name":    types.StringType,
		"kubernetes_namespace": types.StringType,
	}
}

// ArgoCDGatewayObjectType is the attribute type of a single element of the
// argocd_gateways list exposed by the data source.
func ArgoCDGatewayObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                          types.StringType,
		"application_count":           types.Int64Type,
		"client_id":                   types.StringType,
		"environment_ids":             types.ListType{ElemType: types.StringType},
		"health_check_server_task_id": types.StringType,
		"health_last_checked":         types.StringType,
		"health_status":               types.StringType,
		"install_details":             types.ObjectType{AttrTypes: ArgoCDGatewayInstallDetailsObjectType()},
		"name":                        types.StringType,
		"space_id":                    types.StringType,
		"tenant_ids":                  types.ListType{ElemType: types.StringType},
		"web_ui_uri":                  types.StringType,
	}
}
