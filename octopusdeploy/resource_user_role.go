package octopusdeploy

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/userroles"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceUserRole() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceUserRoleCreate,
		DeleteContext: resourceUserRoleDelete,
		Description:   "This resource manages user roles in Octopus Deploy.",
		Importer:      getImporter(),
		ReadContext:   resourceUserRoleRead,
		Schema:        getUserRoleSchema(),
		UpdateContext: resourceUserRoleUpdate,
	}
}

func resourceUserRoleCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	userRole := expandUserRole(d)

	log.Printf("[INFO] creating user role: %#v", userRole)

	client := m.(*client.Client)
	createdUserRole, err := userroles.Add(client, userRole)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setUserRole(ctx, d, createdUserRole); err != nil {
		return diag.FromErr(err)
	}

	d.SetId(createdUserRole.GetID())

	log.Printf("[INFO] user role created (%s)", d.Id())
	return nil
}

func resourceUserRoleDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting user role (%s)", d.Id())

	client := m.(*client.Client)
	if err := deleteUserRoleWithDeadlockRetry(ctx, func() error { return userroles.DeleteByID(client, d.Id()) }); err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")

	log.Printf("[INFO] user role deleted")
	return nil
}

// Octopus answers this when SQL Server picks the request as a deadlock victim:
// OctopusDbContext surfaces EF Core's "likely due to a transient failure"
// InvalidOperationException, and the request's transaction is rolled back.
// Terraform deletes sibling user roles concurrently (for example two roles that
// were both assigned to a team it has just deleted), and those deletes deadlock
// on the tables that hold team role assignments.
const octopusTransientFailureMessage = "likely due to a transient failure"

const (
	userRoleDeleteRetries    = 5
	userRoleDeleteRetryDelay = time.Second
)

// deleteUserRoleWithDeadlockRetry retries a delete that lost a deadlock. The
// losing transaction was rolled back, so the role is still there and the retry
// deletes it. Any other failure is returned after one attempt.
func deleteUserRoleWithDeadlockRetry(ctx context.Context, deleteUserRole func() error) error {
	for attempt := 0; ; attempt++ {
		err := deleteUserRole()
		if err == nil || !strings.Contains(err.Error(), octopusTransientFailureMessage) || attempt == userRoleDeleteRetries {
			return err
		}

		log.Printf("[INFO] deleting user role failed with a transient error, retrying: %s", err)
		select {
		case <-ctx.Done():
			return err
		case <-time.After(userRoleDeleteRetryDelay):
		}
	}
}

func resourceUserRoleRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading user role (%s)", d.Id())

	client := m.(*client.Client)
	userRole, err := userroles.GetByID(client, d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "user role")
	}

	if err := setUserRole(ctx, d, userRole); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] user role read (%s)", d.Id())
	return nil
}

func resourceUserRoleUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] updating user role (%s)", d.Id())

	userRole := expandUserRole(d)
	client := m.(*client.Client)
	updatedUserRole, err := userroles.Update(client, userRole)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setUserRole(ctx, d, updatedUserRole); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] user role updated (%s)", d.Id())
	return nil
}
