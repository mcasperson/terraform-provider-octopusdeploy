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

func resourceAzureServicePrincipalAccount() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAzureServicePrincipalAccountCreate,
		CustomizeDiff: func(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
			return planAzureServicePrincipalAccount(d)
		},
		DeleteContext: resourceAzureServicePrincipalAccountDelete,
		Description:   "This resource manages Azure service principal accounts in Octopus Deploy. `environments`, `tenants`, `tenant_tags` and `tenanted_deployment_participation` stay as they are in Octopus when the configuration leaves them out. Every other attribute that is left out is reset by the next update.",
		Importer:      &schema.ResourceImporter{StateContext: importAzureServicePrincipalAccount},
		ReadContext:   resourceAzureServicePrincipalAccountRead,
		Schema:        getAzureServicePrincipalAccountSchema(),
		UpdateContext: resourceAzureServicePrincipalAccountUpdate,
	}
}

// importAzureServicePrincipalAccount takes the ID of an account in the provider's space, or
// the ID of its space and its own ID separated by a colon.
func importAzureServicePrincipalAccount(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "AccountId", "Accounts-1")
}

func resourceAzureServicePrincipalAccountCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	account, err := expandAzureServicePrincipalAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := checkAzureServicePrincipalAccount(d, account); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] creating Azure service principal account")

	client := m.(*client.Client)
	createdAccount, err := accounts.Add(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	// the account exists from here on, so a later error must not lose its ID
	d.SetId(createdAccount.GetID())

	azureServicePrincipalAccount, err := internal.AsAccount[*accounts.AzureServicePrincipalAccount](createdAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setAzureServicePrincipalAccount(d, azureServicePrincipalAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure service principal account created (%s)", d.Id())
	return warnAboutAzureServicePrincipalAccount(d, account)
}

func resourceAzureServicePrincipalAccountDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting Azure service principal account (%s)", d.Id())

	client := m.(*client.Client)
	if err := accounts.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil && !errors.IsNotFound(err) {
		return diag.FromErr(err)
	}

	d.SetId("")

	log.Printf("[INFO] Azure service principal account deleted")
	return nil
}

func resourceAzureServicePrincipalAccountRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading Azure service principal account (%s)", d.Id())

	client := m.(*client.Client)
	accountResource, err := accounts.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "Azure service principal account")
	}

	azureServicePrincipalAccount, err := internal.AsAccount[*accounts.AzureServicePrincipalAccount](accountResource)
	if err != nil {
		return diag.FromErr(err)
	}

	// an import can name the ID in another case than Octopus answers
	d.SetId(azureServicePrincipalAccount.GetID())

	if err := setAzureServicePrincipalAccount(d, azureServicePrincipalAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure service principal account read (%s)", d.Id())
	return nil
}

func resourceAzureServicePrincipalAccountUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// SDK v2 stores the planned values when an update fails, unless it is partial
	d.Partial(true)

	account, err := expandAzureServicePrincipalAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}

	client := m.(*client.Client)
	currentAccount, err := accounts.GetByID(client, account.GetSpaceID(), d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	current, err := internal.AsAccount[*accounts.AzureServicePrincipalAccount](currentAccount)
	if err != nil {
		return diag.FromErr(err)
	}
	keepUnnamedAccountScope(d.GetRawConfig(), account, current)
	if err := keepUnknownAzurePassword(account, current); err != nil {
		return diag.FromErr(err)
	}
	if err := checkAzureServicePrincipalAccount(d, account); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] updating Azure service principal account (%s)", d.Id())
	updatedAccount, err := accounts.Update(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	azureServicePrincipalAccount, err := internal.AsAccount[*accounts.AzureServicePrincipalAccount](updatedAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setAzureServicePrincipalAccount(d, azureServicePrincipalAccount); err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)

	log.Printf("[INFO] Azure service principal account updated (%s)", d.Id())
	return append(warnAboutOpenedAccount(account, current), warnAboutAzureServicePrincipalAccount(d, account)...)
}
