package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type ociRegistryFeedTypeResource struct {
	*Config
}

func NewOCIRegistryFeedResource() resource.Resource {
	return &ociRegistryFeedTypeResource{}
}

var (
	_ resource.ResourceWithImportState    = &ociRegistryFeedTypeResource{}
	_ resource.ResourceWithValidateConfig = &ociRegistryFeedTypeResource{}
	_ resource.ResourceWithModifyPlan     = &ociRegistryFeedTypeResource{}
)

// ValidateConfig warns about credentials Octopus stores and then sends to the registry in a shape it cannot use, or
// corrupts on the way there.
func (r *ociRegistryFeedTypeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data schemas.OCIRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// These have no path, because Terraform would then print the line of the configuration with the credential.
	username, password := strings.TrimSpace(data.Username.ValueString()), strings.TrimSpace(data.Password.ValueString())
	if username != "" && !data.Password.IsUnknown() && (data.Password.IsNull() || password == "") {
		resp.Diagnostics.AddWarning("The username has no password",
			"username is set without a password. Octopus sends the pair as Basic authentication with an empty password, "+
				"so a registry that requires authentication refuses the feed. Set the password, or remove the username "+
				"for a registry that can be read anonymously.")
	}
	if password != "" && !data.Username.IsUnknown() && (data.Username.IsNull() || username == "") {
		resp.Diagnostics.AddWarning("The password has no username",
			"password is set without a username. Octopus sends it as Basic authentication with an empty user name, which "+
				"most registries refuse; registries that take a token expect it as the password of the account the token "+
				"was minted for. Set the username as well.")
	}

	for _, credential := range []struct {
		label string
		value types.String
	}{{"username", data.Username}, {"password", data.Password}} {
		if credential.value.IsUnknown() || credential.value.IsNull() {
			continue
		}
		if strings.ContainsFunc(credential.value.ValueString(), func(r rune) bool { return r > unicode.MaxASCII }) {
			resp.Diagnostics.AddWarning("The "+credential.label+" carries characters outside ASCII",
				"Octopus encodes the credentials of the feed as ASCII when it authenticates with the registry, and "+
					"replaces every character it does not know with a question mark, so the registry receives a different "+
					"credential than the one configured.")
		}
		if value := credential.value.ValueString(); strings.TrimSpace(value) != value && strings.TrimSpace(value) != "" {
			resp.Diagnostics.AddWarning("The "+credential.label+" has surrounding white space",
				"Octopus stores this feed's credentials exactly as they are written and does not trim them, so the "+
					"registry authenticates with the white space included and refuses the feed. Use trimspace() around "+
					"file() or a variable.")
		}
	}
}

func (r *ociRegistryFeedTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("oci_registry_feed")
}

func (r *ociRegistryFeedTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.OCIRegistryFeedSchema{}.GetResourceSchema()
}

func (r *ociRegistryFeedTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

// ModifyPlan warns about an update that would send a password only Octopus knows to another registry. The update
// refuses it. An error here would also block a destroy, which starts with a normal plan.
func (r *ociRegistryFeedTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || r.Config == nil {
		return
	}

	var plan, state *schemas.OCIRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	// A replacement is planned again as a new feed.
	if resp.Diagnostics.HasError() || !strings.EqualFold(plan.SpaceID.ValueString(), state.SpaceID.ValueString()) {
		return
	}
	if problem, err := r.passwordProblem(plan, state); err == nil && problem != "" {
		resp.Diagnostics.AddWarning("The apply is going to refuse this change", problem)
	}
}

// passwordProblem says why an update must not keep the password Octopus holds for another registry. Neither the plan
// nor the state names it after an import, when the configuration leaves it out or ignores changes to it.
func (r *ociRegistryFeedTypeResource) passwordProblem(plan, state *schemas.OCIRegistryFeedTypeResourceModel) (string, error) {
	if !plan.Password.IsNull() || !state.Password.IsNull() || plan.FeedUri.IsUnknown() {
		return "", nil
	}
	if isSameFeedServer(plan.FeedUri.ValueString(), state.FeedUri.ValueString()) {
		return "", nil
	}

	feed, err := feeds.GetByID(r.Config.Client, state.SpaceID.ValueString(), state.ID.ValueString())
	if err != nil {
		return "", err
	}
	if password := feed.GetPassword(); password == nil || !password.HasValue {
		return "", nil
	}
	return fmt.Sprintf("Octopus holds a password for the feed %s that Terraform does not know, and would send it to the new %s. "+
		"Set password, and remove it from ignore_changes, for this change.", state.ID.ValueString(), plan.FeedUri.ValueString()), nil
}

func (r *ociRegistryFeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.OCIRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	feed, err := createOCIRegistryResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to create OCI Registry feed", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating OCI Registry feed: %s", feed.GetName()))

	client := r.Config.Client
	createdFeed, err := feeds.Add(client, feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create OCI Registry feed", err.Error())
		return
	}

	typedCreatedFeed, err := internal.AsFeed[*feeds.OCIRegistryFeed](createdFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create OCI Registry feed", err.Error())
		return
	}
	updateDataFromOCIRegistryFeed(data, feedSpaceID(data.SpaceID, createdFeed.GetSpaceID()), typedCreatedFeed)

	tflog.Info(ctx, fmt.Sprintf("OCI Registry feed created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ociRegistryFeedTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.OCIRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading OCI Registry feed (%s)", data.ID))

	client := r.Config.Client
	feed, err := feeds.GetByID(client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "OCI Registry feed"); err != nil {
			resp.Diagnostics.AddError("unable to load OCI Registry feed", err.Error())
		}
		return
	}

	loadedFeed, err := internal.AsFeed[*feeds.OCIRegistryFeed](feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to load OCI Registry feed", err.Error())
		return
	}
	updateDataFromOCIRegistryFeed(data, feedSpaceID(data.SpaceID, feed.GetSpaceID()), loadedFeed)
	// Octopus only says whether it holds a password, so a password removed there is invisible unless the state forgets it.
	data.Password = feedStoredPassword(data.Password, loadedFeed.Password)

	tflog.Info(ctx, fmt.Sprintf("OCI Registry feed read (%s)", loadedFeed.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ociRegistryFeedTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.OCIRegistryFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating OCI Registry feed '%s'", data.ID.ValueString()))

	feed, err := createOCIRegistryResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to load OCI Registry feed", err.Error())
		return
	}
	feed.ID = state.ID.ValueString()

	// The addresses can be unknown while planning, so this is checked again here.
	problem, err := r.passwordProblem(data, state)
	if err != nil {
		resp.Diagnostics.AddError("unable to load OCI Registry feed", err.Error())
		return
	}
	if problem != "" {
		resp.Diagnostics.AddError("The registry has a password that the plan does not name", problem)
		return
	}
	// The password is write-only: an update that names none keeps the one Octopus holds, as after an import, and one
	// removed from a configuration that the state still names is cleared.
	feed.Password = feedPasswordUpdate(data.Password, state.Password)

	tflog.Info(ctx, fmt.Sprintf("updating OCI Registry feed (%s)", data.ID))

	client := r.Config.Client
	updatedFeed, err := feeds.Update(client, feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update OCI Registry feed", err.Error())
		return
	}

	typedUpdatedFeed, err := internal.AsFeed[*feeds.OCIRegistryFeed](updatedFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update OCI Registry feed", err.Error())
		return
	}
	updateDataFromOCIRegistryFeed(data, feedSpaceID(data.SpaceID, updatedFeed.GetSpaceID()), typedUpdatedFeed)

	tflog.Info(ctx, fmt.Sprintf("OCI Registry feed updated (%s)", data.ID))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ociRegistryFeedTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.OCIRegistryFeedTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := feeds.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete OCI Registry feed", err.Error())
		return
	}
}

func createOCIRegistryResourceFromData(data *schemas.OCIRegistryFeedTypeResourceModel) (*feeds.OCIRegistryFeed, error) {
	feed, err := feeds.NewOCIRegistryFeed(data.Name.ValueString())
	if err != nil {
		return nil, err
	}

	feed.ID = data.ID.ValueString()
	feed.FeedURI = data.FeedUri.ValueString()

	feed.Username = data.Username.ValueString()
	feed.Password = core.NewSensitiveValue(data.Password.ValueString())
	feed.SpaceID = data.SpaceID.ValueString()

	return feed, nil
}

func updateDataFromOCIRegistryFeed(data *schemas.OCIRegistryFeedTypeResourceModel, spaceId string, feed *feeds.OCIRegistryFeed) {
	data.FeedUri = feedOptionalString(data.FeedUri, feed.FeedURI)
	data.Name = types.StringValue(feed.Name)
	data.SpaceID = types.StringValue(spaceId)
	data.Username = feedOptionalString(data.Username, feed.Username)

	data.ID = types.StringValue(feed.ID)
}

func (*ociRegistryFeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFeed(ctx, req, resp)
}
