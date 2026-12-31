package octopusdeploy

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var deploymentTargetTriggerSpaceIDPattern = regexp.MustCompile(`(?i)^spaces-[0-9]+$`)
var deploymentTargetTriggerProjectIDPattern = regexp.MustCompile(`(?i)^projects-[0-9]+$`)
var deploymentTargetTriggerEnvironmentIDPattern = regexp.MustCompile(`(?i)^environments-[0-9]+$`)

// validateDeploymentTargetTriggerName mirrors Octopus, which refuses a name that
// is blank after trimming or longer than 200 characters (counted before trimming).
func validateDeploymentTargetTriggerName(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	if !ok || strings.TrimSpace(text) == "" {
		return diag.Diagnostics{{Severity: diag.Error, Summary: "The name must not be blank", AttributePath: path, Detail: "Octopus refuses a name that is blank after trimming."}}
	}
	if len(text) > 200 {
		return diag.Diagnostics{{Severity: diag.Error, Summary: fmt.Sprintf("The name is longer than 200 characters: %q", text), AttributePath: path, Detail: "Octopus refuses a project trigger name longer than 200 characters."}}
	}
	return nil
}

func validateDeploymentTargetTriggerID(pattern *regexp.Regexp, label string) func(interface{}, cty.Path) diag.Diagnostics {
	return func(value interface{}, path cty.Path) diag.Diagnostics {
		text, ok := value.(string)
		if !ok || text == "" || pattern.MatchString(text) {
			return nil
		}
		return diag.Diagnostics{{Severity: diag.Error, Summary: fmt.Sprintf("The %s is not an ID: %q", label, text), AttributePath: path, Detail: "Octopus identifies this as <prefix>-<number>, in any case."}}
	}
}

func getProjectDeploymentTargetTriggerSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"name": {
			Description:      "The name of the trigger. Octopus removes white space around it.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validateDeploymentTargetTriggerName,
		},
		"space_id": {
			Computed:         true,
			Description:      "The ID of the space that holds the project. Defaults to the space the provider is configured for. Changing it replaces the trigger.",
			DiffSuppressFunc: suppressCaseDifference,
			ForceNew:         true,
			Optional:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validateDeploymentTargetTriggerID(deploymentTargetTriggerSpaceIDPattern, "space_id"),
		},
		"project_id": {
			Description:      "The ID of the project to attach the trigger. Changing it replaces the trigger, because Octopus can't move a trigger to another project.",
			DiffSuppressFunc: suppressCaseDifference,
			ForceNew:         true,
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validateDeploymentTargetTriggerID(deploymentTargetTriggerProjectIDPattern, "project_id"),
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
				ValidateDiagFunc: validation.AllDiag(
					validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
					validateDeploymentTargetTriggerID(deploymentTargetTriggerEnvironmentIDPattern, "environment_id"),
				),
			},
			Optional: true,
			Type:     schema.TypeList,
		},
	}
}
