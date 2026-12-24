package octopusdeploy

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// importProjectTrigger takes the ID of a trigger in the provider's space, or the
// ID of its space and its own ID separated by a colon.
func importProjectTrigger(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	if spaceID, triggerID, hasSpace := strings.Cut(d.Id(), ":"); hasSpace {
		if spaceID == "" || triggerID == "" || strings.Contains(triggerID, ":") {
			return nil, fmt.Errorf("incorrect import identifier %q: expected TriggerId or SpaceId:TriggerId (e.g. ProjectTriggers-1 or Spaces-2:ProjectTriggers-1)", d.Id())
		}
		if err := d.Set("space_id", spaceID); err != nil {
			return nil, err
		}
		d.SetId(triggerID)
	}

	return []*schema.ResourceData{d}, nil
}
