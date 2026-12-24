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

func resourceGoogleCloudPlatformAccount() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceGoogleCloudPlatformAccountCreate,
		DeleteContext: resourceGoogleCloudPlatformAccountDelete,
		Description:   "This resource manages GCP accounts in Octopus Deploy.",
		Importer:      getImporter(),
		ReadContext:   resourceGoogleCloudPlatformAccountRead,
		Schema:        getGoogleCloudPlatformAccountSchema(),
		UpdateContext: resourceGoogleCloudPlatformAccountUpdate,
	}
}

func resourceGoogleCloudPlatformAccountCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	account, err := expandGoogleCloudPlatformAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] creating GCP account: %#v", account)

	client := m.(*client.Client)
	createdAccount, err := accounts.Add(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	// the account exists from here on, so a later error must not lose its ID
	d.SetId(createdAccount.GetID())

	typedAccount, err := internal.AsAccount[*accounts.GoogleCloudPlatformAccount](createdAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setGoogleCloudPlatformAccount(ctx, d, typedAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] GCP account created (%s)", d.Id())
	return nil
}

func resourceGoogleCloudPlatformAccountDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting GCP account (%s)", d.Id())

	client := m.(*client.Client)
	if err := accounts.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")

	log.Printf("[INFO] GCP account deleted")
	return nil
}

func resourceGoogleCloudPlatformAccountRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading GCP account (%s)", d.Id())

	client := m.(*client.Client)
	accountResource, err := accounts.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "GCP account")
	}

	typedAccount, err := internal.AsAccount[*accounts.GoogleCloudPlatformAccount](accountResource)
	if err != nil {
		return diag.FromErr(err)
	}

	// an import can name the ID in another case than Octopus answers
	d.SetId(typedAccount.GetID())

	if err := setGoogleCloudPlatformAccount(ctx, d, typedAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] GCP account read: %#v", typedAccount)
	return nil
}

func resourceGoogleCloudPlatformAccountUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// SDK v2 stores the planned values when an update fails, unless it is partial
	d.Partial(true)

	account, err := expandGoogleCloudPlatformAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] updating GCP account: %#v", account)

	client := m.(*client.Client)
	updatedAccount, err := accounts.Update(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	typedAccount, err := internal.AsAccount[*accounts.GoogleCloudPlatformAccount](updatedAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setGoogleCloudPlatformAccount(ctx, d, typedAccount); err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)

	log.Printf("[INFO] GCP account updated (%s)", d.Id())
	return nil
}
