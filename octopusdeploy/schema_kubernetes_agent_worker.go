package octopusdeploy

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// validateKubernetesAgentWorkerName refuses what Octopus refuses during the apply
// (WorkerValidator: a name that is not blank, is not "all", and is 200 characters or
// fewer) while planning. Octopus trims the name as it stores it, so a padded name is
// not refused here; the diff suppressor of the attribute answers it as the trimmed one.
func validateKubernetesAgentWorkerName(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	if !ok {
		return nil
	}
	trimmed := strings.TrimSpace(text)
	switch {
	case trimmed == "":
		return diag.Diagnostics{{Severity: diag.Error, Summary: "The name must not be blank", AttributePath: path}}
	case strings.EqualFold(trimmed, "all"):
		return diag.Diagnostics{{Severity: diag.Error, Summary: `A worker must not be named "all"`, AttributePath: path}}
	case len(trimmed) > 200:
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "The name must be 200 characters or fewer",
			Detail:        fmt.Sprintf("Octopus refuses a worker name longer than 200 characters; the configured name has %d.", len(trimmed)),
			AttributePath: path,
		}}
	}
	return nil
}

func expandKubernetesAgentWorker(kubernetesAgent *schema.ResourceData) *machines.Worker {
	uri, _ := url.Parse(kubernetesAgent.Get("uri").(string))
	thumbprint := kubernetesAgent.Get("thumbprint").(string)

	communicationsMode := kubernetesAgent.Get("communication_mode").(string)
	upgradeLocked := kubernetesAgent.Get("upgrade_locked").(bool)
	var endpoint machines.IEndpoint = machines.NewKubernetesTentacleEndpoint(uri, thumbprint, upgradeLocked, communicationsMode, "")

	name := kubernetesAgent.Get("name").(string)
	Worker := machines.NewWorker(name, endpoint)

	Worker.IsDisabled = kubernetesAgent.Get("is_disabled").(bool)
	Worker.Thumbprint = thumbprint
	Worker.WorkerPoolIDs = getSliceFromTerraformTypeList(kubernetesAgent.Get("worker_pool_ids"))

	Worker.SpaceID = kubernetesAgent.Get("space_id").(string)

	Worker.MachinePolicyID = kubernetesAgent.Get("machine_policy_id").(string)

	return Worker
}

func flattenKubernetesAgentWorker(Worker *machines.Worker) (map[string]interface{}, error) {
	if Worker == nil {
		return nil, nil
	}

	endpoint, err := internal.AsEndpoint[*machines.KubernetesTentacleEndpoint](Worker.GetID(), Worker.Endpoint)
	if err != nil {
		return nil, err
	}
	if endpoint.TentacleEndpointConfiguration == nil {
		return nil, fmt.Errorf("Octopus answered %s with a Kubernetes agent endpoint that holds no configuration", Worker.GetID())
	}

	flattenedWorker := map[string]interface{}{}
	flattenedWorker["id"] = Worker.GetID()
	flattenedWorker["space_id"] = Worker.SpaceID
	flattenedWorker["name"] = Worker.Name
	flattenedWorker["machine_policy_id"] = Worker.MachinePolicyID
	flattenedWorker["is_disabled"] = Worker.IsDisabled

	flattenedWorker["thumbprint"] = endpoint.TentacleEndpointConfiguration.Thumbprint
	flattenedWorker["uri"] = urlString(endpoint.TentacleEndpointConfiguration.URI)
	flattenedWorker["communication_mode"] = endpoint.TentacleEndpointConfiguration.CommunicationMode
	flattenedWorker["upgrade_locked"] = endpoint.UpgradeLocked
	flattenedWorker["worker_pool_ids"] = Worker.WorkerPoolIDs

	// The agent details are only present once the agent has connected, and Octopus
	// drops them otherwise. Write empty values, so a worker that loses its details
	// does not keep the old ones in the state.
	flattenedWorker["agent_version"] = ""
	flattenedWorker["agent_tentacle_version"] = ""
	flattenedWorker["agent_upgrade_status"] = ""
	flattenedWorker["agent_helm_release_name"] = ""
	flattenedWorker["agent_kubernetes_namespace"] = ""
	if endpoint.KubernetesAgentDetails != nil {
		flattenedWorker["agent_version"] = endpoint.KubernetesAgentDetails.AgentVersion
		flattenedWorker["agent_tentacle_version"] = endpoint.KubernetesAgentDetails.TentacleVersion
		flattenedWorker["agent_upgrade_status"] = endpoint.KubernetesAgentDetails.UpgradeStatus
		flattenedWorker["agent_helm_release_name"] = endpoint.KubernetesAgentDetails.HelmReleaseName
		flattenedWorker["agent_kubernetes_namespace"] = endpoint.KubernetesAgentDetails.KubernetesNamespace
	}

	return flattenedWorker, nil
}

func getKubernetesAgentWorkerSchemaForDataSource() map[string]*schema.Schema {
	return getKubernetesAgentWorkerSchema()
}

func getKubernetesAgentWorkerSchemaForResource() map[string]*schema.Schema {
	resourceSchema := getKubernetesAgentWorkerSchema()

	// Octopus stores the URI with a lower-case host and a trailing slash, trims the
	// name, and answers the IDs in its own case, so the spellings a configuration
	// writes are answered as the values the terminal wrote.
	resourceSchema["uri"].DiffSuppressFunc = suppressPollingURIDifference
	resourceSchema["uri"].DiffSuppressOnRefresh = true
	resourceSchema["name"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	resourceSchema["machine_policy_id"].DiffSuppressFunc = suppressCaseDifference
	resourceSchema["space_id"].DiffSuppressFunc = suppressCaseDifference

	// Octopus stores worker pool membership without an ordering guarantee, and a
	// blank pool ID is refused with an internal error about Tiny types. Keep the
	// data source's positional list, but make the configurable collection a set
	// and refuse blanks while planning.
	resourceSchema["worker_pool_ids"].Type = schema.TypeSet
	resourceSchema["worker_pool_ids"].Elem.(*schema.Schema).ValidateDiagFunc = refuseBlankText
	resourceSchema["worker_pool_ids"].Description = "A set of worker pool Ids specifying the pools in which this worker belongs; Octopus does not guarantee their order."
	return resourceSchema
}

func getKubernetesAgentWorkerSchema() map[string]*schema.Schema {
	attributes := map[string]*schema.Schema{
		"id":       getIDSchema(),
		"space_id": getSpaceIDSchema(),
		"name":     getNameSchema(true),
		"communication_mode": {
			Optional:         true,
			Description:      "The communication mode used by the Kubernetes agent to communicate with Octopus Server. Currently, the only supported value is 'Polling'.",
			Type:             schema.TypeString,
			Default:          "Polling",
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"Polling"}, false)),
		},
		"machine_policy_id": {
			Description: "The ID of the machine policy that the Kubernetes agent will use. For a new worker the default machine policy is used when this is left out or empty; for an existing one the policy that Octopus holds stays, so a change made in Octopus is kept but is not shown in a plan while the attribute is left out.",
			Computed:    true,
			Optional:    true,
			Type:        schema.TypeString,
		},
		"thumbprint": {
			Description: "The thumbprint of the Kubernetes agent's certificate used by server to verify the identity of the agent. This is the same thumbprint that was used when installing the agent. Octopus only accepts the letters A to F, a to f and the numbers, and stores the casing as written.",
			Required:    true,
			Type:        schema.TypeString,
		},
		"uri": {
			Description: "The URI of the Kubernetes agent's used by the server to queue messages. This is the same subscription uri that was used when installing the agent. It has to be a polling URI that starts with \"poll\" and must not carry credentials. Octopus Server stores the URI with a lower-case host, a trailing slash and no white space around it, so the casing of the host and a missing trailing slash are not significant.",
			Required:    true,
			Type:        schema.TypeString,
		},
		"upgrade_locked": {
			Description: "If enabled the Kubernetes agent will not automatically upgrade and will stay on the currently installed version, even if the associated machine policy is configured to automatically upgrade.",
			Optional:    true,
			Default:     false,
			Type:        schema.TypeBool,
		},
		"is_disabled": {
			Description: "Whether the Kubernetes agent is disabled. If the agent is disabled, it will not be included in any deployments.",
			Optional:    true,
			Default:     false,
			Type:        schema.TypeBool,
		},
		"worker_pool_ids": {
			Description: "A list of worker pool Ids specifying the pools in which this worker belongs",
			Elem:        &schema.Schema{Type: schema.TypeString},
			MinItems:    1,
			Required:    true,
			Type:        schema.TypeList,
		},

		// Read-only Values
		"agent_version": {
			Description: "Current Helm chart version of the agent.",
			Computed:    true,
			Type:        schema.TypeString,
		},
		"agent_tentacle_version": {
			Description: "Current Tentacle version of the agent",
			Computed:    true,
			Type:        schema.TypeString,
		},
		"agent_upgrade_status": {
			Description: "Current upgrade availability status of the agent. One of 'NoUpgrades', 'UpgradeAvailable', 'UpgradeSuggested', 'UpgradeRequired'",
			Computed:    true,
			Type:        schema.TypeString,
		},
		"agent_helm_release_name": {
			Description: "Name of the Helm release that the agent belongs to.",
			Computed:    true,
			Type:        schema.TypeString,
		},
		"agent_kubernetes_namespace": {
			Description: "Name of the Kubernetes namespace where the agent is installed.",
			Computed:    true,
			Type:        schema.TypeString,
		},
	}

	// The data source shares this schema and setDataSchema clears the validators, so
	// they only ever run against a configuration.
	attributes["name"].ValidateDiagFunc = validateKubernetesAgentWorkerName
	attributes["name"].Description = "The name of this resource. Octopus trims the surrounding white space, so a padded name is stored trimmed and plans empty against the configuration. A name must not be blank, must not be \"all\", and must be 200 characters or fewer."
	attributes["thumbprint"].ValidateDiagFunc = validateThumbprint
	attributes["uri"].ValidateDiagFunc = validatePollingURI

	return attributes
}

func getKubernetesAgentWorkerDataSchema() map[string]*schema.Schema {
	dataSchema := getKubernetesAgentWorkerSchemaForDataSource()
	setDataSchema(&dataSchema)

	WorkerDataSchema := getWorkerDataSchema()
	WorkerDataSchema["kubernetes_agent_workers"] = &schema.Schema{
		Computed:    true,
		Description: "A list of kubernetes agent workers that match the filter(s).",
		Elem:        &schema.Resource{Schema: dataSchema},
		Optional:    false,
		Type:        schema.TypeList,
	}

	delete(WorkerDataSchema, "communication_styles")
	delete(WorkerDataSchema, "workers")
	WorkerDataSchema["roles"].Deprecated = "Workers have no roles, so this filter is ignored."
	WorkerDataSchema["id"] = getDataSchemaID()
	return WorkerDataSchema
}
