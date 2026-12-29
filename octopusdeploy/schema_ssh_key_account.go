package octopusdeploy

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandSSHKeyAccount(d *schema.ResourceData) (*accounts.SSHKeyAccount, error) {
	name := d.Get("name").(string)
	username := d.Get("username").(string)
	privateKeyFile := core.NewSensitiveValue(d.Get("private_key_file").(string))

	account, err := accounts.NewSSHKeyAccount(name, username, privateKeyFile)
	if err != nil {
		// the client answers a nil account for values it refuses
		return nil, err
	}
	account.ID = d.Id()
	account.Description = d.Get("description").(string)

	if v, ok := d.GetOk("private_key_passphrase"); ok {
		account.SetPrivateKeyPassphrase(core.NewSensitiveValue(v.(string)))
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

	if v, ok := d.GetOk("environments"); ok {
		account.EnvironmentIDs = getSliceFromTerraformTypeList(v)
	}

	return account, nil
}

func getSSHKeyAccountSchema() map[string]*schema.Schema {
	attributes := getScopedAccountSchema("SSH key")
	attributes["private_key_file"] = &schema.Schema{
		Description:      "The private key used to authenticate. Octopus stores any text without checking that it is a usable key, so an invalid key is only found when a deployment uses it. Octopus never returns it, so an imported account needs one apply to write it back before its plan is empty.",
		Required:         true,
		Sensitive:        true,
		Type:             schema.TypeString,
		ValidateDiagFunc: refuseBlankText,
	}
	attributes["private_key_passphrase"] = &schema.Schema{
		Description:      "The passphrase for the private key, when the key is encrypted. Leaving it out after it was set removes it from Octopus. Octopus never returns it.",
		Optional:         true,
		Sensitive:        true,
		Type:             schema.TypeString,
		ValidateDiagFunc: warnIfSshPassphraseLooksLikeFile(),
	}
	attributes["username"] = &schema.Schema{
		Description:      "The username associated with this resource. Octopus trims white space at the start and the end.",
		DiffSuppressFunc: suppressSurroundingWhiteSpace,
		Required:         true,
		Sensitive:        true,
		Type:             schema.TypeString,
		ValidateDiagFunc: refuseBlankText,
	}
	return attributes
}

func warnIfSshPassphraseLooksLikeFile() schema.SchemaValidateDiagFunc {
	return func(v interface{}, path cty.Path) diag.Diagnostics {
		var diags diag.Diagnostics

		value := v.(string)

		// Certificates often start with "---BEGIN".
		// If we can detect that, the chances are the user was setting this value to work around the bug

		if strings.HasPrefix(value, "LS0tLS1CRUdJTi") {

			diags = append(diags, diag.Diagnostic{
				Severity: diag.Warning,
				Summary:  "Certificate value used in \"private_key_passphrase\"",
				Detail: `The "private_key_passphrase" appears to be a certificate file.
This may be due to a previous bug with the provider which has been fixed (https://github.com/OctopusDeployLabs/terraform-provider-octopusdeploy/issues/343).
It is advised that you instead set this value on "private_key_file" and leave the passphrase "private_key_passphrase" field blank if none apply.

This warning can be ignored if the passphrase value is expected`,
				AttributePath: path,
			})
		}

		return diags
	}
}

func setSSHKeyAccount(ctx context.Context, d *schema.ResourceData, account *accounts.SSHKeyAccount) error {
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

	if err := d.Set("username", account.Username); err != nil {
		return err
	}

	return nil
}
