package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const azureContainerRegistryFeedTemplate = "/api/{spaceId}/feeds{/id}"

type azureContainerRegistryFeedTypeResource struct {
	*Config
}

func NewAzureContainerRegistryFeedResource() resource.Resource {
	return &azureContainerRegistryFeedTypeResource{}
}

var (
	_ resource.ResourceWithImportState    = &azureContainerRegistryFeedTypeResource{}
	_ resource.ResourceWithModifyPlan     = &azureContainerRegistryFeedTypeResource{}
	_ resource.ResourceWithValidateConfig = &azureContainerRegistryFeedTypeResource{}
)

func (r *azureContainerRegistryFeedTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("azure_container_registry")
}

func (r *azureContainerRegistryFeedTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.AzureContainerRegistryFeedSchema{}.GetResourceSchema()
}

func (r *azureContainerRegistryFeedTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ValidateConfig checks the credentials. Octopus stores any combination. It uses the username when there is one, and
// OpenID Connect otherwise, also for a registry without any credentials.
func (r *azureContainerRegistryFeedTypeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var username, password, feedURI types.String
	var oidc types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("username"), &username)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("password"), &password)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("feed_uri"), &feedURI)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("oidc_authentication"), &oidc)...)
	if resp.Diagnostics.HasError() || username.IsUnknown() {
		return
	}

	// None of these has the path of a credential, because Terraform would then print that line of the configuration.
	if !username.IsNull() {
		if password.IsNull() {
			resp.Diagnostics.AddError("The username has no password", "password is required when username is set.")
		}
		return
	}
	if oidc.IsUnknown() {
		return
	}
	if oidc.IsNull() {
		if password.IsUnknown() {
			return
		}
		if !password.IsNull() {
			resp.Diagnostics.AddError("The password has no username", "username is required when password is set.")
			return
		}
		resp.Diagnostics.AddWarning("Octopus cannot use an Azure Container Registry without credentials",
			"The registry has no username and no oidc_authentication. Octopus then tries OpenID Connect without a client and a tenant, "+
				"so every search and version lookup fails, also when the registry allows anonymous pulls. Set the credentials, or use "+
				"octopusdeploy_docker_container_registry for anonymous access.")
		return
	}

	if !password.IsNull() && !password.IsUnknown() {
		resp.Diagnostics.AddWarning("The password is not used", "password is set without username, so the registry uses oidc_authentication. The password is not sent to Octopus.")
	}
	var missing []string
	for _, name := range []string{"client_id", "tenant_id"} {
		if value, ok := oidc.Attributes()[name].(types.String); ok && !value.IsUnknown() && strings.TrimSpace(value.ValueString()) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		resp.Diagnostics.AddAttributeWarning(path.Root("oidc_authentication"), "The OpenID Connect settings are incomplete",
			fmt.Sprintf("oidc_authentication has no %s. Octopus stores that, but Azure then refuses to issue a token.", strings.Join(missing, " and no ")))
	}
	if schemas.HasURLPath(feedURI) {
		resp.Diagnostics.AddAttributeWarning(path.Root("feed_uri"), "The URL should not have a path or end in a slash",
			"With oidc_authentication, Octopus adds /oauth2/exchange and /oauth2/token to the text of this URL. Use only the address of the registry, such as https://example.azurecr.io.")
	}
}

// ModifyPlan warns about an update that would use a password only Octopus knows for something else. The update refuses
// it. An error here would also block a destroy, which starts with a normal plan.
func (r *azureContainerRegistryFeedTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var plan, state *schemas.AzureContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	// A replacement is planned again as a new feed, with the configured password.
	if resp.Diagnostics.HasError() || !strings.EqualFold(plan.SpaceID.ValueString(), state.SpaceID.ValueString()) {
		return
	}
	if problem := azureContainerRegistryPasswordProblem(plan, state); problem != "" {
		resp.Diagnostics.AddWarning("The apply is going to refuse this change", problem)
	}
}

// azureContainerRegistryPasswordProblem says why an update must not send a password that is not in the plan to another server, or use
// it for another user. It is missing from the plan of an imported feed when the configuration ignores changes to it.
func azureContainerRegistryPasswordProblem(plan, state *schemas.AzureContainerRegistryFeedTypeResourceModel) string {
	if !plan.Password.IsNull() || plan.Username.ValueString() == "" {
		return ""
	}

	changed := ""
	switch {
	case strings.TrimSpace(plan.Username.ValueString()) != strings.TrimSpace(state.Username.ValueString()):
		changed = "username"
	case plan.FeedUri.IsUnknown() || plan.RegistryPath.IsUnknown():
		// The update checks this again.
		return ""
	case !isSameFeedServer(plan.FeedUri.ValueString(), state.FeedUri.ValueString()):
		changed = "feed_uri"
	case !isSameFeedServer(containerRegistryPullAddress(plan.RegistryPath, plan.FeedUri), containerRegistryPullAddress(state.RegistryPath, state.FeedUri)):
		changed = "registry_path"
	default:
		return ""
	}
	return fmt.Sprintf("%s changes, but the plan has no password, and Octopus would use the one it holds with the new value. Remove password from ignore_changes for this change.", changed)
}

// containerRegistryPullAddress is where a deployment pulls the images, and sends the credentials.
func containerRegistryPullAddress(registryPath, feedURI types.String) string {
	address := strings.TrimSpace(registryPath.ValueString())
	if address == "" {
		return feedURI.ValueString()
	}
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	return address
}

func (r *azureContainerRegistryFeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.AzureContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := createContainerRegistryFeedResourceFromAzureData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to create Azure Container Registry feed", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating Azure Container Registry feed: %s", feed.GetName()))

	createdFeed, err := newclient.Add[feeds.FeedResource](r.Config.Client, azureContainerRegistryFeedTemplate, data.SpaceID.ValueString(), feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create Azure Container Registry feed", err.Error())
		return
	}
	updateDataFromAzureContainerRegistryFeed(data, createdFeed)

	tflog.Info(ctx, fmt.Sprintf("Azure Container Registry feed created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *azureContainerRegistryFeedTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.AzureContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading Azure Container Registry feed (%s)", data.ID))

	// feeds.GetByID fails for a feed with a username and no password, and that blocked every plan and destroy.
	feed, err := newclient.GetByID[feeds.FeedResource](r.Config.Client, azureContainerRegistryFeedTemplate, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "azure container registry feed"); err != nil {
			resp.Diagnostics.AddError("unable to load Azure Container Registry feed", err.Error())
		}
		return
	}
	switch feed.GetFeedType() {
	case feeds.FeedTypeAzureContainerRegistry:
	case feeds.FeedTypeDocker:
		// Old versions of the provider and the server stored these registries as Docker feeds.
		resp.Diagnostics.AddWarning("This resource will be updated from a Docker Feed to an ACR feed on it's next update", "This Azure Container Registry feed has been created as a docker container. This issue was resolved with https://github.com/OctopusDeploy/terraform-provider-octopusdeploy/issues/39. On the next update this resource will be updated to an Azure Container Registry feed type.")
	default:
		resp.Diagnostics.AddError("unable to load Azure Container Registry feed",
			fmt.Sprintf("feed %s is a %s feed, which this resource cannot manage", feed.GetID(), feed.GetFeedType()))
		return
	}

	if feed.Username != "" {
		data.Password = feedStoredPassword(data.Password, feed.Password)
		if strings.TrimSpace(feed.Username) != feed.Username && data.Username.ValueString() == feed.Username {
			// An old version of the provider sent the white space. The registry refuses such a username, and this makes the
			// plan write it again.
			data.Username = types.StringNull()
			feed.Username = ""
		}
	}
	updateDataFromAzureContainerRegistryFeed(data, feed)

	tflog.Info(ctx, fmt.Sprintf("Azure Container Registry feed read (%s)", feed.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *azureContainerRegistryFeedTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.AzureContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The addresses and the username can be unknown while planning.
	if problem := azureContainerRegistryPasswordProblem(data, state); problem != "" {
		resp.Diagnostics.AddError("The registry has a password that the plan does not name", problem)
		return
	}

	feed, err := createContainerRegistryFeedResourceFromAzureData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to update Azure Container Registry feed", err.Error())
		return
	}
	feed.ID = state.ID.ValueString()

	if err := r.ensureFeedIsAzureContainerRegistry(ctx, feed, data.SpaceID.ValueString()); err != nil {
		resp.Diagnostics.AddError("unable to update Azure Container Registry feed", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("updating Azure Container Registry feed (%s)", data.ID))

	update := func() (*feeds.FeedResource, error) {
		return newclient.Update[feeds.FeedResource](r.Config.Client, azureContainerRegistryFeedTemplate, data.SpaceID.ValueString(), feed.ID, feed)
	}
	updatedFeed, err := update()
	if err == nil && feed.APIVersion != "" && updatedFeed.APIVersion == "" {
		// Octopus clears the API version in an update that changes the URI.
		updatedFeed, err = update()
	}
	if err != nil {
		resp.Diagnostics.AddError("unable to update Azure Container Registry feed", err.Error())
		return
	}
	updateDataFromAzureContainerRegistryFeed(data, updatedFeed)

	tflog.Info(ctx, fmt.Sprintf("Azure Container Registry feed updated (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *azureContainerRegistryFeedTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.AzureContainerRegistryFeedTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := feeds.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete Azure Container Registry feed", err.Error())
		return
	}
}

func createContainerRegistryFeedResourceFromAzureData(data *schemas.AzureContainerRegistryFeedTypeResourceModel) (*feeds.FeedResource, error) {
	if strings.TrimSpace(data.Name.ValueString()) == "" {
		return nil, fmt.Errorf("name is empty")
	}

	feed := feeds.NewFeedResource(data.Name.ValueString(), feeds.FeedTypeAzureContainerRegistry)
	feed.ID = data.ID.ValueString()
	feed.SpaceID = data.SpaceID.ValueString()
	feed.FeedURI = strings.TrimSpace(data.FeedUri.ValueString())
	feed.APIVersion = data.APIVersion.ValueString()
	feed.RegistryPath = data.RegistryPath.ValueString()
	feed.DownloadAttempts = int(data.DownloadAttempts.ValueInt64())
	feed.DownloadRetryBackoffSeconds = int(data.DownloadRetryBackoffSeconds.ValueInt64())

	// Octopus trims this in an update, but a create stores and uses what was sent.
	feed.Username = strings.TrimSpace(data.Username.ValueString())
	if feed.Username != "" {
		feed.Password = core.NewSensitiveValue(data.Password.ValueString())
		if data.Password.IsNull() {
			// This keeps the password Octopus holds, see azureContainerRegistryPasswordProblem.
			feed.Password = &core.SensitiveValue{HasValue: true}
		}
		return feed, nil
	}

	if data.OidcAuthentication != nil {
		feed.OidcAuthentication = feeds.NewAzureOidcAuthentication(
			data.OidcAuthentication.ClientId.ValueString(),
			data.OidcAuthentication.TenantId.ValueString(),
			data.OidcAuthentication.Audience.ValueString(),
			util.ExpandStringList(data.OidcAuthentication.SubjectKey),
		)
	}
	return feed, nil
}

func updateDataFromAzureContainerRegistryFeed(data *schemas.AzureContainerRegistryFeedTypeResourceModel, feed *feeds.FeedResource) {
	data.DownloadAttempts = types.Int64Value(int64(schemas.DownloadAttemptsOrDefault(feed.DownloadAttempts)))
	data.DownloadRetryBackoffSeconds = containerRegistryBackoff(data.DownloadRetryBackoffSeconds, feed.DownloadRetryBackoffSeconds)
	data.FeedUri = feedOptionalString(data.FeedUri, feed.FeedURI)
	data.SpaceID = types.StringValue(feedSpaceID(data.SpaceID, feed.GetSpaceID()))
	data.APIVersion = containerRegistryAPIVersion(data.APIVersion, data.Name, feed.APIVersion)
	data.Name = types.StringValue(feed.Name)
	data.RegistryPath = feedExactString(data.RegistryPath, feed.RegistryPath)
	data.Username = feedOptionalString(data.Username, feed.Username)
	data.ID = types.StringValue(feed.GetID())

	// Octopus answers an empty block for a feed without credentials, whether or not one was configured
	oidc := feed.OidcAuthentication
	if oidc != nil && (data.OidcAuthentication != nil || oidc.Audience != "" || len(oidc.SubjectKeys) > 0 || oidc.TenantId != "" || oidc.ClientId != "") {
		data.OidcAuthentication = &schemas.AzureContainerRegistryOidcAuthenticationResourceModel{
			ClientId:   types.StringValue(oidc.ClientId),
			TenantId:   types.StringValue(oidc.TenantId),
			Audience:   types.StringValue(oidc.Audience),
			SubjectKey: util.FlattenStringList(oidc.SubjectKeys),
		}
	} else {
		data.OidcAuthentication = nil
	}
}

// ensureFeedIsAzureContainerRegistry handles a legacy case where ACR feeds were created as docker feeds. Some servers
// support a change of the feed type, but map the Azure specific properties only once the type has changed.
func (r *azureContainerRegistryFeedTypeResource) ensureFeedIsAzureContainerRegistry(ctx context.Context, feed *feeds.FeedResource, spaceID string) error {
	currentFeed, err := newclient.GetByID[feeds.FeedResource](r.Config.Client, azureContainerRegistryFeedTemplate, spaceID, feed.ID)
	if err != nil || currentFeed.GetFeedType() != feeds.FeedTypeDocker {
		return err
	}

	currentFeed.SetFeedType(feeds.FeedTypeAzureContainerRegistry)
	currentFeed.Username, currentFeed.Password = feed.Username, feed.Password
	if _, err := newclient.Update[feeds.FeedResource](r.Config.Client, azureContainerRegistryFeedTemplate, spaceID, feed.ID, currentFeed); err != nil {
		return fmt.Errorf("unable to change the feed from a Docker feed to an Azure Container Registry feed: %w", err)
	}
	tflog.Info(ctx, fmt.Sprintf("Feed type updated from Docker to Azure Container Registry (%s)", feed.ID))
	return nil
}

func (*azureContainerRegistryFeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFeed(ctx, req, resp)
}
