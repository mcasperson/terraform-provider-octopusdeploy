package octopusdeploy

import (
	"context"
	"log"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machinepolicies"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// machinePoliciesTemplate is the path of the machine policies collection. It
// duplicates the private template of the machinepolicies package so that the
// update can be sent through newclient with an UpdateRequest, which can force a
// field that the client library omits when it is empty onto the wire.
const machinePoliciesTemplate = "/api/{spaceId}/machinepolicies{/id}{?skip,take,ids,partialName}"

func resourceMachinePolicy() *schema.Resource {
	resourceSchema := getMachinePolicySchema()
	guardMachinePolicySchema(resourceSchema)

	return &schema.Resource{
		CreateContext: resourceMachinePolicyCreate,
		CustomizeDiff: machinePackageCacheRetentionPolicyCustomizeDiff,
		DeleteContext: resourceMachinePolicyDelete,
		Description:   "This resource manages machine policies in Octopus Deploy. The default machine policy of a space cannot be deleted: destroying a resource that manages it fails, and a new policy must take its place first.",
		Importer:      getImporter(),
		ReadContext:   resourceMachinePolicyRead,
		Schema:        resourceSchema,
		UpdateContext: resourceMachinePolicyUpdate,
	}
}

func resourceMachinePolicyCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	machinePolicy := expandMachinePolicy(d)

	log.Printf("[INFO] creating machine policy: %#v", machinePolicy)

	client := m.(*client.Client)
	createdMachinePolicy, err := machinepolicies.Add(client, machinePolicy)
	if err != nil {
		return diag.FromErr(err)
	}

	// Set first, so a failure below cannot leave the created entity out of the state.
	d.SetId(createdMachinePolicy.GetID())

	if err := setMachinePolicy(ctx, d, createdMachinePolicy); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] machine policy created (%s)", d.Id())
	return nil
}

func resourceMachinePolicyDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting machine policy (%s)", d.Id())

	spaceID := d.Get("space_id").(string)
	client := m.(*client.Client)
	if err := machinepolicies.DeleteByID(client, spaceID, d.Id()); err != nil && !errors.IsNotFound(err) {
		return diag.FromErr(err)
	}

	d.SetId("")

	log.Printf("[INFO] machine policy deleted")
	return nil
}

func resourceMachinePolicyRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading machine policy (%s)", d.Id())

	spaceID := d.Get("space_id").(string)
	client := m.(*client.Client)
	machinePolicy, err := machinepolicies.GetByID(client, spaceID, d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "machine policy")
	}

	if err := setMachinePolicy(ctx, d, machinePolicy); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] machine policy read (%s)", d.Id())
	return nil
}

func resourceMachinePolicyUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating machine policy (%s)", d.Id())

	machinePolicy := expandMachinePolicy(d)
	client := m.(*client.Client)

	// go-octopusdeploy omits an empty Description from the request, and Octopus
	// keeps the stored description when the field is absent, so a configuration
	// that clears the description can never converge. Force the field onto the
	// wire in that case.
	var body any = machinePolicy
	if d.Get("description").(string) == "" {
		body = newclient.NewUpdateRequest(machinePolicy).Clear("Description")
	}

	updatedMachinePolicy, err := newclient.Update[machinepolicies.MachinePolicy](client, machinePoliciesTemplate, machinePolicy.SpaceID, machinePolicy.ID, body)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setMachinePolicy(ctx, d, updatedMachinePolicy); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] machine policy updated (%s)", d.Id())
	return nil
}
