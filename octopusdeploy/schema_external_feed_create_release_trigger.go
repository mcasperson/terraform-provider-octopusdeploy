package octopusdeploy

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func getExternalFeedCreateReleaseTriggerSchema() map[string]*schema.Schema {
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
			DiffSuppressFunc: suppressCaseDifference,
			ForceNew:         true,
			Optional:         true,
			Description:      "The ID of the space that holds the project. Defaults to the space the provider is configured for. Changing it replaces the trigger.",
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
		"channel_id": {
			Description:      "The ID of the channel in which the release will be created if the action type is CreateRelease. A channel can have only one external feed trigger.",
			DiffSuppressFunc: suppressCaseDifference,
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
		},
		"package": {
			Description: "List of referenced packages that will cause the trigger to fire. New versions of any of the packages you select will trigger release creation. The trigger only fires for a package whose step is enabled, runs in the trigger's channel, and still has the package reference; a trigger that watches no packages never fires.",
			Optional:    true,
			Type:        schema.TypeList,
			Elem:        &schema.Resource{Schema: getDeploymentActionSlugPackageSchema()},
		},
		"primary_package": {
			Description: "List of deployment actions for which the primary packages will cause the trigger to fire. New versions of any of the packages you select will trigger release creation. The trigger only fires for a package whose step is enabled, runs in the trigger's channel, and still has the package reference; a trigger that watches no packages never fires.",
			Optional:    true,
			Type:        schema.TypeList,
			Elem:        &schema.Resource{Schema: getDeploymentActionSlugPrimaryPackageSchema()},
		},
		"is_disabled": {
			Description: "Disables the trigger from being run when set.",
			Optional:    true,
			Default:     false,
			Type:        schema.TypeBool,
		},
	}
}

// suppressCaseDifference ignores a difference in case only. Octopus looks an ID up
// ignoring its case and answers it in its own, which would otherwise be a change on
// every plan.
func suppressCaseDifference(_, oldValue, newValue string, _ *schema.ResourceData) bool {
	return strings.EqualFold(oldValue, newValue)
}

// suppressSurroundingWhiteSpace ignores white space that Octopus removes.
func suppressSurroundingWhiteSpace(_, oldValue, newValue string, _ *schema.ResourceData) bool {
	return strings.TrimSpace(oldValue) == strings.TrimSpace(newValue)
}

// refuseRepeatedTriggerPackages refuses a package that is listed twice. Octopus
// keeps one of them, so the configuration would be a change on every plan.
func refuseRepeatedTriggerPackages(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
	config := d.GetRawConfig()
	if config.IsNull() || !config.IsKnown() {
		return nil
	}

	seen := map[string]bool{}
	for _, block := range []string{"primary_package", "package"} {
		blocks := config.GetAttr(block)
		if blocks.IsNull() || !blocks.IsKnown() {
			continue
		}
		for _, element := range blocks.AsValueSlice() {
			if !element.IsWhollyKnown() {
				continue
			}
			slug, reference := element.GetAttr("deployment_action_slug"), ""
			if slug.IsNull() {
				continue
			}
			if block == "package" {
				value := element.GetAttr("package_reference")
				if value.IsNull() {
					continue
				}
				reference = value.AsString()
			}

			// Octopus compares package references ignoring their case.
			key := slug.AsString() + "\x00" + strings.ToLower(reference)
			if seen[key] {
				if block == "primary_package" {
					return fmt.Errorf("primary_package lists the step %q more than once", slug.AsString())
				}
				return fmt.Errorf("package lists the package %q of the step %q more than once", reference, slug.AsString())
			}
			seen[key] = true
		}
	}
	return nil
}
