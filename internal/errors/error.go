package errors

import (
	"context"
	"errors"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"log"
	"net/http"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func DeleteFromState(ctx context.Context, d *schema.ResourceData, resource string) diag.Diagnostics {
	log.Printf("[INFO] %s (%s) not found; deleting from state", resource, d.Id())
	d.SetId("")
	return nil
}

func ProcessApiError(ctx context.Context, d *schema.ResourceData, err error, resource string) diag.Diagnostics {
	if err == nil {
		return nil
	}

	if IsNotFound(err) {
		return DeleteFromState(ctx, d, resource)
	}

	return diag.FromErr(err)
}

func DeleteFromStateV2(ctx context.Context, resp *resource.ReadResponse, resource schemas.IResourceModel, resourceDescription string) error {
	log.Printf("[INFO] %s (%s) not found; deleting from state", resourceDescription, resource.GetID())
	resp.State.RemoveResource(ctx)
	return nil
}

// IsNotFound reports whether Octopus answered that the entity does not exist. The client only sets the status code to 404
// when the answer came from Octopus, so a page from a proxy or a failed connection is not mistaken for a missing entity.
func IsNotFound(err error) bool {
	var apiError *core.APIError
	return errors.As(err, &apiError) && apiError.StatusCode == http.StatusNotFound
}

// ProcessApiErrorV2 handles the error of a failed read. An entity that no longer exists is removed from the state, so
// Terraform plans to create it again, and nil is returned. Every other error says nothing about the entity: it is
// returned, and the caller must report it.
func ProcessApiErrorV2(ctx context.Context, resp *resource.ReadResponse, resource schemas.IResourceModel, err error, resourceDescription string) error {
	if IsNotFound(err) {
		return DeleteFromStateV2(ctx, resp, resource, resourceDescription)
	}

	return err
}
