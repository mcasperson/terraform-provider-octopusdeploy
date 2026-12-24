package octopusdeploy

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// setAttributes writes the attributes to the state and returns every failure.
// ResourceData.Set only logs a value it cannot store and leaves the attribute as it
// was, so an error that is dropped reports a refresh that did not happen.
func setAttributes(d *schema.ResourceData, attributes map[string]interface{}) error {
	var failures []error
	for _, name := range slices.Sorted(maps.Keys(attributes)) {
		if err := d.Set(name, attributes[name]); err != nil {
			failures = append(failures, fmt.Errorf("error setting %s: %w", name, err))
		}
	}
	return errors.Join(failures...)
}
