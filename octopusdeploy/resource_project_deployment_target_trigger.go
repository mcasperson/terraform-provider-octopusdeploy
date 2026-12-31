package octopusdeploy

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/actions"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/filters"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceProjectDeploymentTargetTrigger() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceProjectDeploymentTargetTriggerCreate,
		DeleteContext: resourceProjectDeploymentTargetTriggerDelete,
		Description: "Deploys a project automatically to a deployment target when an event about that target matches the filters. " +
			"Import takes the trigger ID (for example `ProjectTriggers-123`), which the project's triggers list in Octopus returns. " +
			"For a trigger outside the provider's space, put the space ID in front of it (`Spaces-2:ProjectTriggers-123`).",
		CustomizeDiff: refuseDeploymentTargetTriggerWithoutEvent,
		Importer:      &schema.ResourceImporter{StateContext: importProjectTrigger},
		ReadContext:   resourceProjectDeploymentTargetTriggerRead,
		Schema:        getProjectDeploymentTargetTriggerSchema(),
		UpdateContext: resourceProjectDeploymentTargetTriggerUpdate,
	}
}

// refuseDeploymentTargetTriggerWithoutEvent refuses a trigger with no event
// group and no event category: Octopus refuses it ("The trigger must have an
// event that it applies to.") only at apply.
func refuseDeploymentTargetTriggerWithoutEvent(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
	config := d.GetRawConfig()
	if config.IsNull() || !config.IsKnown() {
		return nil
	}
	empty := func(key string) bool {
		value := config.GetAttr(key)
		// A list that is not known yet can still name an event; the apply checks it again.
		return value.IsNull() || value.IsKnown() && value.LengthInt() == 0
	}
	if empty("event_groups") && empty("event_categories") {
		return fmt.Errorf("a deployment target trigger needs at least one event group or event category")
	}
	return nil
}

func expandDeploymentTargetTrigger(d *schema.ResourceData) (*actions.AutoDeployAction, *filters.DeploymentTargetFilter) {
	return actions.NewAutoDeployAction(d.Get("should_redeploy").(bool)),
		filters.NewDeploymentTargetFilter(
			getSliceFromTerraformTypeList(d.Get("environment_ids")),
			getSliceFromTerraformTypeList(d.Get("event_categories")),
			getSliceFromTerraformTypeList(d.Get("event_groups")),
			getSliceFromTerraformTypeList(d.Get("roles")),
		)
}

func resourceProjectDeploymentTargetTriggerCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)

	project, err := projects.GetByID(client, d.Get("space_id").(string), d.Get("project_id").(string))
	if err != nil {
		return diag.FromErr(err)
	}

	action, filter := expandDeploymentTargetTrigger(d)
	createdTrigger, err := triggers.Add(client, triggers.NewProjectTrigger(d.Get("name").(string), "", false, project, action, filter))
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(createdTrigger.GetID())
	return diag.FromErr(setProjectDeploymentTargetTrigger(d, createdTrigger))
}

func resourceProjectDeploymentTargetTriggerRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)

	projectTrigger, err := triggers.GetById(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "project deployment target trigger")
	}

	return diag.FromErr(setProjectDeploymentTargetTrigger(d, projectTrigger))
}

func resourceProjectDeploymentTargetTriggerUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	// Start from what Octopus holds: a write that does not say that the trigger is
	// disabled enables it, and this resource has no attribute for that.
	projectTrigger, err := triggers.GetById(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	projectTrigger.Name = d.Get("name").(string)
	projectTrigger.Action, projectTrigger.Filter = expandDeploymentTargetTrigger(d)

	updatedTrigger, err := triggers.Update(client, projectTrigger)
	if err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)
	return diag.FromErr(setProjectDeploymentTargetTrigger(d, updatedTrigger))
}

func resourceProjectDeploymentTargetTriggerDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)

	if err := triggers.DeleteById(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A trigger that is already gone, for example with its project, is deleted.
		return errors.ProcessApiError(ctx, d, err, "project deployment target trigger")
	}

	d.SetId("")
	return nil
}

// setProjectDeploymentTargetTrigger writes what Octopus answered to the state.
// Every kind of trigger lives in one collection, so an imported ID can name a
// trigger of another kind.
func setProjectDeploymentTargetTrigger(d *schema.ResourceData, projectTrigger *triggers.ProjectTrigger) error {
	filter, ok := projectTrigger.Filter.(*filters.DeploymentTargetFilter)
	if !ok {
		return fmt.Errorf("project trigger %s in space %s is not a deployment target trigger", projectTrigger.GetID(), projectTrigger.SpaceID)
	}
	action, ok := projectTrigger.Action.(*actions.AutoDeployAction)
	if !ok {
		return fmt.Errorf("the deployment target trigger %s in space %s does not deploy automatically, which this resource cannot manage", projectTrigger.GetID(), projectTrigger.SpaceID)
	}

	for key, value := range map[string]interface{}{
		"name":             projectTrigger.Name,
		"space_id":         projectTrigger.SpaceID,
		"project_id":       projectTrigger.ProjectID,
		"should_redeploy":  action.ShouldRedeploy,
		"environment_ids":  keepOrderOfEqualSet(d.Get("environment_ids"), filter.Environments),
		"event_categories": keepOrderOfEqualSet(d.Get("event_categories"), filter.EventCategories),
		"event_groups":     keepOrderOfEqualSet(d.Get("event_groups"), filter.EventGroups),
		"roles":            keepOrderOfEqualSet(d.Get("roles"), filter.Roles),
	} {
		if err := d.Set(key, value); err != nil {
			return fmt.Errorf("error setting %s: %w", key, err)
		}
	}
	return nil
}

// keepOrderOfEqualSet returns the current list when Octopus holds the same members.
// Octopus keeps the filters of a trigger as sets that ignore case: it answers them
// in an order of its own and without repeats, which a list shows as a change on
// every plan.
func keepOrderOfEqualSet(current interface{}, actual []string) []string {
	members := func(values []string) map[string]bool {
		set := make(map[string]bool, len(values))
		for _, value := range values {
			set[strings.ToLower(value)] = true
		}
		return set
	}

	configured := getSliceFromTerraformTypeList(current)
	currentMembers, actualMembers := members(configured), members(actual)
	if len(currentMembers) != len(actualMembers) {
		return actual
	}
	for member := range actualMembers {
		if !currentMembers[member] {
			return actual
		}
	}
	return configured
}
