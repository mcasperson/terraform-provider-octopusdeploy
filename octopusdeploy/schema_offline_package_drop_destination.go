package octopusdeploy

import (
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandOfflinePackageDropDestination(values interface{}) *machines.OfflinePackageDropDestination {
	if values == nil {
		return nil
	}

	flattenedEndpoint := firstBlock(values)

	return &machines.OfflinePackageDropDestination{
		DestinationType: blockValue[string](flattenedEndpoint, "destination_type"),
		DropFolderPath:  blockValue[string](flattenedEndpoint, "drop_folder_path"),
	}
}

func flattenOfflinePackageDropDestination(offlineDropDestination *machines.OfflinePackageDropDestination) []interface{} {
	if offlineDropDestination == nil {
		return nil
	}

	return []interface{}{map[string]interface{}{
		"destination_type": offlineDropDestination.DestinationType,
		"drop_folder_path": offlineDropDestination.DropFolderPath,
	}}
}

func getOfflinePackageDropDestinationSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"destination_type": {
			Description:      "Where the packages go: `Artifact` for the artifact repository of the release, or `FileSystem` for a drop folder. Octopus reads this ignoring case, but answers the canonical spelling, so use it exactly.",
			Optional:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validateOfflinePackageDropDestinationType,
		},
		"drop_folder_path": {
			Description:      "The folder that the packages are dropped into. It is required for `FileSystem`, and Octopus removes surrounding white space from it.",
			DiffSuppressFunc: suppressSurroundingWhiteSpace,
			Optional:         true,
			Type:             schema.TypeString,
		},
	}
}
