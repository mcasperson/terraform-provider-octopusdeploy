package octopusdeploy

import (
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// importFromSpace takes the ID of a resource in the provider's space, or the ID
// of its space and its own ID separated by a colon. The read that follows the
// import looks in the space held by space_id, and falls back to the provider's.
func importFromSpace(d *schema.ResourceData, idLabel string, exampleID string) ([]*schema.ResourceData, error) {
	if spaceID, resourceID, hasSpace := strings.Cut(d.Id(), ":"); hasSpace {
		if spaceID == "" || resourceID == "" || strings.Contains(resourceID, ":") {
			return nil, fmt.Errorf("incorrect import identifier %q: expected %s or SpaceId:%s (e.g. %s or Spaces-2:%s)", d.Id(), idLabel, idLabel, exampleID, exampleID)
		}
		if err := d.Set("space_id", spaceID); err != nil {
			return nil, err
		}
		d.SetId(resourceID)
	}

	return []*schema.ResourceData{d}, nil
}
