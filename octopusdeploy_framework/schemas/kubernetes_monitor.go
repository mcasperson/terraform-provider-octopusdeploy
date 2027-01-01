package schemas

import (
	"regexp"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/kubernetesmonitors"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const KubernetesMonitorResourceName = "kubernetes_monitor"

// KubernetesMonitorDescription describes the one-monitor-per-machine rule the server enforces by
// deleting what a registration replaces, which is why two resources cannot share a machine.
const KubernetesMonitorDescription = "Manages the Kubernetes monitor that registers a Kubernetes Agent installation with Octopus Deploy, so that the agent's live status can be shown. Octopus holds at most one monitor per Kubernetes Agent deployment target: registering a monitor removes any monitor already registered for the machine, so one machine must be managed by one resource. The authentication token is returned once, when the monitor is registered, and never again, so an imported monitor has no token in its state and the next apply writes the configured values back."

type KubernetesMonitorResourceModel struct {
	ID                          types.String `tfsdk:"id"`
	SpaceID                     types.String `tfsdk:"space_id"`
	InstallationID              types.String `tfsdk:"installation_id"`
	MachineID                   types.String `tfsdk:"machine_id"`
	AuthenticationToken         types.String `tfsdk:"authentication_token"`
	CertificateThumbprint       types.String `tfsdk:"certificate_thumbprint"`
	PreserveAuthenticationToken types.Bool   `tfsdk:"preserve_authentication_token"`
}

func (s KubernetesMonitorSchema) GetResourceSchema() schema.Schema {
	return schema.Schema{
		Description: KubernetesMonitorDescription,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The unique ID for this resource.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"space_id": schema.StringAttribute{
				Description: "The space ID associated with this resource. Octopus holds a monitor in one space and normalises the ID to its canonical spelling, so the state keeps the spelling this configuration wrote. Changing the space replaces the monitor: Octopus removes the registration and registers it in the other space.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"installation_id": schema.StringAttribute{
				Description: "A unique identifier for this Kubernetes monitor installation, chosen by the caller and used as the ID of the gRPC client Octopus holds for the agent. Octopus stores it in lower case and matches it case-insensitively, so the state keeps the spelling this configuration wrote. It must not be an ID another kind of client already uses - an Argo CD gateway, for instance - and two monitors in the same space cannot share one; monitors in different spaces can, but they then share a single authentication token, and registering one without preserve_authentication_token replaces the token the other authenticates with.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.RegexMatches(
						uuidRegex,
						"must be a valid UUID",
					),
				},
			},
			"machine_id": schema.StringAttribute{
				Description: "The ID of the Kubernetes Agent deployment target machine this monitor observes. Octopus accepts the ID in any case and answers its canonical spelling, so the state keeps the spelling this configuration wrote. Octopus holds at most one monitor per machine: registering a monitor removes any monitor already registered for the machine, so one machine must be managed by one resource, and the provider refuses a second resource for the same machine in one run.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"authentication_token": schema.StringAttribute{
				Description: "The authentication token for the Kubernetes monitor, which the agent installation presents to Octopus. Octopus generates it when the monitor is registered and returns it only in that response, so it is null for an imported monitor and for one registered with preserve_authentication_token for a client ID Octopus already knew. Store it securely: anyone holding it can report the agent's live status.",
				Computed:    true,
				Sensitive:   true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"certificate_thumbprint": schema.StringAttribute{
				Description: "The thumbprint of the certificate the agent uses to verify the Octopus server, taken from the server's gRPC certificate configuration when the monitor was registered.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"preserve_authentication_token": schema.BoolAttribute{
				Description: "Controls whether registering the monitor keeps the authentication token Octopus already holds for the installation ID. It only takes effect when the monitor is registered: when the monitor was deleted outside Terraform and this resource registers it again, true reuses the existing token so the agent installation keeps working, while false or leaving it out replaces the token. Changing this attribute does not register the monitor again and does not change its token - the change is absorbed in place - and a replacement for another attribute removes the monitor, and with it the token, before registering again, so a replacement always obtains a fresh token whatever this says.",
				Optional:    true,
			},
		},
	}
}

type KubernetesMonitorSchema struct{}

// MapFromKubernetesMonitorToState maps a Kubernetes monitor to the Terraform state
func MapFromKubernetesMonitorToState(
	data *KubernetesMonitorResourceModel, monitor *kubernetesmonitors.KubernetesMonitor,
	authToken, certThumbprint string,
) {
	// Octopus accepts these IDs in any case and answers its own spelling - the lower-case form of
	// the installation ID and the canonical spelling of the machine and space IDs - so the state
	// keeps the spelling the configuration wrote whenever the two mean the same value.
	data.ID = keepKubernetesMonitorIDCase(data.ID, monitor.ID)
	data.SpaceID = keepKubernetesMonitorIDCase(data.SpaceID, monitor.SpaceID)
	data.MachineID = keepKubernetesMonitorIDCase(data.MachineID, monitor.MachineID)

	if monitor.InstallationID != nil {
		data.InstallationID = keepKubernetesMonitorIDCase(data.InstallationID, monitor.InstallationID.String())
	}

	if authToken != "" {
		data.AuthenticationToken = types.StringValue(authToken)
	} else if data.PreserveAuthenticationToken.ValueBool() && data.AuthenticationToken.IsUnknown() {
		// When PreserveAuthenticationToken is true, we do not receive the existing auth token from server
		data.AuthenticationToken = types.StringNull()
	}

	if certThumbprint != "" {
		data.CertificateThumbprint = types.StringValue(certThumbprint)
	}

	// Note: PreserveAuthenticationToken is preserved from the existing state
	// as it's an input-only field that controls registration behavior
}

var uuidRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// keepKubernetesMonitorIDCase returns current when it differs from the ID Octopus answered only
// in case. Octopus answers the lower-case installation ID and the canonical machine and space
// IDs whatever case the registration was written in, so answering those would leave a
// configuration that used another case with a permanent diff - and, for attributes that replace
// the resource, a replacement on every apply.
func keepKubernetesMonitorIDCase(current types.String, answered string) types.String {
	if !current.IsNull() && !current.IsUnknown() && strings.EqualFold(current.ValueString(), answered) {
		return current
	}
	return types.StringValue(answered)
}
