package octopusdeploy

import (
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/packages"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func expandDeploymentActionSlugPackages(values interface{}) []packages.DeploymentActionSlugPackage {
	if values == nil {
		return nil
	}

	actionPackages := []packages.DeploymentActionSlugPackage{}
	for _, v := range values.([]interface{}) {
		// The SDK answers nil for a block whose values are all empty.
		flattenedMap, ok := v.(map[string]interface{})
		if !ok {
			actionPackages = append(actionPackages, packages.DeploymentActionSlugPackage{})
			continue
		}
		actionPackages = append(actionPackages, packages.DeploymentActionSlugPackage{
			DeploymentActionSlug: flattenedMap["deployment_action_slug"].(string),
			PackageReference:     flattenedMap["package_reference"].(string),
		})
	}
	return actionPackages
}

func expandDeploymentActionSlugPrimaryPackages(values interface{}) []packages.DeploymentActionSlugPackage {
	if values == nil {
		return nil
	}

	actionPackages := []packages.DeploymentActionSlugPackage{}
	for _, v := range values.([]interface{}) {
		// The SDK answers nil for a block whose values are all empty.
		flattenedMap, ok := v.(map[string]interface{})
		if !ok {
			actionPackages = append(actionPackages, packages.DeploymentActionSlugPackage{})
			continue
		}
		actionPackages = append(actionPackages, packages.DeploymentActionSlugPackage{
			DeploymentActionSlug: flattenedMap["deployment_action_slug"].(string),
		})
	}
	return actionPackages
}

func flattenDeploymentActionSlugPackages(deploymentActionSlugPackages []packages.DeploymentActionSlugPackage) []interface{} {
	if len(deploymentActionSlugPackages) == 0 {
		return nil
	}

	flattenedDeploymentActionSlugPackages := []interface{}{}
	for _, v := range deploymentActionSlugPackages {
		if v.PackageReference != "" {
			flattenedDeploymentActionSlugPackage := map[string]interface{}{
				"deployment_action_slug": v.DeploymentActionSlug,
				"package_reference":      v.PackageReference,
			}
			flattenedDeploymentActionSlugPackages = append(flattenedDeploymentActionSlugPackages, flattenedDeploymentActionSlugPackage)
		}
	}
	return flattenedDeploymentActionSlugPackages
}

func flattenDeploymentActionSlugPrimaryPackages(deploymentActionSlugPackages []packages.DeploymentActionSlugPackage) []interface{} {
	if len(deploymentActionSlugPackages) == 0 {
		return nil
	}

	flattenedDeploymentActionSlugPackages := []interface{}{}
	for _, v := range deploymentActionSlugPackages {
		if v.PackageReference == "" {
			flattenedDeploymentActionSlugPackage := map[string]interface{}{
				"deployment_action_slug": v.DeploymentActionSlug,
			}
			flattenedDeploymentActionSlugPackages = append(flattenedDeploymentActionSlugPackages, flattenedDeploymentActionSlugPackage)
		}
	}
	return flattenedDeploymentActionSlugPackages
}

func getDeploymentActionSlugPackageSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"deployment_action_slug": {
			Description:      "The slug of the step that uses the package.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
		"package_reference": {
			Description:      "The name of the referenced package in the step. Use `primary_package` for the primary package of a step, which has no name.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
	}
}

func getDeploymentActionSlugPrimaryPackageSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"deployment_action_slug": {
			Description:      "The slug of the step that uses the package.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
	}
}
