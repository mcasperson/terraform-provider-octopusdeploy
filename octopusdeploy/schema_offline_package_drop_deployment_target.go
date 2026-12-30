package octopusdeploy

import (
	"context"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandOfflinePackageDropDeploymentTarget(d *schema.ResourceData) *machines.DeploymentTarget {
	endpoint := machines.NewOfflinePackageDropEndpoint()

	if v, ok := d.GetOk("applications_directory"); ok {
		endpoint.ApplicationsDirectory = v.(string)
	}

	if v, ok := d.GetOk("destination"); ok {
		endpoint.Destination = expandOfflinePackageDropDestination(v)
	}

	if v, ok := d.GetOk("sensitive_variables_encryption_password"); ok {
		endpoint.SensitiveVariablesEncryptionPassword = core.NewSensitiveValue(v.(string))
	}

	if v, ok := d.GetOk("working_directory"); ok {
		endpoint.WorkingDirectory = v.(string)
	}

	deploymentTarget := expandDeploymentTarget(d)
	deploymentTarget.Endpoint = endpoint
	return deploymentTarget
}

func flattenOfflinePackageDropDeploymentTarget(deploymentTarget *machines.DeploymentTarget) map[string]interface{} {
	if deploymentTarget == nil {
		return nil
	}

	flattenedDeploymentTarget := flattenDeploymentTarget(deploymentTarget)
	endpointResource := endpointResourceOrEmpty(deploymentTarget.Endpoint)
	flattenedDeploymentTarget["applications_directory"] = endpointResource.ApplicationsDirectory
	flattenedDeploymentTarget["destination"] = flattenOfflinePackageDropDestination(endpointResource.Destination)
	flattenedDeploymentTarget["working_directory"] = endpointResource.WorkingDirectory
	return flattenedDeploymentTarget
}

func getOfflinePackageDropDeploymentTargetDataSchema() map[string]*schema.Schema {
	dataSchema := getOfflinePackageDropDeploymentTargetSchema()
	delete(dataSchema, "sensitive_variables_encryption_password")
	setDataSchema(&dataSchema)

	deploymentTargetDataSchema := getDeploymentTargetDataSchema()

	deploymentTargetDataSchema["offline_package_drop_deployment_targets"] = &schema.Schema{
		Computed:    true,
		Description: "A list of offline package drop deployment targets that match the filter(s).",
		Elem:        &schema.Resource{Schema: dataSchema},
		Optional:    false,
		Type:        schema.TypeList,
	}

	delete(deploymentTargetDataSchema, "communication_styles")
	delete(deploymentTargetDataSchema, "deployment_targets")
	deploymentTargetDataSchema["id"] = getDataSchemaID()

	return deploymentTargetDataSchema
}

func getOfflinePackageDropDeploymentTargetSchema() map[string]*schema.Schema {
	offlinePackageDropDeploymentTargetSchema := getDeploymentTargetSchema()

	offlinePackageDropDeploymentTargetSchema["applications_directory"] = &schema.Schema{
		Description: "The directory that the applications of a release are dropped into on the target. Octopus removes surrounding white space and refuses an empty value.",
		Required:    true,
		Type:        schema.TypeString,
	}

	offlinePackageDropDeploymentTargetSchema["destination"] = &schema.Schema{
		Computed:    true,
		Description: "Where the packages of a release are dropped. `FileSystem` drops them into `drop_folder_path`, and `Artifact` is the default of a target that names no block. A write replaces the destination, so a target that leaves the block out keeps the destination Octopus holds, and a new one gets the `Artifact` default.",
		Elem:        &schema.Resource{Schema: getOfflinePackageDropDestinationSchema()},
		Optional:    true,
		MaxItems:    1,
		Type:        schema.TypeList,
	}

	offlinePackageDropDeploymentTargetSchema["working_directory"] = &schema.Schema{
		Description: "The working directory of the steps that run for the target. Octopus removes surrounding white space and refuses an empty value.",
		Required:    true,
		Type:        schema.TypeString,
	}

	offlinePackageDropDeploymentTargetSchema["sensitive_variables_encryption_password"] = &schema.Schema{
		Description: "The password used to encrypt the sensitive variables of the offline package drop. This value is write-only: Octopus never returns it. A create must name it. On an update, leaving it out, or giving it as an empty value, keeps the password Octopus holds, and naming a new one changes it; Octopus refuses to remove a password.",
		Optional:    true,
		Sensitive:   true,
		Type:        schema.TypeString,
	}

	return offlinePackageDropDeploymentTargetSchema
}

// getOfflinePackageDropDeploymentTargetResourceSchema adds what only makes sense for a
// configuration to the schema that the data source uses as well.
func getOfflinePackageDropDeploymentTargetResourceSchema() map[string]*schema.Schema {
	attributes := getOfflinePackageDropDeploymentTargetSchema()
	guardDeploymentTargetSchema(attributes)

	// Octopus trims the directories as it stores them, so a padded value would show a
	// difference on every plan.
	for _, name := range []string{"applications_directory", "working_directory"} {
		attributes[name].DiffSuppressFunc = suppressSurroundingWhiteSpace
		attributes[name].ValidateDiagFunc = refuseBlankText
	}

	return attributes
}

func setOfflinePackageDropDeploymentTarget(ctx context.Context, d *schema.ResourceData, deploymentTarget *machines.DeploymentTarget) error {
	endpointResource, err := deploymentTargetEndpoint[*machines.OfflinePackageDropEndpoint](deploymentTarget)
	if err != nil {
		return err
	}

	if err := d.Set("applications_directory", endpointResource.ApplicationsDirectory); err != nil {
		return err
	}

	if err := d.Set("destination", flattenOfflinePackageDropDestination(endpointResource.Destination)); err != nil {
		return fmt.Errorf("error setting destination: %s", err)
	}

	if err := d.Set("working_directory", endpointResource.WorkingDirectory); err != nil {
		return err
	}

	return setDeploymentTargetKeepingOrder(ctx, d, deploymentTarget)
}
