package octopusdeploy

import (
	"context"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/triggers"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceProjectScheduledTrigger() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceProjectScheduledTriggerCreate,
		CustomizeDiff: planProjectScheduledTrigger,
		DeleteContext: resourceProjectScheduledTriggerDelete,
		Description:   "This resource manages a scheduled trigger for a project or runbook in Octopus Deploy.",
		Importer:      &schema.ResourceImporter{StateContext: importProjectTrigger},
		ReadContext:   resourceProjectScheduledTriggerRead,
		Schema:        getProjectScheduledTriggerSchema(),
		UpdateContext: resourceProjectScheduledTriggerUpdate,
	}
}

func resourceProjectScheduledTriggerRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)

	scheduledTrigger, err := triggers.GetById(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "project scheduled trigger")
	}

	return diag.FromErr(setProjectScheduledTrigger(d, scheduledTrigger))
}

func resourceProjectScheduledTriggerCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)

	project, err := projects.GetByID(client, d.Get("space_id").(string), d.Get("project_id").(string))
	if err != nil {
		return diag.FromErr(err)
	}

	expandedScheduledTrigger, err := expandProjectScheduledTrigger(d, project)
	if err != nil {
		return diag.FromErr(err)
	}

	scheduledTrigger, err := triggers.Add(client, expandedScheduledTrigger)
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(scheduledTrigger.GetID())
	return diag.FromErr(setProjectScheduledTrigger(d, scheduledTrigger))
}

func resourceProjectScheduledTriggerUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)

	// Without this the planned values are written to the state when the update fails.
	d.Partial(true)

	project, err := projects.GetByID(client, d.Get("space_id").(string), d.Get("project_id").(string))
	if err != nil {
		return diag.FromErr(err)
	}

	expandedScheduledTrigger, err := expandProjectScheduledTrigger(d, project)
	if err != nil {
		return diag.FromErr(err)
	}
	expandedScheduledTrigger.ID = d.Id()

	scheduledTrigger, err := internal.UpdateProjectTrigger(client, expandedScheduledTrigger)
	if err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)
	return diag.FromErr(setProjectScheduledTrigger(d, scheduledTrigger))
}

func resourceProjectScheduledTriggerDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*client.Client)

	if err := triggers.DeleteById(client, d.Get("space_id").(string), d.Id()); err != nil {
		// A trigger that is already gone, for example with its project, is deleted.
		return errors.ProcessApiError(ctx, d, err, "project scheduled trigger")
	}

	d.SetId("")
	return nil
}
