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

func resourceExternalFeedCreateReleaseTrigger() *schema.Resource {
	return &schema.Resource{
		CustomizeDiff: refuseRepeatedTriggerPackages,
		CreateContext: resourceExternalFeedCreateReleaseTriggerCreate,
		DeleteContext: resourceExternalFeedCreateReleaseTriggerDelete,
		Description:   "This resource manages External feed triggers (release creation type) in Octopus Deploy.",
		Importer:      &schema.ResourceImporter{StateContext: resourceExternalFeedCreateReleaseTriggerImport},
		ReadContext:   resourceExternalFeedCreateReleaseTriggerRead,
		Schema:        getExternalFeedCreateReleaseTriggerSchema(),
		UpdateContext: resourceExternalFeedCreateReleaseTriggerUpdate,
	}
}

func buildExternalFeedCreateReleaseTriggerResource(d *schema.ResourceData, client *client.Client) (*triggers.ProjectTrigger, error) {
	name := d.Get("name").(string)
	spaceId := d.Get("space_id").(string)
	projectId := d.Get("project_id").(string)
	channelId := d.Get("channel_id").(string)

	isDisabled := false
	if v, ok := d.GetOk("is_disabled"); ok {
		isDisabled = v.(bool)
	}

	flattenedPackages := d.Get("package")
	packages := expandDeploymentActionSlugPackages(flattenedPackages)

	flattenedPrimaryPackages := d.Get("primary_package")
	primaryPackages := expandDeploymentActionSlugPrimaryPackages(flattenedPrimaryPackages)

	packages = append(packages, primaryPackages...)

	action := actions.NewCreateReleaseAction(channelId)
	filter := filters.NewFeedTriggerFilter(packages)

	project, err := projects.GetByID(client, spaceId, projectId)
	if err != nil {
		return nil, err
	}

	createReleaseTrigger := triggers.NewProjectTrigger(name, "", isDisabled, project, action, filter)

	return createReleaseTrigger, nil
}

func resourceExternalFeedCreateReleaseTriggerCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)

	projectTrigger, err := buildExternalFeedCreateReleaseTriggerResource(d, client)
	if err != nil {
		return diag.FromErr(err)
	}

	createdTrigger, err := triggers.Add(client, projectTrigger)
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(createdTrigger.GetID())
	return diag.FromErr(setExternalFeedCreateReleaseTrigger(d, createdTrigger))
}

func resourceExternalFeedCreateReleaseTriggerRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)

	projectTrigger, err := triggers.GetById(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "external feed create release trigger")
	}

	return diag.FromErr(setExternalFeedCreateReleaseTrigger(d, projectTrigger))
}

func resourceExternalFeedCreateReleaseTriggerUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	projectTrigger, err := buildExternalFeedCreateReleaseTriggerResource(d, client)
	if err != nil {
		return diag.FromErr(err)
	}
	projectTrigger.ID = d.Id() // set ID so Octopus API knows which project trigger to update

	updatedTrigger, err := triggers.Update(client, projectTrigger)
	if err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)
	return diag.FromErr(setExternalFeedCreateReleaseTrigger(d, updatedTrigger))
}

func resourceExternalFeedCreateReleaseTriggerDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)

	if err := triggers.DeleteById(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A trigger that is already gone, for example with its project, is deleted.
		return errors.ProcessApiError(ctx, d, err, "external feed create release trigger")
	}

	d.SetId("")
	return nil
}

// resourceExternalFeedCreateReleaseTriggerImport takes the ID of a trigger in the
// provider's space, or the ID of its space and its own ID separated by a colon.
func resourceExternalFeedCreateReleaseTriggerImport(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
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

// setExternalFeedCreateReleaseTrigger writes what Octopus answered to the state.
// Every kind of trigger lives in one collection, so an imported ID can name a
// trigger of another kind.
func setExternalFeedCreateReleaseTrigger(d *schema.ResourceData, projectTrigger *triggers.ProjectTrigger) error {
	filter, ok := projectTrigger.Filter.(*filters.FeedTriggerFilter)
	if !ok {
		return fmt.Errorf("project trigger %s in space %s is not an external feed trigger", projectTrigger.GetID(), projectTrigger.SpaceID)
	}
	action, ok := projectTrigger.Action.(*actions.CreateReleaseAction)
	if !ok {
		return fmt.Errorf("the external feed trigger %s in space %s does not create a release, which this resource cannot manage", projectTrigger.GetID(), projectTrigger.SpaceID)
	}

	for key, value := range map[string]interface{}{
		"name":            projectTrigger.Name,
		"space_id":        projectTrigger.SpaceID,
		"project_id":      projectTrigger.ProjectID,
		"is_disabled":     projectTrigger.IsDisabled,
		"channel_id":      action.ChannelID,
		"package":         flattenDeploymentActionSlugPackages(filter.Packages),
		"primary_package": flattenDeploymentActionSlugPrimaryPackages(filter.Packages),
	} {
		if err := d.Set(key, value); err != nil {
			return fmt.Errorf("error setting %s: %w", key, err)
		}
	}
	return nil
}
