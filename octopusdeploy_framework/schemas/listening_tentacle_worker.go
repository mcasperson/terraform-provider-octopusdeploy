package schemas

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type ListeningTentacleWorkerSchema struct{}

func (m ListeningTentacleWorkerSchema) GetResourceSchema() resourceSchema.Schema {
	name := GetNameResourceSchema(true).(resourceSchema.StringAttribute)
	name.Description = "The name of this resource. Octopus trims the surrounding whitespace from it and refuses a blank, over-long or reserved (`all`) name, and names are unique within a space ignoring case, so the provider refuses a padded, blank, over-long or reserved name while planning."
	name.Validators = append(name.Validators, listeningTentacleWorkerNameValidator{})

	spaceID := GetSpaceIdResourceSchema("Listening tentacle worker").(resourceSchema.StringAttribute)
	spaceID.Description = "The space ID associated with this Listening tentacle worker. Octopus cannot move a worker to another space, so changing it replaces the worker."
	spaceID.PlanModifiers = append(spaceID.PlanModifiers, stringplanmodifier.RequiresReplace())

	thumbprint := GetRequiredStringResourceSchema("The X509 certificate thumbprint that securely identifies the Tentacle")
	thumbprint.Description = "The X509 certificate thumbprint that securely identifies the Tentacle. Octopus requires a non-empty value of hexadecimal characters, checked before it trims the value, so surrounding whitespace is refused as well."
	thumbprint.Validators = append(thumbprint.Validators, listeningTentacleThumbprintValidator{})

	return resourceSchema.Schema{
		Description: "This resource manages a listening tentacle worker in Octopus Deploy.",
		Attributes: map[string]resourceSchema.Attribute{
			"id":                GetIdResourceSchema(),
			"name":              name,
			"space_id":          spaceID,
			"is_disabled":       GetOptionalBooleanResourceAttribute("When disabled, worker will not be included in any deployments", false),
			"machine_policy_id": GetRequiredStringResourceSchema("Select the machine policy"),
			"uri": resourceSchema.StringAttribute{
				Description: "The network address at which the Tentacle can be reached, for example `https://tentacle.example.com:10933/`. Octopus requires an HTTPS address and answers it in its normalised form, such as with a slash after the port; a configured value that only differs in that way is kept as written. An address with a non-https scheme, an empty host or a port above 65535 makes Octopus fail with an internal error, so the provider refuses it while planning.",
				Required:    true,
				Validators:  []validator.String{listeningTentacleURIValidator{}},
			},
			"thumbprint": thumbprint,
			"proxy_id":   GetOptionalStringResourceSchema("Specify the connection type for the Tentacle: direct(when not set) or via a proxy server."),
			"worker_pool_ids": resourceSchema.SetAttribute{
				ElementType: types.StringType,
				Description: "Select at least one worker pool for the worker",
				Required:    true,
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					noNullElementsValidator{},
				},
			},
		},
	}
}

func (m ListeningTentacleWorkerSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{}
}

var _ EntitySchema = ListeningTentacleWorkerSchema{}

type ListeningTentacleWorkerResourceModel struct {
	Name            types.String `tfsdk:"name"`
	SpaceID         types.String `tfsdk:"space_id"`
	IsDisabled      types.Bool   `tfsdk:"is_disabled"`
	WorkerPoolIDs   types.Set    `tfsdk:"worker_pool_ids"`
	MachinePolicyID types.String `tfsdk:"machine_policy_id"`
	Uri             types.String `tfsdk:"uri"`
	Thumbprint      types.String `tfsdk:"thumbprint"`
	ProxyID         types.String `tfsdk:"proxy_id"`

	ResourceModel
}
