package octopusdeploy

import (
	"context"
	"log"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceTokenAccount() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceTokenAccountCreate,
		CustomizeDiff: func(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
			return planAccountScope(d)
		},
		DeleteContext: resourceTokenAccountDelete,
		Description:   "This resource manages token accounts in Octopus Deploy. `environments`, `tenants`, `tenant_tags` and `tenanted_deployment_participation` stay as they are in Octopus when the configuration leaves them out. Octopus never returns the token, so an imported account needs one apply to write the token back before its plan is empty.",
		Importer:      &schema.ResourceImporter{StateContext: importTokenAccount},
		ReadContext:   resourceTokenAccountRead,
		Schema:        getTokenAccountSchema(),
		UpdateContext: resourceTokenAccountUpdate,
	}
}

// importTokenAccount takes the ID of an account in the provider's space, or the ID
// of its space and its own ID separated by a colon.
func importTokenAccount(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "AccountId", "Accounts-1")
}

func resourceTokenAccountCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	account, err := expandTokenAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := checkAccountTenantedMode(d.GetRawConfig(), account); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] creating token account")

	client := m.(*client.Client)
	createdAccount, err := accounts.Add(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	// the account exists from here on, so a later error must not lose its ID
	d.SetId(createdAccount.GetID())

	typedAccount, err := internal.AsAccount[*accounts.TokenAccount](createdAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setTokenAccount(ctx, d, typedAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] token account created (%s)", d.Id())
	return warnAboutPaddedToken(d)
}

func resourceTokenAccountDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting token account (%s)", d.Id())

	client := m.(*client.Client)
	if err := accounts.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil && !errors.IsNotFound(err) {
		return diag.FromErr(err)
	}

	d.SetId("")

	log.Printf("[INFO] token account deleted")
	return nil
}

func resourceTokenAccountRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading token account (%s)", d.Id())

	client := m.(*client.Client)
	accountResource, err := accounts.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "token account")
	}

	typedAccount, err := internal.AsAccount[*accounts.TokenAccount](accountResource)
	if err != nil {
		return diag.FromErr(err)
	}

	// an import can name the ID in another case than Octopus answers
	d.SetId(typedAccount.GetID())

	if err := setTokenAccount(ctx, d, typedAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] token account read: (%s)", d.Id())
	return nil
}

func resourceTokenAccountUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// SDK v2 stores the planned values when an update fails, unless it is partial
	d.Partial(true)

	account, err := expandTokenAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}

	client := m.(*client.Client)
	currentAccount, err := accounts.GetByID(client, account.GetSpaceID(), d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	current, err := internal.AsAccount[*accounts.TokenAccount](currentAccount)
	if err != nil {
		return diag.FromErr(err)
	}
	keepUnnamedAccountScope(d.GetRawConfig(), account, current)
	if err := checkAccountTenantedMode(d.GetRawConfig(), account); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] updating token account (%s)", d.Id())
	updatedAccount, err := accounts.Update(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	typedAccount, err := internal.AsAccount[*accounts.TokenAccount](updatedAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setTokenAccount(ctx, d, typedAccount); err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)

	log.Printf("[INFO] token account updated (%s)", d.Id())
	return append(warnAboutOpenedAccount(account, current), warnAboutPaddedToken(d)...)
}

func warnAboutPaddedToken(d *schema.ResourceData) diag.Diagnostics {
	if token := d.Get("token").(string); token != strings.TrimSpace(token) {
		return diag.Diagnostics{{
			Severity: diag.Warning,
			Summary:  "The token starts or ends with white space",
			Detail:   "Octopus does not remove it and sends the token as written. Use trimspace() for a value that comes from a file.",
		}}
	}
	return nil
}
