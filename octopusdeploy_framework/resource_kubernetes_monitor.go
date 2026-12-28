package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/kubernetesmonitors"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type kubernetesMonitorResource struct {
	*Config
}

func NewKubernetesMonitorResource() resource.Resource {
	return &kubernetesMonitorResource{}
}

func (r *kubernetesMonitorResource) Metadata(
	ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse,
) {
	resp.TypeName = util.GetTypeName(schemas.KubernetesMonitorResourceName)
}

func (r *kubernetesMonitorResource) Schema(
	ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse,
) {
	resp.Schema = schemas.KubernetesMonitorSchema{}.GetResourceSchema()
}

func (r *kubernetesMonitorResource) Configure(
	_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse,
) {
	r.Config = ResourceConfiguration(req, resp)
}

// kubernetesMonitorClaim records what one resource plan gave a machine: the installation ID it
// registers, in lower case, and whether the plan carried the state of an existing instance.
type kubernetesMonitorClaim struct {
	installation string
	hadState     bool
}

// ModifyPlan claims the machine of this resource for the run. Octopus holds at most one monitor
// per machine and a registration removes any monitor already registered for it, so two resources
// that name the same machine would delete each other's monitor on every apply, without an error,
// and never converge. A resource that is being destroyed claims nothing: moving a monitor from one
// address to another in a single apply is legitimate, because the registration of the new address
// replaces the monitor of the old one.
func (r *kubernetesMonitorResource) ModifyPlan(
	ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse,
) {
	if r.Config == nil || req.Plan.Raw.IsNull() {
		return
	}
	var config schemas.KubernetesMonitorResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || config.MachineID.IsNull() || config.MachineID.IsUnknown() {
		return
	}
	// Machine IDs are unique across spaces and compared without case, so the key is the lower-cased
	// machine ID. A replacement is planned twice - once for the instance being replaced, which
	// carries its state, and once as a fresh create, which does not - and both plans carry the same
	// configuration, so those two claims are one resource: they name the same installation ID and at
	// least one of them carries the state. Two resources that are each planned fresh, or that name
	// different installation IDs for one machine, are two monitors that would remove each other.
	key := strings.ToLower(config.MachineID.ValueString())
	value := strings.ToLower(config.InstallationID.ValueString())
	hadState := !req.State.Raw.IsNull()
	if claimedAny, found := r.Config.kubernetesMonitorClaims.LoadOrStore(key, kubernetesMonitorClaim{installation: value, hadState: hadState}); found {
		claimed := claimedAny.(kubernetesMonitorClaim)
		if claimed.installation != value || (!claimed.hadState && !hadState) {
			resp.Diagnostics.AddAttributeError(
				path.Root("machine_id"),
				"Duplicate Kubernetes monitor",
				fmt.Sprintf("Another resource in this configuration already manages the Kubernetes monitor for machine %s. "+
					"Octopus holds at most one monitor per Kubernetes Agent deployment target, and registering a monitor removes any "+
					"monitor already registered for the machine, so the two resources would replace each other on every apply. "+
					"Let one resource manage the monitor for this machine.", config.MachineID.ValueString()),
			)
		}
	}
}

func (r *kubernetesMonitorResource) Create(
	ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse,
) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	// Check Octopus server version compatibility
	resp.Diagnostics.Append(r.Config.EnsureResourceCompatibilityByVersion(schemas.KubernetesMonitorResourceName, "2025.3")...)
	if resp.Diagnostics.HasError() {
		return
	}

	var data *schemas.KubernetesMonitorResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Set space ID if not provided
	if data.SpaceID.IsNull() || data.SpaceID.IsUnknown() {
		data.SpaceID = types.StringValue(r.Config.SpaceID)
	}

	// Validate that the machine is a Kubernetes Agent deployment target
	machine, err := machines.GetByID(r.Config.Client, data.SpaceID.ValueString(), data.MachineID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to get machine", err.Error())
		return
	}

	if machine.Endpoint == nil || machine.Endpoint.GetCommunicationStyle() != "KubernetesTentacle" {
		resp.Diagnostics.AddError(
			"Invalid machine type",
			"The machine_id must reference a Kubernetes Agent deployment target. The provided machine is not a Kubernetes Agent.",
		)
		return
	}

	// The plan claims the machine when the configuration names its ID, but a target created in
	// the same run leaves it unknown while planning. Claim it here as well, before the first
	// registration removes any monitor already registered for it: a second resource that reaches
	// this point for a machine another resource of the run already claimed would replace its
	// monitor on every apply, without an error. The claim this resource's own plan stored names
	// the same installation ID, so it is not a duplicate.
	key := strings.ToLower(data.MachineID.ValueString())
	value := strings.ToLower(data.InstallationID.ValueString())
	if claimedAny, found := r.Config.kubernetesMonitorClaims.Load(key); found {
		if claimed := claimedAny.(kubernetesMonitorClaim); claimed.installation != value {
			resp.Diagnostics.AddAttributeError(
				path.Root("machine_id"),
				"Duplicate Kubernetes monitor",
				fmt.Sprintf("Another resource in this configuration already manages the Kubernetes monitor for machine %s. "+
					"Octopus holds at most one monitor per Kubernetes Agent deployment target, and registering a monitor removes any "+
					"monitor already registered for the machine, so the two resources would replace each other on every apply. "+
					"Let one resource manage the monitor for this machine.", data.MachineID.ValueString()),
			)
			return
		}
	} else {
		r.Config.kubernetesMonitorClaims.Store(key, kubernetesMonitorClaim{installation: value})
	}

	// Parse installation ID
	installationID, err := uuid.Parse(data.InstallationID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid installation ID", "The installation_id must be a valid UUID")
		return
	}

	// Create the registration command
	command := kubernetesmonitors.NewRegisterKubernetesMonitorCommand(
		&installationID,
		data.MachineID.ValueString(),
	)
	command.SpaceID = data.SpaceID.ValueString()

	if !data.PreserveAuthenticationToken.IsNull() {
		preserveToken := data.PreserveAuthenticationToken.ValueBool()
		command.PreserveAuthenticationToken = &preserveToken
	}

	// Register the Kubernetes monitor
	tflog.Info(ctx, fmt.Sprintf("Creating Kubernetes monitor with installation ID %s", installationID.String()))

	response, err := kubernetesmonitors.Register(r.Config.Client, command)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create Kubernetes monitor", err.Error())
		return
	}

	// Map the response to state
	var authToken string
	if response.AuthenticationToken != nil {
		authToken = *response.AuthenticationToken
	}

	schemas.MapFromKubernetesMonitorToState(
		data,
		&response.Resource,
		authToken,
		response.CertificateThumbprint,
	)

	tflog.Info(ctx, fmt.Sprintf("Created Kubernetes monitor with ID %s", data.ID.ValueString()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *kubernetesMonitorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var data *schemas.KubernetesMonitorResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("Reading Kubernetes monitor %s", data.ID.ValueString()))

	response, err := kubernetesmonitors.GetByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == 404 {
			tflog.Info(ctx, fmt.Sprintf("Kubernetes monitor %s not found, removing from state", data.ID.ValueString()))
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read Kubernetes monitor", err.Error())
		return
	}

	// Map to state, preserving sensitive values
	schemas.MapFromKubernetesMonitorToState(
		data,
		&response.Resource,
		data.AuthenticationToken.ValueString(),   // Preserve existing auth token
		data.CertificateThumbprint.ValueString(), // Preserve existing thumbprint
	)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *kubernetesMonitorResource) Update(
	ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse,
) {
	// Every attribute that changes what Octopus holds replaces the resource, so the only update
	// that reaches here changes preserve_authentication_token, which Octopus only reads when a
	// monitor is registered. There is no request to send: write the state back with the planned
	// preserve flag, so the change converges, and the next registration - after the monitor was
	// deleted outside Terraform, say - uses the value the configuration now holds. The computed
	// attributes stay as the state holds them: a planned unknown for one belongs to a registration
	// this update does not perform, and an unknown may not reach the state.
	var plan, state *schemas.KubernetesMonitorResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.PreserveAuthenticationToken = plan.PreserveAuthenticationToken
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *kubernetesMonitorResource) Delete(
	ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse,
) {
	internal.Mutex.Lock()
	defer internal.Mutex.Unlock()

	var data *schemas.KubernetesMonitorResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("Deleting Kubernetes monitor %s", data.ID.ValueString()))

	err := kubernetesmonitors.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if apiError, ok := err.(*core.APIError); ok && apiError.StatusCode == 404 {
			tflog.Info(ctx, fmt.Sprintf("Kubernetes monitor %s already deleted", data.ID.ValueString()))
			return
		}
		resp.Diagnostics.AddError("Failed to delete Kubernetes monitor", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("Deleted Kubernetes monitor %s", data.ID.ValueString()))
}

func (r *kubernetesMonitorResource) ImportState(
	ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse,
) {
	// The monitor can live in a space other than the one the provider is configured for, so the
	// import ID is the monitor ID, or <space-id>:<monitor ID>.
	importFromTriggerSpace(ctx, req, resp, "id", "Kubernetes monitor ID", "KubernetesMonitors-1")
}
