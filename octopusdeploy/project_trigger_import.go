package octopusdeploy

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// importProjectTrigger takes the ID of a trigger in the provider's space, or the
// ID of its space and its own ID separated by a colon.
func importProjectTrigger(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "TriggerId", "ProjectTriggers-1")
}
