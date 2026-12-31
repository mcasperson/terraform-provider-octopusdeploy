package octopusdeploy_framework

import (
	"context"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// platformHubSshKeyGitCredentialResource manages a system-level Platform Hub
// credential. The wire types, expand and flatten are shared with the
// space-scoped resource in resource_ssh_key_git_credential.go; Platform Hub
// credentials differ only in having no space and answering reads unwrapped.
type platformHubSshKeyGitCredentialResource struct {
	*Config
}

var _ resource.Resource = &platformHubSshKeyGitCredentialResource{}
var _ resource.ResourceWithImportState = &platformHubSshKeyGitCredentialResource{}
var _ resource.ResourceWithValidateConfig = &platformHubSshKeyGitCredentialResource{}

func NewPlatformHubSshKeyGitCredentialResource() resource.Resource {
	return &platformHubSshKeyGitCredentialResource{}
}

func (r *platformHubSshKeyGitCredentialResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.PlatformHubSshKeyGitCredentialResourceName)
}

func (r *platformHubSshKeyGitCredentialResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PlatformHubSshKeyGitCredentialSchema{}.GetResourceSchema()
}

func (r *platformHubSshKeyGitCredentialResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *platformHubSshKeyGitCredentialResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *platformHubSshKeyGitCredentialResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config schemas.PlatformHubSshKeyGitCredentialResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	validateSshKeyGitCredentialRestrictions(config.RepositoryRestrictions, resp)
	validateSshKeyGitCredentialPrivateKey(&config, resp)
}

func (r *platformHubSshKeyGitCredentialResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	util.Create(ctx, schemas.PlatformHubSshKeyGitCredentialResourceDescription)

	var plan schemas.PlatformHubSshKeyGitCredentialResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := newclient.Post[sshKeyGitCredentialCreateResponse](r.Client.HttpSession(), platformHubSshKeyGitCredentialsPath(),
		newSshKeyGitCredentialCreateRequest(&plan))
	if err != nil {
		resp.Diagnostics.AddError("unable to create Platform Hub SSH key Git credential", err.Error())
		return
	}

	recordCreatedEntity(ctx, resp, created.ID, "")

	credential, err := getPlatformHubSshKeyGitCredential(r.Client, created.ID)
	if err != nil {
		resp.Diagnostics.AddError("unable to load the created Platform Hub SSH key Git credential", err.Error())
		return
	}

	resp.Diagnostics.Append(flattenSshKeyGitCredential(ctx, credential, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *platformHubSshKeyGitCredentialResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state schemas.PlatformHubSshKeyGitCredentialResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	credential, err := getPlatformHubSshKeyGitCredential(r.Client, state.ID.ValueString())
	if err != nil {
		if isSshKeyGitCredentialNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("unable to load Platform Hub SSH key Git credential", err.Error())
		return
	}

	resp.Diagnostics.Append(flattenSshKeyGitCredential(ctx, credential, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *platformHubSshKeyGitCredentialResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	util.Update(ctx, schemas.PlatformHubSshKeyGitCredentialResourceDescription)

	var plan schemas.PlatformHubSshKeyGitCredentialResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.ID.ValueString()
	if _, err := newclient.Put[sshKeyGitCredentialModifyResponse](r.Client.HttpSession(), platformHubSshKeyGitCredentialModifyPath(id),
		newSshKeyGitCredentialModifyRequest(id, &plan)); err != nil {
		resp.Diagnostics.AddError("unable to update Platform Hub SSH key Git credential", err.Error())
		return
	}

	credential, err := getPlatformHubSshKeyGitCredential(r.Client, id)
	if err != nil {
		resp.Diagnostics.AddError("unable to load the updated Platform Hub SSH key Git credential", err.Error())
		return
	}

	resp.Diagnostics.Append(flattenSshKeyGitCredential(ctx, credential, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *platformHubSshKeyGitCredentialResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	util.Delete(ctx, schemas.PlatformHubSshKeyGitCredentialResourceDescription)

	var state schemas.PlatformHubSshKeyGitCredentialResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := newclient.Delete(r.Client.HttpSession(), platformHubSshKeyGitCredentialPath(state.ID.ValueString())); err != nil {
		if isSshKeyGitCredentialNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("unable to delete Platform Hub SSH key Git credential", err.Error())
	}
}
