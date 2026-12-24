package octopusdeploy

import (
	"context"
	"fmt"
	"log"
	"net/http"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceAmazonWebServicesOpenIDConnectAccount() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAmazonWebServicesOpenIDConnectAccountCreate,
		DeleteContext: resourceAmazonWebServicesOpenIDConnectAccountDelete,
		Description:   "This resource manages AWS OIDC accounts in Octopus Deploy.",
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

// asAmazonWebServicesOpenIDConnectAccount refuses an account of another type.
// Every type shares one collection, so an import can name any of them.
func asAmazonWebServicesOpenIDConnectAccount(account accounts.IAccount) (*accounts.AwsOIDCAccount, error) {
	awsOIDCAccount, ok := account.(*accounts.AwsOIDCAccount)
	if !ok {
		return nil, fmt.Errorf("account %s is a %s account, which this resource cannot manage", account.GetID(), account.GetAccountType())
	}
	return awsOIDCAccount, nil
}

func resourceAmazonWebServicesOpenIDConnectAccountCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	account, err := expandAmazonWebServicesOpenIDConnectAccount(d)
	if err != nil {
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

	awsOIDCAccount, err := asAmazonWebServicesOpenIDConnectAccount(createdAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setAmazonWebServicesOpenIDConnectAccount(ctx, d, awsOIDCAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] AWS OIDC account created (%s)", d.Id())
	return nil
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

	awsOIDCAccount, err := asAmazonWebServicesOpenIDConnectAccount(accountResource)
	if err != nil {
		return diag.FromErr(err)
	}

	// an import can name the ID in another case than Octopus answers
	d.SetId(awsOIDCAccount.GetID())

	if err := setAmazonWebServicesOpenIDConnectAccount(ctx, d, awsOIDCAccount); err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] AWS OIDC account read: %#v", awsOIDCAccount)
	return nil
}

func resourceAmazonWebServicesOpenIDConnectAccountUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// SDK v2 stores the planned values when an update fails, unless it is partial
	d.Partial(true)

	account, err := expandAmazonWebServicesOpenIDConnectAccount(d)
	if err != nil {
		return diag.FromErr(err)
	}

	log.Printf("[INFO] updating AWS OIDC account: %#v", account)

	client := m.(*client.Client)
	updatedAccount, err := accounts.Update(client, account)
	if err != nil {
		return diag.FromErr(err)
	}

	awsOIDCAccount, err := asAmazonWebServicesOpenIDConnectAccount(updatedAccount)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := setAmazonWebServicesOpenIDConnectAccount(ctx, d, awsOIDCAccount); err != nil {
		return diag.FromErr(err)
	}

	d.Partial(false)

	log.Printf("[INFO] AWS OIDC account updated (%s)", d.Id())
	return nil
}
