package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type SSHConnectionWorkerSchema struct{}

func (m SSHConnectionWorkerSchema) GetResourceSchema() resourceSchema.Schema {
	name := GetNameResourceSchema(true).(resourceSchema.StringAttribute)
	name.Description = "The name of this resource. Octopus trims the surrounding whitespace from it and refuses a blank, over-long or reserved (`all`) name, and names are unique within a space ignoring case, so the provider refuses a padded, blank, over-long or reserved name while planning."
	name.Validators = append(name.Validators, listeningTentacleWorkerNameValidator{})

	spaceID := GetSpaceIdResourceSchema("SSH connection worker").(resourceSchema.StringAttribute)
	spaceID.Description = "The space ID associated with this SSH connection worker. Octopus cannot move a worker to another space, so changing it replaces the worker."
	spaceID.PlanModifiers = append(spaceID.PlanModifiers, stringplanmodifier.RequiresReplace())

	fingerprint := GetRequiredStringResourceSchema("The host fingerprint to be verified")
	fingerprint.Description = "The host fingerprint to be verified, at most 50 characters. Octopus trims it before storing, so surrounding whitespace is refused."
	fingerprint.Validators = append(fingerprint.Validators, sshConnectionWorkerFingerprintValidator{})

	return resourceSchema.Schema{
		Description: "This resource manages a SSH connection worker in Octopus Deploy.",
		Attributes: map[string]resourceSchema.Attribute{
			"id":                GetIdResourceSchema(),
			"space_id":          spaceID,
			"name":              name,
			"is_disabled":       GetOptionalBooleanResourceAttribute("When disabled, worker will not be included in any deployments", false),
			"machine_policy_id": GetRequiredStringResourceSchema("Select the machine policy"),
			"worker_pool_ids": resourceSchema.SetAttribute{
				ElementType: types.StringType,
				Description: "Select at least one worker pool for the worker",
				Required:    true,
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					noNullElementsValidator{},
					sshConnectionWorkerPoolIDsValidator{},
				},
			},
			"account_id": GetRequiredStringResourceSchema("Connection account"),
			"host": resourceSchema.StringAttribute{
				Description: "The hostname or IP address of the deployment target to connect to. It must not contain a protocol, port, path or surrounding whitespace; Octopus trims the host and stores hosts with a path or user name verbatim, so the provider refuses those while planning.",
				Required:    true,
				Validators:  []validator.String{sshHostValidator{}},
			},
			"port":        GetPortNumberResourceSchema(),
			"fingerprint": fingerprint,
			"proxy_id":    GetOptionalStringResourceSchema("Specify the connection type for the Tentacle: direct(when not set) or via a proxy server."),
			"dotnet_platform": resourceSchema.StringAttribute{
				Description: "NET Core platform of self-contained version of Calamari",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("linux-arm", "linux-arm64", "linux-x64", "osx-arm64", "osx-x64"),
				},
			},
		},
	}
}

func (m SSHConnectionWorkerSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

var _ EntitySchema = SSHConnectionWorkerSchema{}

type SSHConnectionWorkerResourceModel struct {
	Name            types.String `tfsdk:"name"`
	SpaceID         types.String `tfsdk:"space_id"`
	IsDisabled      types.Bool   `tfsdk:"is_disabled"`
	MachinePolicyID types.String `tfsdk:"machine_policy_id"`
	WorkerPoolIDs   types.Set    `tfsdk:"worker_pool_ids"`
	AccountId       types.String `tfsdk:"account_id"`
	Host            types.String `tfsdk:"host"`
	Port            types.Int64  `tfsdk:"port"`
	Fingerprint     types.String `tfsdk:"fingerprint"`
	ProxyID         types.String `tfsdk:"proxy_id"`
	DotnetPlatform  types.String `tfsdk:"dotnet_platform"`

	ResourceModel
}
