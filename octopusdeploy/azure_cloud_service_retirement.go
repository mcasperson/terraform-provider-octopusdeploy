package octopusdeploy

import (
	"context"
	"fmt"
	"go/version"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Microsoft has retired Azure Cloud Services, and Octopus followed in two steps. Since
// azureCloudServiceRetiredIn it refuses to create a target, but still updates the ones it
// holds. The upgrade to azureCloudServiceRemovedIn turned those into cloud regions.
const (
	azureCloudServiceRetiredIn = "2024.4.4851"
	azureCloudServiceRemovedIn = "2026.2.4271"
)

// planAzureCloudServiceDeploymentTarget refuses what Octopus refuses during the apply.
func planAzureCloudServiceDeploymentTarget(ctx context.Context, d *schema.ResourceDiff, m interface{}) error {
	// A replacement deletes the target before Octopus refuses to create the new one. It is
	// planned as a new target after a new space_id, and also with -replace or a taint.
	if d.Id() == "" || movesToAnotherSpace(d) {
		if err := refuseCreatingAzureCloudService(d.Id(), m); err != nil {
			return err
		}
	}
	// An update of a target that is a cloud region now is not refused here, but during the
	// apply. A destroy makes this plan as well, and an error would block it.
	return planTenantScope(ctx, d, m)
}

func refuseCreatingAzureCloudService(replacedID string, m interface{}) error {
	octopus, ok := m.(*client.Client)
	if !ok || octopus == nil {
		return nil
	}
	root, err := client.GetServerRoot(octopus)
	if err != nil || root == nil || createsAzureCloudServices(root.Version) {
		// Octopus gives the reason during the apply when the version is not known.
		return nil
	}
	consequence := "Remove the resource from the configuration, or use another kind of deployment target. If the plan replaces an existing target, that one would be deleted and could not be created again. If this stops \"terraform destroy\", add -refresh=false to it"
	if replacedID != "" {
		consequence = fmt.Sprintf("A new space_id replaces the target, so %s would be deleted and could not be created again", replacedID)
	}
	return fmt.Errorf("Octopus %s cannot create Azure cloud service deployment targets, because Microsoft has retired Azure Cloud Services. %s", root.Version, consequence)
}

// createsAzureCloudServices also answers true for a version it cannot read. A build
// without a version (0.0.0-local) is taken for a new one, as in the rest of the provider.
func createsAzureCloudServices(serverVersion string) bool {
	number, _, _ := strings.Cut(serverVersion, "-")
	number, _, _ = strings.Cut(number, "+")
	if number == "0.0.0" || !version.IsValid("go"+number) {
		return number != "0.0.0"
	}
	return version.Compare("go"+number, "go"+azureCloudServiceRetiredIn) < 0
}

func isCloudRegion(target *machines.DeploymentTarget) bool {
	return target.Endpoint != nil && target.Endpoint.GetCommunicationStyle() == "None"
}

// isConvertedCloudService says whether Octopus holds a cloud region for a target that this
// resource created or imported as a cloud service. An import has no name in its state.
func isConvertedCloudService(d *schema.ResourceData, target *machines.DeploymentTarget) bool {
	return d.Get("cloud_service_name").(string) != "" && isCloudRegion(target)
}

func describeConvertedCloudService(id string) string {
	return fmt.Sprintf("Octopus %s removed Azure cloud service deployment targets, and the upgrade turned %s into a cloud region. This resource can only delete it. "+
		"To keep the target, import %s as octopusdeploy_cloud_region_deployment_target, and take this resource out of the state with a removed block (destroy = false) or with \"terraform state rm\". "+
		"Only removing the resource from the configuration deletes the target in Octopus.", azureCloudServiceRemovedIn, id, id)
}

func warnAboutConvertedCloudService(id string) diag.Diagnostics {
	return diag.Diagnostics{{
		Severity: diag.Warning,
		Summary:  "The Azure cloud service deployment target is now a cloud region",
		Detail:   describeConvertedCloudService(id),
	}}
}
