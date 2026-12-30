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
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type pyPiFeedTypeResource struct {
	*Config
}

func NewPyPiFeedResource() resource.Resource {
	return &pyPiFeedTypeResource{}
}

var (
	_ resource.ResourceWithImportState    = &pyPiFeedTypeResource{}
	_ resource.ResourceWithModifyPlan     = &pyPiFeedTypeResource{}
	_ resource.ResourceWithValidateConfig = &pyPiFeedTypeResource{}
)

// ValidateConfig warns about credentials Octopus stores and sends to a PyPI index in a shape it refuses,
// or corrupts on the wire, so the feed can never download a package.
func (r *pyPiFeedTypeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data schemas.PyPiFeedTypeResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !data.Username.IsUnknown() && !data.Password.IsUnknown() &&
		strings.TrimSpace(data.Username.ValueString()) != "" &&
		(data.Password.IsNull() || strings.TrimSpace(data.Password.ValueString()) == "") {
		resp.Diagnostics.AddWarning("The username has no password",
			"username is set without a password. Octopus authenticates with it as Basic authentication with an empty "+
				"password, which a PyPI index that requires authentication refuses, so the feed never downloads a package. "+
				"Set the password, or remove the username for an index served anonymously.")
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
				"Octopus encodes the credentials of the feed as ASCII when it authenticates with the index, and replaces "+
					"every character it does not know with a question mark, so the index receives a different credential "+
					"than the one configured.")
		}
	}
}

// ModifyPlan warns about an update that would send a password only Octopus knows somewhere else. The update refuses it.
// An error here would also block a destroy, which starts with a normal plan.
func (r *pyPiFeedTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || r.Config == nil {
		return
	}

	var plan, state *schemas.PyPiFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !strings.EqualFold(plan.SpaceID.ValueString(), state.SpaceID.ValueString()) {
		return
	}
	if problem, err := r.pyPiPasswordProblem(plan, state); err == nil && problem != "" {
		resp.Diagnostics.AddWarning("The apply is going to refuse this change", problem)
	}
}

// pyPiPasswordProblem says why an update must not keep the password that Octopus holds. Neither the plan nor the
// state has it after an import, when the configuration leaves it out or ignores changes to it.
func (r *pyPiFeedTypeResource) pyPiPasswordProblem(plan, state *schemas.PyPiFeedTypeResourceModel) (string, error) {
	changed := pyPiPasswordMove(plan, state)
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

// pyPiPasswordMove names the attribute that would give an unknown password to another server or user.
func pyPiPasswordMove(plan, state *schemas.PyPiFeedTypeResourceModel) string {
	if !plan.Password.IsNull() || !state.Password.IsNull() || plan.Username.IsNull() || plan.FeedUri.IsNull() {
		return ""
	}
	switch {
	case !plan.Username.IsUnknown() && strings.TrimSpace(plan.Username.ValueString()) != strings.TrimSpace(state.Username.ValueString()):
		return "username"
	case plan.FeedUri.IsUnknown():
		return ""
	case !isSameFeedServer(plan.FeedUri.ValueString(), state.FeedUri.ValueString()):
		return "feed_uri"
	}
	return ""
}

func (r *pyPiFeedTypeResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("pypi_feed")
}

func (r *pyPiFeedTypeResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.PyPiFeedSchema{}.GetResourceSchema()
}

func (r *pyPiFeedTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = ResourceConfiguration(req, resp)
}

func (r *pyPiFeedTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *schemas.PyPiFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	pyPiFeed, err := createPyPiResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to create PyPI feed", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("creating PyPI feed: %s", pyPiFeed.GetName()))

	client := r.Config.Client
	createdFeed, err := feeds.Add(client, pyPiFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create PyPI feed", err.Error())
		return
	}

	typedCreatedFeed, err := internal.AsFeed[*feeds.PyPiFeed](createdFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to create PyPI feed", err.Error())
		return
	}
	updateDataFromPyPiFeed(data, feedSpaceID(data.SpaceID, createdFeed.GetSpaceID()), typedCreatedFeed)

	tflog.Info(ctx, fmt.Sprintf("PyPI feed created (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *pyPiFeedTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *schemas.PyPiFeedTypeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("reading PyPI feed (%s)", data.ID))

	client := r.Config.Client
	feed, err := feeds.GetByID(client, data.SpaceID.ValueString(), data.ID.ValueString())
	if err != nil {
		if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "pypi feed"); err != nil {
			resp.Diagnostics.AddError("unable to load PyPI feed", err.Error())
		}
		return
	}

	pyPiFeed, err := internal.AsFeed[*feeds.PyPiFeed](feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to load PyPI feed", err.Error())
		return
	}
	updateDataFromPyPiFeed(data, feedSpaceID(data.SpaceID, feed.GetSpaceID()), pyPiFeed)
	// Octopus only says whether it holds a password, so a password removed there is invisible unless the state forgets it.
	data.Password = feedStoredPassword(data.Password, pyPiFeed.GetPassword())

	tflog.Info(ctx, fmt.Sprintf("PyPI feed read (%s)", pyPiFeed.GetID()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *pyPiFeedTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, state *schemas.PyPiFeedTypeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("updating PyPI feed '%s'", data.ID.ValueString()))

	if problem, err := r.pyPiPasswordProblem(data, state); err != nil {
		resp.Diagnostics.AddError("unable to load PyPI feed", err.Error())
		return
	} else if problem != "" {
		resp.Diagnostics.AddError("unable to update PyPI feed", problem)
		return
	}

	feed, err := createPyPiResourceFromData(data)
	if err != nil {
		resp.Diagnostics.AddError("unable to load PyPI feed", err.Error())
		return
	}
	feed.ID = state.ID.ValueString()
	// The password is write-only: an update that names none keeps the one Octopus holds, as after an import, and one
	// removed from a configuration that the state still names is cleared.
	feed.Password = feedPasswordUpdate(data.Password, state.Password)
	feed.SetPassword(feed.Password)

	tflog.Info(ctx, fmt.Sprintf("updating PyPI feed (%s)", data.ID))

	client := r.Config.Client
	updatedFeed, err := feeds.Update(client, feed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update PyPI feed", err.Error())
		return
	}

	typedUpdatedFeed, err := internal.AsFeed[*feeds.PyPiFeed](updatedFeed)
	if err != nil {
		resp.Diagnostics.AddError("unable to update PyPI feed", err.Error())
		return
	}
	updateDataFromPyPiFeed(data, feedSpaceID(data.SpaceID, updatedFeed.GetSpaceID()), typedUpdatedFeed)

	tflog.Info(ctx, fmt.Sprintf("PyPI feed updated (%s)", data.ID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *pyPiFeedTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data schemas.PyPiFeedTypeResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := feeds.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("unable to delete PyPI feed", err.Error())
		return
	}
}

func createPyPiResourceFromData(data *schemas.PyPiFeedTypeResourceModel) (*feeds.PyPiFeed, error) {
	feed, err := feeds.NewPyPiFeed(data.Name.ValueString(), data.FeedUri.ValueString())
	if err != nil {
		return nil, err
	}

	feed.ID = data.ID.ValueString()
	feed.DownloadAttempts = int(data.DownloadAttempts.ValueInt64())
	feed.DownloadRetryBackoffSeconds = int(data.DownloadRetryBackoffSeconds.ValueInt64())
	feed.FeedURI = data.FeedUri.ValueString()

	if !data.PackageAcquisitionLocationOptions.IsNull() && !data.PackageAcquisitionLocationOptions.IsUnknown() {
		var packageAcquisitionLocationOptions []string
		for _, element := range data.PackageAcquisitionLocationOptions.Elements() {
			packageAcquisitionLocationOptions = append(packageAcquisitionLocationOptions, element.(types.String).ValueString())
		}
		feed.PackageAcquisitionLocationOptions = packageAcquisitionLocationOptions
	}

	// PyPiFeed declares a username and a password that hide those of the embedded
	// feed. The client sends the first pair when it creates a feed and the embedded
	// pair when it updates one, so both have to be set.
	feed.Password = core.NewSensitiveValue(data.Password.ValueString())
	feed.SetPassword(feed.Password)
	feed.SpaceID = data.SpaceID.ValueString()
	feed.Username = data.Username.ValueString()
	feed.SetUsername(feed.Username)

	return feed, nil
}

func updateDataFromPyPiFeed(data *schemas.PyPiFeedTypeResourceModel, spaceId string, feed *feeds.PyPiFeed) {
	data.DownloadAttempts = types.Int64Value(int64(feed.DownloadAttempts))
	data.DownloadRetryBackoffSeconds = types.Int64Value(int64(feed.DownloadRetryBackoffSeconds))
	data.FeedUri = feedOptionalString(data.FeedUri, feed.FeedURI)
	data.Name = types.StringValue(feed.Name)
	data.SpaceID = types.StringValue(spaceId)
	data.Username = feedOptionalString(data.Username, feed.GetUsername())

	if feed.PackageAcquisitionLocationOptions != nil {
		packageAcquisitionLocationOptionsList := make([]attr.Value, len(feed.PackageAcquisitionLocationOptions))
		for i, option := range feed.PackageAcquisitionLocationOptions {
			packageAcquisitionLocationOptionsList[i] = types.StringValue(option)
		}

		var packageAcquisitionLocationOptionsListValue, _ = types.ListValue(types.StringType, packageAcquisitionLocationOptionsList)
		data.PackageAcquisitionLocationOptions = packageAcquisitionLocationOptionsListValue
	}

	data.ID = types.StringValue(feed.ID)
}

func (*pyPiFeedTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importFeed(ctx, req, resp)
}
