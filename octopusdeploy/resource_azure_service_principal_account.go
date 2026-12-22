package octopusdeploy

import (
	"context"
	"fmt"
	"log"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceAzureServicePrincipalAccount() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAzureServicePrincipalAccountCreate,
		DeleteContext: resourceAzureServicePrincipalAccountDelete,
		Description:   "This resource manages Azure service principal accounts in Octopus Deploy.",
		Importer:      getImporter(),
		ReadContext:   resourceAzureServicePrincipalAccountRead,
		Schema:        getAzureServicePrincipalAccountSchema(),
		UpdateContext: resourceAzureServicePrincipalAccountUpdate,
	}
}

func asAzureServicePrincipalAccount(account accounts.IAccount) (*accounts.AzureServicePrincipalAccount, error) {
	azureServicePrincipalAccount, ok := account.(*accounts.AzureServicePrincipalAccount)
	if !ok {
		// an ID naming another account type is reachable through `terraform import`,
		// and asserting the type anyway panics the plugin
		return nil, fmt.Errorf("account %s is a %s account, which this resource cannot manage", account.GetID(), account.GetAccountType())
	}
	return azureServicePrincipalAccount, nil
}

func resourceAzureServicePrincipalAccountCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	account, err := expandAzureServicePrincipalAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] creating Azure service principal account: %#v", account)

	client := m.(*client.Client)
	createdAccount, err := accounts.Add(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	azureServicePrincipalAccount, err := asAzureServicePrincipalAccount(createdAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setAzureServicePrincipalAccount(ctx, d, azureServicePrincipalAccount); err != nil {
		return diag.FromErr(err)
	}

	d.SetId(createdAccount.GetID())

	log.Printf("[INFO] Azure service principal account created (%s)", d.Id())
	return nil
}

func resourceAzureServicePrincipalAccountDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting Azure service principal account (%s)", d.Id())

	client := m.(*client.Client)
	if err := accounts.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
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

	azureServicePrincipalAccount, err := asAzureServicePrincipalAccount(accountResource)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := setAzureServicePrincipalAccount(ctx, d, azureServicePrincipalAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure service principal account read (%s)", d.Id())
	return nil
}

func resourceAzureServicePrincipalAccountUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	account, err := expandAzureServicePrincipalAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] updating Azure service principal account %#v", account)

	client := m.(*client.Client)
	updatedAccount, err := accounts.Update(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	azureServicePrincipalAccount, err := asAzureServicePrincipalAccount(updatedAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setAzureServicePrincipalAccount(ctx, d, azureServicePrincipalAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure service principal account updated (%s)", d.Id())
	return nil
}
