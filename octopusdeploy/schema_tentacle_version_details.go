package octopusdeploy

import (
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandTentacleVersionDetails(values interface{}) *machines.TentacleVersionDetails {
	if values == nil {
		return nil
	}

	flattenedTentacleVersionDetails := firstBlock(values)

	version := blockValue[string](flattenedTentacleVersionDetails, "version")

	return &machines.TentacleVersionDetails{
		UpgradeLocked:    blockValue[bool](flattenedTentacleVersionDetails, "upgrade_locked"),
		UpgradeRequired:  blockValue[bool](flattenedTentacleVersionDetails, "upgrade_required"),
		UpgradeSuggested: blockValue[bool](flattenedTentacleVersionDetails, "upgrade_suggested"),
		Version:          version,
	}
}

func flattenTentacleVersionDetails(tentacleVersionDetails *machines.TentacleVersionDetails) []interface{} {
	if tentacleVersionDetails == nil {
		return nil
	}

	return []interface{}{map[string]interface{}{
		"upgrade_locked":    tentacleVersionDetails.UpgradeLocked,
		"upgrade_required":  tentacleVersionDetails.UpgradeRequired,
		"upgrade_suggested": tentacleVersionDetails.UpgradeSuggested,
		"version":           tentacleVersionDetails.Version,
	}}
}

func getTentacleVersionDetailsSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"upgrade_locked": {
			Computed: true,
			Optional: true,
			Type:     schema.TypeBool,
		},
		"upgrade_required": {
			Computed: true,
			Optional: true,
			Type:     schema.TypeBool,
		},
		"upgrade_suggested": {
			Computed: true,
			Optional: true,
			Type:     schema.TypeBool,
		},
		"version": {
			Computed: true,
			Optional: true,
			Type:     schema.TypeString,
		},
	}
}
