package octopusdeploy

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// The offline package drop target is a folder that Octopus drops the packages of a
// release into. Octopus does not health check it, and the encryption password of the
// drop is write-only, so the guards below deal with what the write replaces and with
// what the plan can already know.

// planOfflinePackageDropDeploymentTarget adds what only fits the offline package drop
// target to the tenant scope plan of the family.
func planOfflinePackageDropDeploymentTarget(ctx context.Context, d *schema.ResourceDiff, _ interface{}) error {
	if err := planTenantScope(ctx, d, nil); err != nil {
		return err
	}

	// A destination block without a type is refused by Octopus during the apply, and
	// the validator of the attribute does not run for a value the configuration does
	// not name, so the plan carries the refusal.
	destination := configuredValue(d.GetRawConfig(), "destination")
	if destination.IsKnown() && !destination.IsNull() && destination.LengthInt() > 0 {
		for _, element := range destination.AsValueSlice() {
			if !element.Type().HasAttribute("destination_type") {
				continue
			}
			destinationType := element.GetAttr("destination_type")
			if destinationType.IsKnown() && (destinationType.IsNull() || strings.TrimSpace(destinationType.AsString()) == "") {
				return fmt.Errorf("the destination block must name a destination_type: Octopus refuses a destination without a type. Use \"Artifact\" for the artifact repository of the release, or \"FileSystem\" for a drop folder")
			}
		}
	}

	if d.Id() != "" {
		return nil
	}

	// Octopus refuses to create a target without an encryption password.
	password := configuredValue(d.GetRawConfig(), "sensitive_variables_encryption_password")
	if password.IsKnown() && !password.IsNull() && strings.TrimSpace(password.AsString()) == "" {
		return fmt.Errorf("sensitive_variables_encryption_password is required: Octopus will not create an offline package drop target without an encryption password")
	}

	return nil
}

// keepUnnamedOfflinePackageDropValues replaces what the configuration does not name
// with what Octopus holds now. A write replaces the whole target: a destination the
// configuration leaves out would be answered with the Artifact default, losing the drop
// folder, and a write without an encryption password is refused.
func keepUnnamedOfflinePackageDropValues(config cty.Value, password string, target *machines.DeploymentTarget, current *machines.DeploymentTarget) error {
	held, err := internal.AsEndpoint[*machines.OfflinePackageDropEndpoint](current.GetID(), current.Endpoint)
	if err != nil {
		return err
	}

	keepUnnamedTargetValues(config, target, current)

	endpoint, ok := target.Endpoint.(*machines.OfflinePackageDropEndpoint)
	if !ok {
		return fmt.Errorf("the deployment target %s does not have an offline package drop endpoint", target.GetID())
	}

	if configuredValue(config, "destination").IsNull() {
		endpoint.Destination = held.Destination
	}

	// A password of only white space is refused by Octopus as a replacement, so it
	// keeps the stored password as well. A target that never had one keeps having none.
	if strings.TrimSpace(password) == "" {
		endpoint.SensitiveVariablesEncryptionPassword = &core.SensitiveValue{HasValue: true}
	}

	return nil
}

// validateOfflinePackageDropDestinationType refuses what Octopus refuses, or answers in
// a spelling the configuration does not use, so the plan never carries a difference it
// cannot remove.
func validateOfflinePackageDropDestinationType(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	if !ok {
		return nil
	}

	switch text {
	case "Artifact", "FileSystem":
		return nil
	case "":
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "The destination type is required",
			Detail:        "Octopus refuses a destination without a type. Use \"Artifact\" for the artifact repository of the release, or \"FileSystem\" for a drop folder.",
			AttributePath: path,
		}}
	default:
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "The value must be one of \"Artifact\", \"FileSystem\"",
			Detail:        fmt.Sprintf("Octopus reads the destination type ignoring case, but answers the canonical spelling, so a value like %q shows a difference on every plan. Use the canonical spelling.", text),
			AttributePath: path,
		}}
	}
}
