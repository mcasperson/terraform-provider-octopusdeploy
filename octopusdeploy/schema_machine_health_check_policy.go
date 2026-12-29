package octopusdeploy

import (
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machinepolicies"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func expandMachineHealthCheckPolicy(values interface{}) *machinepolicies.MachineHealthCheckPolicy {
	if values == nil {
		return nil
	}
	flattenedValues := values.(*schema.Set)
	if len(flattenedValues.List()) == 0 {
		return nil
	}

	flattenedMap := flattenedValues.List()[0].(map[string]interface{})

	machineHealthCheckPolicy := machinepolicies.NewMachineHealthCheckPolicy()

	if v, ok := flattenedMap["bash_health_check_policy"]; ok {
		if len(v.([]interface{})) > 0 {
			machineHealthCheckPolicy.BashHealthCheckPolicy = expandMachineScriptPolicy(v)
		}
	}

	if v, ok := flattenedMap["health_check_cron_timezone"]; ok {
		if s := v.(string); len(s) > 0 {
			machineHealthCheckPolicy.HealthCheckCronTimezone = s
		}
	}

	cron, _ := flattenedMap["health_check_cron"].(string)
	interval, _ := flattenedMap["health_check_interval"].(int)

	// The server schedules health checks from the cron expression when one is
	// set and from the interval otherwise, so both are stored and sent as
	// configured; the interval of zero is omitted from the request, which the
	// server reads as no interval-based health checks.
	machineHealthCheckPolicy.HealthCheckCron = cron
	machineHealthCheckPolicy.HealthCheckInterval = time.Duration(interval)

	if v, ok := flattenedMap["health_check_type"]; ok {
		machineHealthCheckPolicy.HealthCheckType = v.(string)
	}

	if v, ok := flattenedMap["powershell_health_check_policy"]; ok {
		if len(v.([]interface{})) > 0 {
			machineHealthCheckPolicy.PowerShellHealthCheckPolicy = expandMachineScriptPolicy(v)
		}
	}

	return machineHealthCheckPolicy
}

func flattenMachineHealthCheckPolicy(machineHealthCheckPolicy *machinepolicies.MachineHealthCheckPolicy, configuredCron string) []interface{} {
	if machineHealthCheckPolicy == nil {
		return nil
	}

	// Octopus re-spells the cron expression as it stores it, so keep the
	// configured spelling when the stored expression differs from it by case or
	// white space only rather than planning an update forever.
	healthCheckCron := machineHealthCheckPolicy.HealthCheckCron
	if configuredCron != "" && cronSpellingEquivalent(configuredCron, healthCheckCron) {
		healthCheckCron = configuredCron
	}

	return []interface{}{map[string]interface{}{
		"bash_health_check_policy":       flattenMachineScriptPolicy(machineHealthCheckPolicy.BashHealthCheckPolicy),
		"health_check_cron":              healthCheckCron,
		"health_check_cron_timezone":     machineHealthCheckPolicy.HealthCheckCronTimezone,
		"health_check_interval":          machineHealthCheckPolicy.HealthCheckInterval,
		"health_check_type":              machineHealthCheckPolicy.HealthCheckType,
		"powershell_health_check_policy": flattenMachineScriptPolicy(machineHealthCheckPolicy.PowerShellHealthCheckPolicy),
	}}
}

func getMachineHealthCheckPolicySchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"bash_health_check_policy": {
			Elem:     &schema.Resource{Schema: getMachineScriptPolicySchema()},
			MaxItems: 1,
			Required: true,
			Type:     schema.TypeList,
		},
		"health_check_cron": {
			Optional: true,
			Type:     schema.TypeString,
			Description: "Cron expression that schedules the health checks. Octopus validates the expression and answers a canonical " +
				"spelling of it (month and day-of-week names in three letters, white space collapsed), which this resource keeps as " +
				"configured when only the spelling differs. Takes precedence over health_check_interval when both are set.",
		},
		"health_check_cron_timezone": {
			Default:  "UTC",
			Optional: true,
			Type:     schema.TypeString,
			Description: "Time zone the health_check_cron expression is evaluated in, for example `UTC` or `Australia/Sydney`. " +
				"Octopus validates it when health_check_cron is set. Omit the attribute to use the default of `UTC`.",
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
		},
		"health_check_interval": {
			Default:          24 * time.Hour,
			Optional:         true,
			Type:             schema.TypeInt,
			Description:      "In nanoseconds. Set to 0 to perform no automatic health checks. Ignored when health_check_cron is set.",
			ValidateDiagFunc: validation.ToDiagFunc(validation.IntAtLeast(0)),
		},
		"health_check_type": {
			Default:  "RunScript",
			Optional: true,
			Type:     schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
				"OnlyConnectivity",
				"RunScript",
			}, false)),
		},
		"powershell_health_check_policy": {
			Elem:     &schema.Resource{Schema: getMachineScriptPolicySchema()},
			MaxItems: 1,
			Required: true,
			Type:     schema.TypeList,
		},
	}
}
