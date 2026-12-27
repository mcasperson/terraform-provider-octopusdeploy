package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/credentials"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                   = &gitCredentialResource{}
	_ resource.ResourceWithImportState    = &gitCredentialResource{}
	_ resource.ResourceWithValidateConfig = &gitCredentialResource{}
)

// isSshKeyGitCredentialRefusal reports whether Octopus refused a v1 read of the credential because it holds an SSH
// key. The v1 endpoint answers this for any SSH key credential, so the read of one never reaches setGitCredential.
func isSshKeyGitCredentialRefusal(err error) bool {
	return err != nil && strings.Contains(err.Error(), "does not support SSH key credentials")
}

type gitCredentialResource struct {
	*Config
}

type gitCredentialResourceModel struct {
	SpaceID     types.String `tfsdk:"space_id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Type        types.String `tfsdk:"type"`
	Username    types.String `tfsdk:"username"`
	Password    types.String `tfsdk:"password"`

	RepositoryRestrictions *gitCredentialRepositoryRestrictionResourceModel `tfsdk:"repository_restrictions"`

	schemas.ResourceModel
}

type gitCredentialRepositoryRestrictionResourceModel struct {
	Enabled             types.Bool `tfsdk:"enabled"`
	AllowedRepositories types.Set  `tfsdk:"allowed_repositories"`
}

func NewGitCredentialResource() resource.Resource {
	return &gitCredentialResource{}
}

func (g *gitCredentialResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName(schemas.GitCredentialResourceName)
}

func (g *gitCredentialResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.GitCredentialSchema{}.GetResourceSchema()
}

func (g *gitCredentialResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	g.Config = ResourceConfiguration(req, resp)
}

// ImportState accepts a bare credential ID, looked up in the provider's space, or <space-id>:<id>.
func (g *gitCredentialResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFromTriggerSpace(ctx, req, resp, "id", "GitCredentialId", "GitCredentials-1")
}

// ValidateConfig refuses while planning the two shapes of repository restrictions Octopus cannot store: an enabled
// restriction with an empty allow list, and a disabled one that still names repositories, because Octopus discards
// that list and the configuration can never converge. The per-entry rules live in the schema validators.
func (g *gitCredentialResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config gitCredentialResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	restrictions := config.RepositoryRestrictions
	if restrictions == nil ||
		restrictions.Enabled.IsNull() || restrictions.Enabled.IsUnknown() ||
		restrictions.AllowedRepositories.IsNull() || restrictions.AllowedRepositories.IsUnknown() {
		return
	}

	problem := schemas.GitCredentialRestrictionsProblem(restrictions.Enabled.ValueBool(), len(restrictions.AllowedRepositories.Elements()))
	if problem != "" {
		resp.Diagnostics.AddAttributeError(path.Root("repository_restrictions"), "Invalid repository restrictions", problem)
	}
}

func (g *gitCredentialResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan gitCredentialResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating Git credential", map[string]interface{}{
		"name":        plan.Name.ValueString(),
		"description": plan.Description.ValueString(),
	})

	gitCredential := expandGitCredential(&plan)
	createdResponse, err := credentials.Add(g.Client, gitCredential)
	if err != nil {
		resp.Diagnostics.AddError("Error creating Git credential", err.Error())
		return
	}

	recordCreatedEntity(ctx, resp, createdResponse.ID, createdResponse.SpaceID)

	createdGitCredential, err := credentials.GetByID(g.Client, gitCredential.SpaceID, createdResponse.ID)
	if err != nil {
		resp.Diagnostics.AddError("Error retrieving created Git credential", err.Error())
		return
	}

	if createdGitCredential == nil {
		resp.Diagnostics.AddError("Error creating Git credential", "Created resource is nil")
		return
	}

	if err := setGitCredential(ctx, &plan, createdGitCredential); err != nil {
		resp.Diagnostics.AddError("Error reading created Git credential", err.Error())
		return
	}

	tflog.Debug(ctx, "Git credential created", map[string]interface{}{
		"id":          plan.ID.ValueString(),
		"name":        plan.Name.ValueString(),
		"description": plan.Description.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (g *gitCredentialResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state gitCredentialResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	gitCredential, err := credentials.GetByID(g.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		if isSshKeyGitCredentialRefusal(err) {
			resp.Diagnostics.AddError("Error reading Git credential",
				err.Error()+"\n\nSSH key Git credentials live in the same collection but are managed by octopusdeploy_ssh_key_git_credential, which reads them through the v2 endpoint.")
			return
		}
		if err := errors.ProcessApiErrorV2(ctx, resp, state, err, "git credential"); err != nil {
			resp.Diagnostics.AddError("Error reading Git credential", err.Error())
		}
		return
	}

	if err := setGitCredential(ctx, &state, gitCredential); err != nil {
		resp.Diagnostics.AddError("Error reading Git credential", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (g *gitCredentialResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan gitCredentialResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	gitCredential := expandGitCredential(&plan)
	updatedResource, err := credentials.Update(g.Client, gitCredential)
	if err != nil {
		resp.Diagnostics.AddError("Error updating Git credential", err.Error())
		return
	}

	if err := setGitCredential(ctx, &plan, updatedResource); err != nil {
		resp.Diagnostics.AddError("Error updating Git credential", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (g *gitCredentialResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state gitCredentialResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := credentials.DeleteByID(g.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	// A credential Octopus no longer holds is gone; failing the destroy would leave it in the state forever.
	if err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting Git credential", err.Error())
		return
	}
}

func expandGitCredential(model *gitCredentialResourceModel) *credentials.Resource {
	if model == nil {
		tflog.Error(context.Background(), "Model is nil in expandGitCredential")
		return nil
	}

	password := core.NewSensitiveValue(model.Password.ValueString())
	name := model.Name.ValueString()
	username := model.Username.ValueString()

	usernamePassword := credentials.NewUsernamePassword(username, password)

	gitCredential := credentials.NewResource(name, usernamePassword)

	// Only set these if they're not empty
	if !model.ID.IsNull() {
		gitCredential.ID = model.ID.ValueString()
	}
	if !model.Description.IsNull() {
		gitCredential.Description = model.Description.ValueString()
	}
	if !model.SpaceID.IsNull() {
		gitCredential.SpaceID = model.SpaceID.ValueString()
	}

	if model.RepositoryRestrictions != nil {
		var allowedRepositories = make([]string, 0, len(model.RepositoryRestrictions.AllowedRepositories.Elements()))
		for _, url := range model.RepositoryRestrictions.AllowedRepositories.Elements() {
			allowedRepositories = append(allowedRepositories, url.(types.String).ValueString())
		}
		gitCredential.RepositoryRestrictions = &credentials.RepositoryRestrictions{Enabled: model.RepositoryRestrictions.Enabled.ValueBool(), AllowedRepositories: allowedRepositories}
	} else {
		//Default to disabled if state doesn't have it
		gitCredential.RepositoryRestrictions = &credentials.RepositoryRestrictions{Enabled: false, AllowedRepositories: []string{}}
	}

	tflog.Debug(context.Background(), "Expanded Git credential", map[string]interface{}{
		"id":          gitCredential.ID,
		"name":        gitCredential.Name,
		"description": gitCredential.Description,
		"space_id":    gitCredential.SpaceID,
		"username":    username,
		// Don't log the password
		"repository_restrictions": gitCredential.RepositoryRestrictions,
	})

	return gitCredential
}

// setGitCredential writes the answered credential to the model. Every type of Git credential shares one collection, so an
// import can name a type this resource does not manage, and the client answers no details for a type it does not know.
func setGitCredential(ctx context.Context, model *gitCredentialResourceModel, resource *credentials.Resource) error {
	if resource == nil {
		return fmt.Errorf("Octopus answered without a Git credential")
	}

	usernamePassword, ok := resource.Details.(*credentials.UsernamePassword)
	if !ok || usernamePassword == nil {
		if resource.Details == nil {
			return fmt.Errorf("Octopus answered Git credential '%s' with a type this provider does not know", resource.GetID())
		}
		return fmt.Errorf("Git credential %s is a %s credential, which this resource cannot manage", resource.GetID(), resource.Details.Type())
	}

	model.ID = types.StringValue(resource.GetID())
	model.SpaceID = types.StringValue(resource.SpaceID)
	model.Name = types.StringValue(resource.GetName())
	model.Description = types.StringValue(resource.Description)

	tflog.Debug(ctx, "Setting Git credential state", map[string]interface{}{
		"id":                      resource.GetID(),
		"space_id":                resource.SpaceID,
		"name":                    resource.GetName(),
		"description":             resource.Description,
		"repository_restrictions": resource.RepositoryRestrictions,
	})

	// Note: We don't set the password here as it's sensitive and not returned by the API
	model.Username = types.StringValue(usernamePassword.Username)

	if resource.RepositoryRestrictions != nil {
		var allowedRepositories = make([]string, 0, len(resource.RepositoryRestrictions.AllowedRepositories))
		for _, id := range resource.RepositoryRestrictions.AllowedRepositories {
			allowedRepositories = append(allowedRepositories, id)
		}
		repositoriesList, _ := types.SetValueFrom(
			ctx,
			types.StringType,
			allowedRepositories,
		)

		model.RepositoryRestrictions = &gitCredentialRepositoryRestrictionResourceModel{
			Enabled:             types.BoolValue(resource.RepositoryRestrictions.Enabled),
			AllowedRepositories: repositoriesList,
		}
	} else { //Default to disabled if resource doesn't have it
		model.RepositoryRestrictions = &gitCredentialRepositoryRestrictionResourceModel{
			Enabled:             types.BoolValue(false),
			AllowedRepositories: types.SetValueMust(types.StringType, make([]attr.Value, 0)),
		}
	}

	tflog.Debug(ctx, "Git credential state set", map[string]interface{}{
		"id":                      model.ID.ValueString(),
		"name":                    model.Name.ValueString(),
		"space_id":                model.SpaceID.ValueString(),
		"type":                    model.Type.ValueString(),
		"description":             model.Description.ValueString(),
		"username":                model.Username.ValueString(),
		"repository_restrictions": model.RepositoryRestrictions,
	})
	return nil
}
