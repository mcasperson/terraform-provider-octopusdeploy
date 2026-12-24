package octopusdeploy

import (
	"context"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandTokenAccount(d *schema.ResourceData) (*accounts.TokenAccount, error) {
	name := d.Get("name").(string)
	token := core.NewSensitiveValue(d.Get("token").(string))

	account, err := accounts.NewTokenAccount(name, token)
	if err != nil {
		// the client answers a nil account for values it refuses
		return nil, err
	}
	account.ID = d.Id()

	if v, ok := d.GetOk("description"); ok {
		account.Description = v.(string)
	}

	if v, ok := d.GetOk("environments"); ok {
		account.EnvironmentIDs = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("space_id"); ok {
		account.SpaceID = v.(string)
	}

	if v, ok := d.GetOk("tenanted_deployment_participation"); ok {
		account.TenantedDeploymentMode = core.TenantedDeploymentMode(v.(string))
	}

	if v, ok := d.GetOk("tenant_tags"); ok {
		account.TenantTags = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("tenants"); ok {
		account.TenantIDs = getSliceFromTerraformTypeList(v)
	}

	return account, nil
}

func getTokenAccountSchema() map[string]*schema.Schema {
	resourceSchema := map[string]*schema.Schema{
		"description":                       getDescriptionSchema("token account"),
		"environments":                      getEnvironmentsSchema(),
		"id":                                getIDSchema(),
		"name":                              getNameSchema(true),
		"space_id":                          getSpaceIDSchema(),
		"tenanted_deployment_participation": getTenantedDeploymentSchema(),
		"tenants":                           getTenantsSchema(),
		"tenant_tags":                       getTenantTagsSchema(),
		"token":                             getTokenSchema(true),
	}

	resourceSchema["name"].Description = "The name of this token account. Account names are unique within a space, and Octopus trims surrounding white space as it saves them, so a name written with leading or trailing spaces keeps showing a change in every plan."
	resourceSchema["token"].Description = "The token of this token account. Octopus never returns it, and an empty value is refused while planning."

	return resourceSchema
}

func setTokenAccount(ctx context.Context, d *schema.ResourceData, account *accounts.TokenAccount) error {
	if err := d.Set("description", account.GetDescription()); err != nil {
		return err
	}

	if err := d.Set("environments", account.GetEnvironmentIDs()); err != nil {
		return fmt.Errorf("error setting environments: %s", err)
	}

	if err := setAttributes(d, map[string]interface{}{
		"name":                              account.GetName(),
		"space_id":                          account.GetSpaceID(),
		"tenanted_deployment_participation": account.GetTenantedDeploymentMode(),
	}); err != nil {
		return err
	}

	if err := d.Set("tenants", account.GetTenantIDs()); err != nil {
		return fmt.Errorf("error setting tenants: %s", err)
	}

	if err := d.Set("tenant_tags", account.TenantTags); err != nil {
		return fmt.Errorf("error setting tenant_tags: %s", err)
	}

	return nil
}
