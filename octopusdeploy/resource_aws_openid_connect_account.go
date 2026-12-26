package octopusdeploy

import (
	"context"
	"log"
	"net/http"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceAmazonWebServicesOpenIDConnectAccount() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAmazonWebServicesOpenIDConnectAccountCreate,
		CustomizeDiff: func(_ context.Context, d *schema.ResourceDiff, _ interface{}) error { return planAccountScope(d) },
		DeleteContext: resourceAmazonWebServicesOpenIDConnectAccountDelete,
		Description:   "This resource manages AWS OIDC accounts in Octopus Deploy. `environments`, `tenants`, `tenant_tags` and `tenanted_deployment_participation` stay as they are in Octopus when the configuration leaves them out. Every other attribute that is left out is reset by the next update.",
		Importer:      &schema.ResourceImporter{StateContext: importAmazonWebServicesOpenIDConnectAccount},
		ReadContext:   resourceAmazonWebServicesOpenIDConnectAccountRead,
		Schema:        getAmazonWebServicesOpenIDConnectAccountSchema(),
		UpdateContext: resourceAmazonWebServicesOpenIDConnectAccountUpdate,
	}
}

// importAmazonWebServicesOpenIDConnectAccount takes the ID of an account in the
// provider's space, or the ID of its space and its own ID separated by a colon.
func importAmazonWebServicesOpenIDConnectAccount(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	return importFromSpace(d, "AccountId", "Accounts-1")
}

func resourceAmazonWebServicesOpenIDConnectAccountCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	account, err := expandAmazonWebServicesOpenIDConnectAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := checkAccountTenantedMode(d.GetRawConfig(), account); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] creating AWS OIDC account")

	client := m.(*client.Client)
	createdAccount, err := accounts.Add(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	// the account exists from here on, so a later error must not lose its ID
	d.SetId(createdAccount.GetID())

	awsOIDCAccount, err := internal.AsAccount[*accounts.AwsOIDCAccount](createdAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	diags := setAmazonWebServicesOpenIDConnectAccount(d, awsOIDCAccount)
	if diags.HasError() {
		return diags
	}

	log.Printf("[INFO] AWS OIDC account created (%s)", d.Id())
	return append(diags, warnAboutEmptySubject(account.DeploymentSubjectKeys, account.HealthCheckSubjectKeys)...)
}

func resourceAmazonWebServicesOpenIDConnectAccountDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] deleting AWS OIDC account (%s)", d.Id())

	client := m.(*client.Client)
	if err := accounts.DeleteByID(client, d.Get("space_id").(string), d.Id()); err != nil {
		// an account that is already gone needs no deleting
		if apiError, ok := err.(*core.APIError); !ok || apiError.StatusCode != http.StatusNotFound {
			return diag.FromErr(err)
		}
	}

	d.SetId("")

	log.Printf("[INFO] AWS OIDC account deleted")
	return nil
}

func resourceAmazonWebServicesOpenIDConnectAccountRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[INFO] reading AWS OIDC account (%s)", d.Id())

	client := m.(*client.Client)
	accountResource, err := accounts.GetByID(client, d.Get("space_id").(string), d.Id())
	if err != nil {
		return errors.ProcessApiError(ctx, d, err, "AWS OIDC account")
	}

	awsOIDCAccount, err := internal.AsAccount[*accounts.AwsOIDCAccount](accountResource)
	if err != nil {
		return diag.FromErr(err)
	}

	// an import can name the ID in another case than Octopus answers
	d.SetId(awsOIDCAccount.GetID())

	diags := setAmazonWebServicesOpenIDConnectAccount(d, awsOIDCAccount)
	if diags.HasError() {
		return diags
	}

	log.Printf("[INFO] AWS OIDC account read (%s)", d.Id())
	return diags
}

func resourceAmazonWebServicesOpenIDConnectAccountUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// SDK v2 stores the planned values when an update fails, unless it is partial
	d.Partial(true)

	account, err := expandAmazonWebServicesOpenIDConnectAccount(d)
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

	log.Printf("[INFO] updating AWS OIDC account (%s)", d.Id())
	updatedAccount, err := accounts.Update(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	awsOIDCAccount, err := internal.AsAccount[*accounts.AwsOIDCAccount](updatedAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	diags := setAmazonWebServicesOpenIDConnectAccount(d, awsOIDCAccount)
	if diags.HasError() {
		return diags
	}

	d.Partial(false)

	log.Printf("[INFO] AWS OIDC account updated (%s)", d.Id())
	diags = append(diags, warnAboutOpenedAccount(account, current)...)
	return append(diags, warnAboutEmptySubject(account.DeploymentSubjectKeys, account.HealthCheckSubjectKeys)...)
}
