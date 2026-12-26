package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	frameworkpath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type dockerContainerRegistryFeedTypeResource struct {
	*Config
}

func NewDockerContainerRegistryFeedResource() resource.Resource {
	return &dockerContainerRegistryFeedTypeResource{}
}

var (
	_ resource.ResourceWithImportState    = &dockerContainerRegistryFeedTypeResource{}
	_ resource.ResourceWithModifyPlan     = &dockerContainerRegistryFeedTypeResource{}
	_ resource.ResourceWithValidateConfig = &dockerContainerRegistryFeedTypeResource{}
)

func (r *dockerContainerRegistryFeedTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("docker_container_registry")
}

func (r *dockerContainerRegistryFeedTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.DockerContainerRegistryFeedSchema{}.GetResourceSchema()
}

func (r *dockerContainerRegistryFeedTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ValidateConfig warns about combinations that Octopus stores and a deployment can't use.
func (r *dockerContainerRegistryFeedTypeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data schemas.DockerContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// These have no path, because Terraform would then print the line of the configuration with the credential.
	if !data.Username.IsUnknown() && !data.Password.IsUnknown() {
		if !data.Username.IsNull() && data.Password.IsNull() {
			resp.Diagnostics.AddWarning("The username has no password",
				"username is set without password. Every deployment that pulls an image from this feed fails, unless Octopus already holds a password for it. "+
					"Set the password, or remove the username for a registry that allows anonymous pulls.")
		}
		if data.Username.IsNull() && !data.Password.IsNull() {
			resp.Diagnostics.AddWarning("The password has no username",
				"password is set without username. Octopus sends it with an empty username when it looks up versions, and a deployment pulls the images without logging in. Set the username as well.")
		}
	}

	path := schemas.ContainerRegistryURLPath(data.FeedUri)
	if data.FeedUri.IsUnknown() || path == "" {
		return
	}
	version := path[strings.LastIndex(path, "/")+1:]
	if configured := data.APIVersion.ValueString(); (version == "v1" || version == "v2") && (configured == "v1" || configured == "v2") && configured != version {
		resp.Diagnostics.AddAttributeWarning(frameworkpath.Root("feed_uri"), "The URL has another API version",
			fmt.Sprintf("feed_uri ends in /%s and api_version is %s. Octopus then adds the version to the URL again, and the registry does not know that address. Leave the version out of feed_uri.", version, configured))
	}
	if !data.RegistryPath.IsUnknown() && data.RegistryPath.ValueString() == "" {
		resp.Diagnostics.AddAttributeWarning(frameworkpath.Root("feed_uri"), "Deployments pull the images from this URL with its path",
			fmt.Sprintf("feed_uri has the path /%s, so a deployment pulls <host>/%s/<package>:<version>, which is rarely the name of the image. "+
				"Leave out /v1 or /v2, because Octopus adds them. When the registry needs the path, set registry_path to what is in front of the package in a docker pull command, such as registry.example.org.", path, path))
	}
}

// ModifyPlan warns about an update that would send a password only Octopus knows somewhere else. The update refuses it.
// An error here would also block a destroy, which starts with a normal plan.
func (r *dockerContainerRegistryFeedTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || r.Config == nil {
		return
	}

	var plan, state *schemas.DockerContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	// A replacement is planned again as a new feed.
	if resp.Diagnostics.HasError() || !strings.EqualFold(plan.SpaceID.ValueString(), state.SpaceID.ValueString()) {
		return
	}
	// The update reports a feed that can't be read.
	if problem, err := r.passwordProblem(plan, state); err == nil && problem != "" {
		resp.Diagnostics.AddWarning("The apply is going to refuse this change", problem)
	}
}

// passwordProblem says why an update must not keep the password that Octopus holds. Neither the plan nor the state has
// it after an import, when the configuration leaves it out or ignores changes to it.
func (r *dockerContainerRegistryFeedTypeResource) passwordProblem(plan, state *schemas.DockerContainerRegistryFeedTypeResourceModel) (string, error) {
	changed := dockerContainerRegistryPasswordMove(plan, state)
	if changed == "" {
		return "", nil
	}

	feed, err := feeds.GetByID(r.Config.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		return "", err
	}
	if password := feed.GetPassword(); password == nil || !password.HasValue {
		return "", nil
	}
	return fmt.Sprintf("Octopus holds a password for the feed %s that Terraform does not know, and would use it with the new %s. "+
		"Set password, and remove it from ignore_changes, for this change.", state.ID.ValueString(), changed), nil
}

// dockerContainerRegistryPasswordMove names the attribute that would give an unknown password to another server or user.
func dockerContainerRegistryPasswordMove(plan, state *schemas.DockerContainerRegistryFeedTypeResourceModel) string {
	if !plan.Password.IsNull() || !state.Password.IsNull() || plan.Username.IsNull() {
		return ""
	}
	switch {
	case !plan.Username.IsUnknown() && strings.TrimSpace(plan.Username.ValueString()) != strings.TrimSpace(state.Username.ValueString()):
		return "username"
	case plan.FeedUri.IsUnknown() || plan.RegistryPath.IsUnknown():
		// The update checks this again.
		return ""
	case !isSameFeedServer(plan.FeedUri.ValueString(), state.FeedUri.ValueString()):
		return "feed_uri"
	case !isSameFeedServer(containerRegistryPullAddress(plan.RegistryPath, plan.FeedUri), containerRegistryPullAddress(state.RegistryPath, state.FeedUri)):
		return "registry_path"
	}
	return ""
}

func (r *dockerContainerRegistryFeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.DockerContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	dockerContainerRegistryFeed, err := createDockerContainerRegistryFeedResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to create docker container registry feed", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating Docker Container Registry feed: %s", dockerContainerRegistryFeed.GetName()))

	client := r.Config.Client
	createdFeed, err := feeds.Add(client, dockerContainerRegistryFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create docker container registry feed", err.Error())
		return
	}

	typedCreatedFeed, err := internal.AsFeed[*feeds.DockerContainerRegistry](createdFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create docker container registry feed", err.Error())
		return
	}
	updateDataFromDockerContainerRegistryFeed(data, feedSpaceID(data.SpaceID, createdFeed.GetSpaceID()), typedCreatedFeed)

	tflog.Info(ctx, fmt.Sprintf("Docker Container Registry feed created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *dockerContainerRegistryFeedTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.DockerContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading Docker Container Registry feed (%s)", data.ID))

	client := r.Config.Client
	feed, err := feeds.GetByID(client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "docker container registry feed"); err != nil {
			resp.Diagnostics.AddError("unable to load docker container registry feed", err.Error())
		}
		return
	}

	dockerContainerRegistry, err := internal.AsFeed[*feeds.DockerContainerRegistry](feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to load docker container registry feed", err.Error())
		return
	}
	data.Password = feedStoredPassword(data.Password, dockerContainerRegistry.Password)
	updateDataFromDockerContainerRegistryFeed(data, feedSpaceID(data.SpaceID, feed.GetSpaceID()), dockerContainerRegistry)

	tflog.Info(ctx, fmt.Sprintf("Docker Container Registry feed read (%s)", dockerContainerRegistry.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *dockerContainerRegistryFeedTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.DockerContainerRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating docker container registry feed '%s'", data.ID.ValueString()))

	feed, err := createDockerContainerRegistryFeedResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to load docker container registry feed", err.Error())
		return
	}
	feed.ID = state.ID.ValueString()

	// The addresses and the username can be unknown while planning.
	problem, err := r.passwordProblem(data, state)
	if err != nil {
		resp.Diagnostics.AddError("unable to load docker container registry feed", err.Error())
		return
	}
	if problem != "" {
		resp.Diagnostics.AddError("The registry has a password that the plan does not name", problem)
		return
	}
	if feed.Username != "" {
		feed.Password = feedPasswordUpdate(data.Password, state.Password)
	}

	tflog.Info(ctx, fmt.Sprintf("updating Docker Container Registry feed (%s)", data.ID))

	client := r.Config.Client
	updatedFeed, err := updateContainerRegistry(client, feed, data.APIVersion.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("unable to update docker container registry feed", err.Error())
		return
	}

	typedUpdatedFeed, err := internal.AsFeed[*feeds.DockerContainerRegistry](updatedFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update docker container registry feed", err.Error())
		return
	}
	updateDataFromDockerContainerRegistryFeed(data, feedSpaceID(data.SpaceID, updatedFeed.GetSpaceID()), typedUpdatedFeed)

	tflog.Info(ctx, fmt.Sprintf("Docker Container Registry feed updated (%s)", data.ID))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *dockerContainerRegistryFeedTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.DockerContainerRegistryFeedTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := feeds.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete docker container registry feed", err.Error())
		return
	}
}

func createDockerContainerRegistryFeedResourceFromData(data *schemas.DockerContainerRegistryFeedTypeResourceModel) (*feeds.DockerContainerRegistry, error) {
	feed, err := feeds.NewDockerContainerRegistry(data.Name.ValueString())
	if err != nil {
		return nil, err
	}

	feed.ID = data.ID.ValueString()
	feed.FeedURI = strings.TrimSpace(data.FeedUri.ValueString())

	if !data.DownloadAttempts.IsNull() && data.DownloadAttempts.ValueInt64() > 0 {
		feed.DownloadAttempts = int(data.DownloadAttempts.ValueInt64())
	}
	if !data.DownloadRetryBackoffSeconds.IsNull() && data.DownloadRetryBackoffSeconds.ValueInt64() >= 0 {
		feed.DownloadRetryBackoffSeconds = int(data.DownloadRetryBackoffSeconds.ValueInt64())
	}

	var packageAcquisitionLocationOptions []string
	for _, element := range data.PackageAcquisitionLocationOptions.Elements() {
		packageAcquisitionLocationOptions = append(packageAcquisitionLocationOptions, element.(types.String).ValueString())
	}

	feed.PackageAcquisitionLocationOptions = packageAcquisitionLocationOptions
	feed.Password = core.NewSensitiveValue(data.Password.ValueString())
	feed.SpaceID = data.SpaceID.ValueString()
	// Octopus stores the white space, and the registry refuses such a username.
	feed.Username = strings.TrimSpace(data.Username.ValueString())
	feed.APIVersion = data.APIVersion.ValueString()
	feed.RegistryPath = data.RegistryPath.ValueString()

	return feed, nil
}

func updateDataFromDockerContainerRegistryFeed(data *schemas.DockerContainerRegistryFeedTypeResourceModel, spaceId string, feed *feeds.DockerContainerRegistry) {
	data.DownloadAttempts = types.Int64Value(int64(schemas.DownloadAttemptsOrDefault(feed.DownloadAttempts)))
	data.DownloadRetryBackoffSeconds = containerRegistryBackoff(data.DownloadRetryBackoffSeconds, feed.DownloadRetryBackoffSeconds)
	data.FeedUri = feedOptionalString(data.FeedUri, feed.FeedURI)
	data.SpaceID = types.StringValue(spaceId)
	data.APIVersion = containerRegistryAPIVersion(data.APIVersion, data.Name, feed.APIVersion)
	data.Name = types.StringValue(feed.Name)
	data.RegistryPath = feedExactString(data.RegistryPath, feed.RegistryPath)
	data.Username = dockerContainerRegistryUsername(data.Username, feed.Username)

	packageAcquisitionLocationOptionsList := make([]attr.Value, len(feed.PackageAcquisitionLocationOptions))
	for i, option := range feed.PackageAcquisitionLocationOptions {
		packageAcquisitionLocationOptionsList[i] = types.StringValue(option)
	}

	var packageAcquisitionLocationOptionsListValue, _ = types.ListValue(types.StringType, packageAcquisitionLocationOptionsList)
	data.PackageAcquisitionLocationOptions = packageAcquisitionLocationOptionsListValue
	data.ID = types.StringValue(feed.ID)
}

// dockerContainerRegistryUsername shows white space around the username, which Octopus stores and sends. The provider
// never writes it, so a feed that has it comes from an old version or was changed in Octopus.
func dockerContainerRegistryUsername(current types.String, answered string) types.String {
	if strings.TrimSpace(answered) == answered {
		return feedOptionalString(current, answered)
	}
	if current.ValueString() == answered {
		// The configuration has the same white space, and this makes the plan write it again.
		return types.StringNull()
	}
	return types.StringValue(answered)
}

func (*dockerContainerRegistryFeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFeed(ctx, req, resp)
}
