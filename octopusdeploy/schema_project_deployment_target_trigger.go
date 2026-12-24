package octopusdeploy

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func getProjectDeploymentTargetTriggerSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"name": {
			Description:      "The name of the trigger. Octopus removes white space around it.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
		"space_id": {
			Computed:         true,
			Description:      "The ID of the space that holds the project. Defaults to the space the provider is configured for. Changing it replaces the trigger.",
			DiffSuppressFunc: suppressCaseDifference,
			ForceNew:         true,
			Optional:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
		"project_id": {
			Description:      "The ID of the project to attach the trigger. Changing it replaces the trigger, because Octopus can't move a trigger to another project.",
			DiffSuppressFunc: suppressCaseDifference,
			ForceNew:         true,
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
		"should_redeploy": {
			Default:     false,
			Description: "Enable to re-deploy to the deployment targets even if they are already up-to-date with the current deployment.",
			Optional:    true,
			Type:        schema.TypeBool,
		},
		"event_groups": {
			Description: "Apply event group filters to restrict which deployment targets will actually cause the trigger to fire, and consequently, which deployment targets will be automatically deployed to. Valid values are Machine, MachineCritical, MachineAvailableForDeployment, MachineUnavailableForDeployment and MachineHealthChanged. A trigger needs at least one event group or event category.",
			Elem: &schema.Schema{
				Type: schema.TypeString,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
					"Machine",
					"MachineCritical",
					"MachineAvailableForDeployment",
					"MachineUnavailableForDeployment",
					"MachineHealthChanged",
				}, false)),
			},
			Optional: true,
			Type:     schema.TypeList,
		},
		"event_categories": {
			Description: "Apply event category filters to restrict which deployment targets will actually cause the trigger to fire, and consequently, which deployment targets will be automatically deployed to. Valid values are MachineCleanupFailed, MachineAdded, MachineDeploymentRelatedPropertyWasUpdated, MachineDisabled, MachineEnabled, MachineHealthy, MachineUnavailable, MachineUnhealthy and MachineHasWarnings. A trigger needs at least one event group or event category.",
			Elem: &schema.Schema{
				Type: schema.TypeString,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
					"MachineCleanupFailed",
					"MachineAdded",
					"MachineDeploymentRelatedPropertyWasUpdated",
					"MachineDisabled",
					"MachineEnabled",
					"MachineHealthy",
					"MachineUnavailable",
					"MachineUnhealthy",
					"MachineHasWarnings",
				}, false)),
			},
			Optional: true,
			Type:     schema.TypeList,
		},
		"roles": {
			Description: "Apply event role filters to restrict which deployment targets will actually cause the trigger to fire, and consequently, which deployment targets will be automatically deployed to.",
			Elem: &schema.Schema{
				Type: schema.TypeString,
				// Octopus drops an empty entry, which would be a change on every plan.
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
			},
			Optional: true,
			Type:     schema.TypeList,
		},
		"environment_ids": {
			Description: "Apply environment id filters to restrict which deployment targets will actually cause the trigger to fire, and consequently, which deployment targets will be automatically deployed to.",
			Elem: &schema.Schema{
				Type: schema.TypeString,
				// Octopus drops an empty entry, which would be a change on every plan.
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
			},
			Optional: true,
			Type:     schema.TypeList,
		},
	}
}
