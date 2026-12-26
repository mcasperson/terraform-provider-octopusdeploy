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

func resourceAzureOpenIDConnectAccount() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAzureOpenIDConnectAccountCreate,
		CustomizeDiff: func(_ context.Context, d *schema.ResourceDiff, _ interface{}) error { return planAccountScope(d) },
		DeleteContext: resourceAzureOpenIDConnectAccountDelete,
		Description:   "This resource manages Azure OpenID Connect accounts in Octopus Deploy. `environments`, `tenants`, `tenant_tags` and `tenanted_deployment_participation` stay as they are in Octopus when the configuration leaves them out. Every other attribute that is left out is reset by the next update.",
		Importer:      &schema.ResourceImporter{StateContext: importAzureOpenIDConnectAccount},
		ReadContext:   resourceAzureOpenIDConnectAccountRead,
		Schema:        getAzureOpenIdConnectAccountSchema(),
		UpdateContext: resourceAzureOpenIDConnectAccountUpdate,
	}
}

// importAzureOpenIDConnectAccount takes the ID of an account in the provider's space, or
// the ID of its space and its own ID separated by a colon.
func importAzureOpenIDConnectAccount(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "AccountId", "Accounts-1")
}

func resourceAzureOpenIDConnectAccountCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	account, err := expandAzureOpenIDConnectAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := checkAccountTenantedMode(d.GetRawConfig(), account); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] creating Azure OpenID Connect account")

	client := m.(*client.Client)
	createdAccount, err := accounts.Add(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	// the account exists from here on, so a later error must not lose its ID
	d.SetId(createdAccount.GetID())

	typedAccount, err := internal.AsAccount[*accounts.AzureOIDCAccount](createdAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setAzureOpenIDConnectAccount(d, typedAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure OpenID Connect account created (%s)", d.Id())
	return warnAboutAzureOpenIDConnectAccount(account)
}

func resourceAzureOpenIDConnectAccountDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting Azure OpenID Connect account (%s)", d.Id())

	client := m.(*client.Client)
	if err := accounts.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil && !errors.IsNotFound(err) {
		return diag.FromErr(err)
	}

	d.SetId("")

	log.Printf("[INFO] Azure OpenID Connect account deleted")
	return nil
}

func resourceAzureOpenIDConnectAccountRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading Azure OpenID Connect account (%s)", d.Id())

	client := m.(*client.Client)
	accountResource, err := accounts.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "Azure OpenID Connect account")
	}

	typedAccount, err := internal.AsAccount[*accounts.AzureOIDCAccount](accountResource)
	if err != nil {
		return diag.FromErr(err)
	}

	// an import can name the ID in another case than Octopus answers
	d.SetId(typedAccount.GetID())

	if err := setAzureOpenIDConnectAccount(d, typedAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Azure OpenID Connect account read (%s)", d.Id())
	return nil
}

func resourceAzureOpenIDConnectAccountUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// SDK v2 stores the planned values when an update fails, unless it is partial
	d.Partial(true)

	account, err := expandAzureOpenIDConnectAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}

	client := m.(*client.Client)
	current, err := accounts.GetByID(client, account.GetSpaceID(), d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	keepUnnamedAccountScope(d.GetRawConfig(), account, current)
	if err := checkAccountTenantedMode(d.GetRawConfig(), account); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] updating Azure OpenID Connect account (%s)", d.Id())
	updatedAccount, err := accounts.Update(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	typedAccount, err := internal.AsAccount[*accounts.AzureOIDCAccount](updatedAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setAzureOpenIDConnectAccount(d, typedAccount); err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)

	log.Printf("[INFO] Azure OpenID Connect account updated (%s)", d.Id())
	return append(warnAboutOpenedAccount(account, current), warnAboutAzureOpenIDConnectAccount(account)...)
}

// warnAboutAzureOpenIDConnectAccount reports what only shows with several attributes,
// which SDK v2 cannot do while planning.
func warnAboutAzureOpenIDConnectAccount(account *accounts.AzureOIDCAccount) diag.Diagnostics {
	return append(warnAboutEmptySubject(account.DeploymentSubjectKeys, account.HealthCheckSubjectKeys), warnAboutOtherAzureCloud(account.AzureEnvironment, account.AuthenticationEndpoint, account.ResourceManagerEndpoint)...)
}
