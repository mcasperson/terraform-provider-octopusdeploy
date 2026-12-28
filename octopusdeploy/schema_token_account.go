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
	attributes := getScopedAccountSchema("token")
	attributes["token"] = &schema.Schema{
		Description:      "The token of this token account. Octopus never returns it, so an imported account needs one apply to write the token back before its plan is empty. Octopus accepts a blank or white-space-only token, which can never authenticate, so one is refused while planning. The apply warns about white space at the start or the end, which Octopus keeps.",
		Required:         true,
		Sensitive:        true,
		Type:             schema.TypeString,
		ValidateDiagFunc: refuseBlankText,
	}
	return attributes
}

func setTokenAccount(ctx context.Context, d *schema.ResourceData, account *accounts.TokenAccount) error {
	if err := d.Set("description", account.GetDescription()); err != nil {
		return err
	}

	if err := d.Set("environments", keepOrderOfEqualSet(d.Get("environments"), account.GetEnvironmentIDs())); err != nil {
		return fmt.Errorf("error setting environments: %s", err)
	}

	if err := setAttributes(d, map[string]interface{}{
		"name":                              account.GetName(),
		"space_id":                          account.GetSpaceID(),
		"tenanted_deployment_participation": account.GetTenantedDeploymentMode(),
	}); err != nil {
		return err
	}

	if err := d.Set("tenants", keepOrderOfEqualSet(d.Get("tenants"), account.GetTenantIDs())); err != nil {
		return fmt.Errorf("error setting tenants: %s", err)
	}

	if err := d.Set("tenant_tags", keepOrderOfEqualSet(d.Get("tenant_tags"), account.TenantTags)); err != nil {
		return fmt.Errorf("error setting tenant_tags: %s", err)
	}

	return nil
}
