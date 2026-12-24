package octopusdeploy

import (
	"context"
	"log"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceSSHKeyAccount() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceSSHKeyAccountCreate,
		DeleteContext: resourceSSHKeyAccountDelete,
		Description:   "This resource manages SSH key accounts in Octopus Deploy.",
		Importer:      getImporter(),
		ReadContext:   resourceSSHKeyAccountRead,
		Schema:        getSSHKeyAccountSchema(),
		UpdateContext: resourceSSHKeyAccountUpdate,
	}
}

func resourceSSHKeyAccountCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	account, err := expandSSHKeyAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] creating SSH key account: %#v", account)

	client := m.(*client.Client)
	createdAccount, err := accounts.Add(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	// the account exists from here on, so a later error must not lose its ID
	d.SetId(createdAccount.GetID())

	typedAccount, err := internal.AsAccount[*accounts.SSHKeyAccount](createdAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setSSHKeyAccount(ctx, d, typedAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] SSH key account created (%s)", d.Id())
	return nil
}

func resourceSSHKeyAccountDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting SSH key account (%s)", d.Id())

	client := m.(*client.Client)
	if err := accounts.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")

	log.Printf("[INFO] SSH key account deleted")
	return nil
}

func resourceSSHKeyAccountRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading SSH key account (%s)", d.Id())

	client := m.(*client.Client)
	accountResource, err := accounts.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "SSH key account")
	}

	typedAccount, err := internal.AsAccount[*accounts.SSHKeyAccount](accountResource)
	if err != nil {
		return diag.FromErr(err)
	}

	// an import can name the ID in another case than Octopus answers
	d.SetId(typedAccount.GetID())

	if err := setSSHKeyAccount(ctx, d, typedAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] SSH key account read (%s)", d.Id())
	return nil
}

func resourceSSHKeyAccountUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// SDK v2 stores the planned values when an update fails, unless it is partial
	d.Partial(true)

	log.Printf("[INFO] updating SSH key account (%s)", d.Id())

	account, err := expandSSHKeyAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}
	client := m.(*client.Client)
	updatedAccount, err := accounts.Update(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	typedAccount, err := internal.AsAccount[*accounts.SSHKeyAccount](updatedAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setSSHKeyAccount(ctx, d, typedAccount); err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)

	log.Printf("[INFO] SSH key account updated (%s)", d.Id())
	return nil
}
