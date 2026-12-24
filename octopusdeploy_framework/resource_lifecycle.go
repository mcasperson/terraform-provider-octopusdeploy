package octopusdeploy_framework

import (
	"context"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/lifecycles"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type lifecycleTypeResource struct {
	*Config
}

var _ resource.Resource = &lifecycleTypeResource{}
var _ resource.ResourceWithImportState = &lifecycleTypeResource{}
var _ resource.ResourceWithValidateConfig = &lifecycleTypeResource{}

type lifecycleTypeResourceModelDeprecated struct {
	SpaceID                          types.String `tfsdk:"space_id"`
	Name                             types.String `tfsdk:"name"`
	Description                      types.String `tfsdk:"description"`
	Phase                            types.List   `tfsdk:"phase"`
	ReleaseRetentionWithoutStrategy  types.List   `tfsdk:"release_retention_policy"`
	TentacleRetentionWithoutStrategy types.List   `tfsdk:"tentacle_retention_policy"`
	ReleaseRetention                 types.List   `tfsdk:"release_retention_with_strategy"`
	TentacleRetention                types.List   `tfsdk:"tentacle_retention_with_strategy"`

	schemas.ResourceModel
}

type lifecycleTypeResourceModel struct {
	SpaceID           types.String `tfsdk:"space_id"`
	Name              types.String `tfsdk:"name"`
	Description       types.String `tfsdk:"description"`
	Phase             types.List   `tfsdk:"phase"`
	ReleaseRetention  types.List   `tfsdk:"release_retention_with_strategy"`
	TentacleRetention types.List   `tfsdk:"tentacle_retention_with_strategy"`

	schemas.ResourceModel
}

func NewLifecycleResource() resource.Resource {
	return &lifecycleTypeResource{}
}

func (r *lifecycleTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	idParts := strings.Split(req.ID, "/")
	lifecycleID := idParts[len(idParts)-1]
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), lifecycleID)...)
	// Note: This implementation assumes that space_id is set at the provider level
}

func (r *lifecycleTypeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = util.GetTypeName("lifecycle")
}

func (r *lifecycleTypeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schemas.LifecycleSchema{AllowDeprecatedRetention: internal.IsDeprecatedResourceEnabled(internal.DeprecationKeyLifecycleRetentionPolicy)}.GetResourceSchema()
}

func (r *lifecycleTypeResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.Config = resourceConfiguration(req, resp)
	if r.Config != nil && !internal.IsDeprecatedResourceEnabled(internal.DeprecationKeyLifecycleRetentionPolicy) {
		resp.Diagnostics.Append(r.Config.EnsureResourceCompatibilityByVersion("lifecycle", "2025.3")...)
	}
}

func (r *lifecycleTypeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	if !internal.IsDeprecatedResourceEnabled(internal.DeprecationKeyLifecycleRetentionPolicy) {
		return
	}

	var data lifecycleTypeResourceModelDeprecated
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The server version is not known here. Create and Update check it.
	validateRetentionDeprecated(&data, &resp.Diagnostics, false)
}

func (r *lifecycleTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {

	if internal.IsDeprecatedResourceEnabled(internal.DeprecationKeyLifecycleRetentionPolicy) {
		var data *lifecycleTypeResourceModelDeprecated
		resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
		if resp.Diagnostics.HasError() {
			return
		}

		validateRetentionDeprecated(data, &resp.Diagnostics, !r.Config.IsVersionSameOrGreaterThan("2025.3"))
		if resp.Diagnostics.HasError() {
			return
		}
		retentionWithoutStratUsed := isRetentionWithoutStratUsed(data)
		isNewReleaseRetentionSet, isNewTentacleRetentionSet, isReleaseRetentionWithoutStrategySet, isTentacleRetentionWithoutStrategySet := determineWhichRetentionBlocksAreInConfigDeprecated(data)
		initialRetentionSettingForNewBlock, initialRetentionSettingForRetentionWithoutStrategyBlock := setInitialRetentionDeprecated(data, retentionWithoutStratUsed)

		lifecycleSentToGo := expandLifecycleDeprecated(data, retentionWithoutStratUsed)
		lifecycleFromGo, err := lifecycles.Add(r.Config.Client, lifecycleSentToGo)
		if err != nil {
			resp.Diagnostics.AddError("unable to create lifecycle", err.Error())
			return
		}

		keepConfiguredSpelling(lifecycleFromGo, lifecycleSentToGo)
		data = flattenResourceLifecycleDeprecated(lifecycleFromGo, retentionWithoutStratUsed)
		removeInitialRetentionDeprecated(data, isNewReleaseRetentionSet, isNewTentacleRetentionSet, isReleaseRetentionWithoutStrategySet, isTentacleRetentionWithoutStrategySet, initialRetentionSettingForNewBlock, initialRetentionSettingForRetentionWithoutStrategyBlock)

		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	} else {
		var data *lifecycleTypeResourceModel
		resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
		if resp.Diagnostics.HasError() {
			return
		}

		initialRetentionSetting := flattenResourceRetention(core.SpaceDefaultRetentionPeriod())
		isReleaseRetentionDefined, isTentacleRetentionDefined := setInitialRetention(data, initialRetentionSetting)

		lifecycleSentToGo := expandLifecycle(data)
		lifecycleFromGo, err := lifecycles.Add(r.Config.Client, lifecycleSentToGo)
		if err != nil {
			resp.Diagnostics.AddError("unable to create lifecycle", err.Error())
			return
		}

		keepConfiguredSpelling(lifecycleFromGo, lifecycleSentToGo)
		data = flattenResourceLifecycle(lifecycleFromGo)
		removeInitialRetention(data, isReleaseRetentionDefined, isTentacleRetentionDefined, initialRetentionSetting)

		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)

	}

}

func (r *lifecycleTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if internal.IsDeprecatedResourceEnabled(internal.DeprecationKeyLifecycleRetentionPolicy) {
		var data *lifecycleTypeResourceModelDeprecated
		resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
		if resp.Diagnostics.HasError() {
			return
		}

		validateRetentionDeprecated(data, &resp.Diagnostics, !r.Config.IsVersionSameOrGreaterThan("2025.3"))
		if resp.Diagnostics.HasError() {
			return
		}
		retentionWithoutStratUsed := isRetentionWithoutStratUsed(data)
		isNewReleaseRetentionSet, isNewTentacleRetentionSet, isReleaseRetentionWithoutStrategySet, isTentacleRetentionWithoutStrategySet := determineWhichRetentionBlocksAreInConfigDeprecated(data)
		initialRetentionSettingForNewBlock, initialRetentionSettingForWithoutStrategyBlock := setInitialRetentionDeprecated(data, retentionWithoutStratUsed)

		lifecycleFromGo, err := lifecycles.GetByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
		if err != nil {
			if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "lifecycle"); err != nil {
				resp.Diagnostics.AddError("unable to load lifecycle", err.Error())
			}
			return
		}

		keepConfiguredSpelling(lifecycleFromGo, expandLifecycleDeprecated(data, retentionWithoutStratUsed))
		data = flattenResourceLifecycleDeprecated(lifecycleFromGo, retentionWithoutStratUsed)

		removeInitialRetentionDeprecated(data, isNewReleaseRetentionSet, isNewTentacleRetentionSet, isReleaseRetentionWithoutStrategySet, isTentacleRetentionWithoutStrategySet, initialRetentionSettingForNewBlock, initialRetentionSettingForWithoutStrategyBlock)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	} else {

		var data *lifecycleTypeResourceModel
		resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
		if resp.Diagnostics.HasError() {
			return
		}

		initialRetentionSetting := flattenResourceRetention(core.SpaceDefaultRetentionPeriod())
		isReleaseRetentionDefined, isTentacleRetentionDefined := setInitialRetention(data, initialRetentionSetting)

		lifecycle, err := lifecycles.GetByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString())
		if err != nil {
			if err := errors.ProcessApiErrorV2(ctx, resp, data, err, "lifecycle"); err != nil {
				resp.Diagnostics.AddError("unable to load lifecycle", err.Error())
			}
			return
		}
		keepConfiguredSpelling(lifecycle, expandLifecycle(data))
		data = flattenResourceLifecycle(lifecycle)

		removeInitialRetention(data, isReleaseRetentionDefined, isTentacleRetentionDefined, initialRetentionSetting)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	}

}

func (r *lifecycleTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if internal.IsDeprecatedResourceEnabled(internal.DeprecationKeyLifecycleRetentionPolicy) {
		var data, state *lifecycleTypeResourceModelDeprecated
		resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}

		validateRetentionDeprecated(data, &resp.Diagnostics, !r.Config.IsVersionSameOrGreaterThan("2025.3"))
		if resp.Diagnostics.HasError() {
			return
		}
		retentionWithoutStratUsed := isRetentionWithoutStratUsed(data)
		isNewReleaseRetentionSet, isNewTentacleRetentionSet, isReleaseRetentionWithoutStrategySet, isTentacleRetentionWithoutStrategySet := determineWhichRetentionBlocksAreInConfigDeprecated(data)
		initialRetentionSettingForNewBlock, initialRetentionSettingForWithoutStrategyBlock := setInitialRetentionDeprecated(data, retentionWithoutStratUsed)

		tflog.Debug(ctx, fmt.Sprintf("updating lifecycle '%s'", data.ID.ValueString()))
		lifecycleSentToGo := expandLifecycleDeprecated(data, retentionWithoutStratUsed)
		lifecycleSentToGo.ID = state.ID.ValueString()
		lifecycleFromGo, err := lifecycles.Update(r.Config.Client, lifecycleSentToGo)
		if err != nil {
			resp.Diagnostics.AddError("unable to update lifecycle", err.Error())
			return
		}

		keepConfiguredSpelling(lifecycleFromGo, lifecycleSentToGo)
		data = flattenResourceLifecycleDeprecated(lifecycleFromGo, retentionWithoutStratUsed)

		removeInitialRetentionDeprecated(data, isNewReleaseRetentionSet, isNewTentacleRetentionSet, isReleaseRetentionWithoutStrategySet, isTentacleRetentionWithoutStrategySet, initialRetentionSettingForNewBlock, initialRetentionSettingForWithoutStrategyBlock)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	} else {
		var data, state *lifecycleTypeResourceModel
		resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}

		initialRetentionSetting := flattenResourceRetention(core.SpaceDefaultRetentionPeriod())
		isReleaseRetentionDefined, isTentacleRetentionDefined := setInitialRetention(data, initialRetentionSetting)

		tflog.Debug(ctx, fmt.Sprintf("updating lifecycle '%s'", data.ID.ValueString()))
		lifecycleSentToGo := expandLifecycle(data)
		lifecycleSentToGo.ID = state.ID.ValueString()
		lifecycleFromGo, err := lifecycles.Update(r.Config.Client, lifecycleSentToGo)
		if err != nil {
			resp.Diagnostics.AddError("unable to update lifecycle", err.Error())
			return
		}

		keepConfiguredSpelling(lifecycleFromGo, lifecycleSentToGo)
		data = flattenResourceLifecycle(lifecycleFromGo)

		removeInitialRetention(data, isReleaseRetentionDefined, isTentacleRetentionDefined, initialRetentionSetting)
		resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	}
}

func (r *lifecycleTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if internal.IsDeprecatedResourceEnabled(internal.DeprecationKeyLifecycleRetentionPolicy) {
		var data lifecycleTypeResourceModelDeprecated
		resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
		if resp.Diagnostics.HasError() {
			return
		}

		if err := lifecycles.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil {
			resp.Diagnostics.AddError("unable to delete lifecycle", err.Error())
			return
		}
	} else {
		var data lifecycleTypeResourceModel

		resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
		if resp.Diagnostics.HasError() {
			return
		}

		if err := lifecycles.DeleteByID(r.Config.Client, data.SpaceID.ValueString(), data.ID.ValueString()); err != nil {
			resp.Diagnostics.AddError("unable to delete lifecycle", err.Error())
			return
		}
	}

}

// keepConfiguredSpelling keeps units, names and the description the way the author wrote them. Octopus answers its
// own spelling of a unit, and trims the rest.
func keepConfiguredSpelling(lifecycleFromGo *lifecycles.Lifecycle, lifecycleInState *lifecycles.Lifecycle) {
	lifecycleFromGo.Name = keepUntrimmed(lifecycleInState.Name, lifecycleFromGo.Name)
	lifecycleFromGo.Description = keepUntrimmed(lifecycleInState.Description, lifecycleFromGo.Description)
	lifecycleFromGo.ReleaseRetentionPolicy = keepConfiguredRetentionUnit(lifecycleFromGo.ReleaseRetentionPolicy, lifecycleInState.ReleaseRetentionPolicy)
	lifecycleFromGo.TentacleRetentionPolicy = keepConfiguredRetentionUnit(lifecycleFromGo.TentacleRetentionPolicy, lifecycleInState.TentacleRetentionPolicy)

	for i, phaseFromGo := range lifecycleFromGo.Phases {
		// Octopus can hold phases, and retention policies of a phase, that Terraform does not know about
		phaseInState := findMatchingPhase(lifecycleInState.Phases, phaseFromGo.ID, i)
		if phaseInState == nil {
			continue
		}
		phaseFromGo.Name = keepUntrimmed(phaseInState.Name, phaseFromGo.Name)
		phaseFromGo.ReleaseRetentionPolicy = keepConfiguredRetentionUnit(phaseFromGo.ReleaseRetentionPolicy, phaseInState.ReleaseRetentionPolicy)
		phaseFromGo.TentacleRetentionPolicy = keepConfiguredRetentionUnit(phaseFromGo.TentacleRetentionPolicy, phaseInState.TentacleRetentionPolicy)
	}
}

func keepUntrimmed(configured string, answered string) string {
	return keepUntrimmedValue(types.StringValue(configured), answered).ValueString()
}

// findMatchingPhase finds a phase by ID, or by position when no phase has that ID, which is the case for new phases.
func findMatchingPhase(phases []*lifecycles.Phase, id string, index int) *lifecycles.Phase {
	for _, phase := range phases {
		if id != "" && phase.ID == id {
			return phase
		}
	}
	if index < len(phases) {
		return phases[index]
	}
	return nil
}

func keepConfiguredRetentionUnit(retentionFromGo *core.RetentionPeriod, retentionInState *core.RetentionPeriod) *core.RetentionPeriod {
	if retentionFromGo == nil || retentionInState == nil {
		return retentionFromGo
	}

	// The unit means nothing when everything is kept, and Octopus then answers Items whatever it was sent
	bothKeepForever := retentionFromGo.Strategy == core.RetentionStrategyForever && retentionInState.Strategy == core.RetentionStrategyForever
	if !bothKeepForever && !strings.EqualFold(retentionFromGo.Unit, retentionInState.Unit) {
		return retentionFromGo
	}

	retention := *retentionFromGo
	retention.Unit = retentionInState.Unit
	return &retention
}

func removeInitialRetentionDeprecated(data *lifecycleTypeResourceModelDeprecated, isNewReleaseRetentionSet bool, isTentacleRetentionDefined bool, isReleaseRetentionWithoutStrategySet bool, isTentacleRetentionWithoutStrategySet bool, initialRetentionSettingForNewBlock types.List, initialRetentionSettingForWithoutStrategyBlock types.List) {
	if !isNewReleaseRetentionSet && (data.ReleaseRetention.Equal(initialRetentionSettingForNewBlock) || data.ReleaseRetention.IsNull()) {
		data.ReleaseRetention = ListNullRetention
	}
	if !isTentacleRetentionDefined && (data.TentacleRetention.Equal(initialRetentionSettingForNewBlock) || data.TentacleRetention.IsNull()) {
		data.TentacleRetention = ListNullRetention
	}

	if !isReleaseRetentionWithoutStrategySet && (data.ReleaseRetentionWithoutStrategy.Equal(initialRetentionSettingForWithoutStrategyBlock) || data.ReleaseRetentionWithoutStrategy.IsNull()) {
		data.ReleaseRetentionWithoutStrategy = ListNullRetentionWithoutStrategy
	}

	if !isTentacleRetentionWithoutStrategySet && (data.TentacleRetentionWithoutStrategy.Equal(initialRetentionSettingForWithoutStrategyBlock) || data.TentacleRetentionWithoutStrategy.IsNull()) {
		data.TentacleRetentionWithoutStrategy = ListNullRetentionWithoutStrategy
	}
}

func removeInitialRetention(data *lifecycleTypeResourceModel, isReleaseRetentionDefined bool, isTentacleRetentionDefined bool, initialRetentionSetting types.List) {
	if !isReleaseRetentionDefined && data.ReleaseRetention.Equal(initialRetentionSetting) {
		data.ReleaseRetention = ListNullRetention
	}
	if !isTentacleRetentionDefined && data.TentacleRetention.Equal(initialRetentionSetting) {
		data.TentacleRetention = ListNullRetention
	}
}

func setInitialRetentionWithoutStrategyBlock(data *lifecycleTypeResourceModelDeprecated, initialRetentionSettingForWithoutStrategyBlock types.List) (bool, bool) {
	hasUserDefinedReleaseRetentionWithoutStrategy := attributeIsUsed(data.ReleaseRetentionWithoutStrategy)
	hasUserDefinedTentacleRetentionWithoutStrategy := attributeIsUsed(data.TentacleRetentionWithoutStrategy)
	if !hasUserDefinedReleaseRetentionWithoutStrategy {
		data.ReleaseRetentionWithoutStrategy = initialRetentionSettingForWithoutStrategyBlock
	}
	if !hasUserDefinedTentacleRetentionWithoutStrategy {
		data.TentacleRetentionWithoutStrategy = initialRetentionSettingForWithoutStrategyBlock
	}

	return hasUserDefinedReleaseRetentionWithoutStrategy, hasUserDefinedTentacleRetentionWithoutStrategy
}
func setInitialRetentionNewBlock(data *lifecycleTypeResourceModelDeprecated, initialRetentionSettingForNewBlock types.List) (bool, bool) {
	hasUserDefinedReleaseRetention := attributeIsUsed(data.ReleaseRetention)
	hasUserDefinedTentacleRetention := attributeIsUsed(data.TentacleRetention)
	if !hasUserDefinedReleaseRetention {
		data.ReleaseRetention = initialRetentionSettingForNewBlock
	}
	if !hasUserDefinedTentacleRetention {
		data.TentacleRetention = initialRetentionSettingForNewBlock
	}
	return hasUserDefinedReleaseRetention, hasUserDefinedTentacleRetention
}
func setInitialRetentionDeprecated(data *lifecycleTypeResourceModelDeprecated, retentionWithoutStratUsed bool) (types.List, types.List) {
	var initialRetentionSettingForWithoutStrategyBlock types.List
	var initialRetentionSettingForNewBlock types.List

	if retentionWithoutStratUsed {
		initialRetentionSettingForWithoutStrategyBlock = flattenResourceRetentionWithoutStrategy(core.CountBasedRetentionPeriod(30, "Days"))
		initialRetentionSettingForNewBlock = ListNullRetention
		setInitialRetentionWithoutStrategyBlock(data, initialRetentionSettingForWithoutStrategyBlock)
	} else {
		initialRetentionSettingForWithoutStrategyBlock = ListNullRetentionWithoutStrategy
		initialRetentionSettingForNewBlock = flattenResourceRetention(core.SpaceDefaultRetentionPeriod())
		setInitialRetentionNewBlock(data, initialRetentionSettingForNewBlock)
	}
	return initialRetentionSettingForNewBlock, initialRetentionSettingForWithoutStrategyBlock
}

func setInitialRetention(data *lifecycleTypeResourceModel, initialRetentionSetting types.List) (bool, bool) {
	isReleaseRetentionDefined := attributeIsUsed(data.ReleaseRetention)
	isTentacleRetentionDefined := attributeIsUsed(data.TentacleRetention)

	if !isReleaseRetentionDefined {
		data.ReleaseRetention = initialRetentionSetting
	}
	if !isTentacleRetentionDefined {
		data.TentacleRetention = initialRetentionSetting
	}

	return isReleaseRetentionDefined, isTentacleRetentionDefined
}

func attributeIsUsed(attribute types.List) bool {
	if !attribute.IsNull() && len(attribute.Elements()) > 0 {
		return true
	}
	return false
}

func resourceConfiguration(req resource.ConfigureRequest, resp *resource.ConfigureResponse) *Config {
	if req.ProviderData == nil {
		return nil
	}

	p, ok := req.ProviderData.(*Config)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *Config, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return nil
	}

	return p
}

func flattenResourceLifecycleDeprecated(lifecycle *lifecycles.Lifecycle, retentionWithoutStratUsed bool) *lifecycleTypeResourceModelDeprecated {
	var flattenedLifecycle *lifecycleTypeResourceModelDeprecated
	flattenedLifecycle = &lifecycleTypeResourceModelDeprecated{
		SpaceID:     types.StringValue(lifecycle.SpaceID),
		Name:        types.StringValue(lifecycle.Name),
		Description: types.StringValue(lifecycle.Description),
		Phase:       flattenResourcePhasesDeprecated(lifecycle.Phases, retentionWithoutStratUsed),
	}
	if retentionWithoutStratUsed {
		flattenedLifecycle.ReleaseRetentionWithoutStrategy = flattenResourceRetentionWithoutStrategy(lifecycle.ReleaseRetentionPolicy)
		flattenedLifecycle.TentacleRetentionWithoutStrategy = flattenResourceRetentionWithoutStrategy(lifecycle.TentacleRetentionPolicy)
	} else {
		flattenedLifecycle.ReleaseRetention = flattenResourceRetention(lifecycle.ReleaseRetentionPolicy)
		flattenedLifecycle.TentacleRetention = flattenResourceRetention(lifecycle.TentacleRetentionPolicy)
	}

	flattenedLifecycle.ID = types.StringValue(lifecycle.GetID())
	return flattenedLifecycle
}

func flattenResourceLifecycle(lifecycle *lifecycles.Lifecycle) *lifecycleTypeResourceModel {
	var flattenedLifecycle *lifecycleTypeResourceModel
	flattenedLifecycle = &lifecycleTypeResourceModel{
		SpaceID:     types.StringValue(lifecycle.SpaceID),
		Name:        types.StringValue(lifecycle.Name),
		Description: types.StringValue(lifecycle.Description),
		Phase:       flattenResourcePhases(lifecycle.Phases),
	}

	flattenedLifecycle.ReleaseRetention = flattenResourceRetention(lifecycle.ReleaseRetentionPolicy)
	flattenedLifecycle.TentacleRetention = flattenResourceRetention(lifecycle.TentacleRetentionPolicy)

	flattenedLifecycle.ID = types.StringValue(lifecycle.GetID())
	return flattenedLifecycle
}

func flattenResourcePhasesDeprecated(phasesFromGo []*lifecycles.Phase, retentionWithoutStratUsed bool) types.List {
	var phaseAttrTypes = getResourcePhaseAttrTypesDeprecated()
	if phasesFromGo == nil {
		return types.ListNull(types.ObjectType{AttrTypes: phaseAttrTypes})
	}
	phasesList := make([]attr.Value, 0, len(phasesFromGo))
	for _, goPhase := range phasesFromGo {
		attrs := map[string]attr.Value{
			"id":                                    types.StringValue(goPhase.ID),
			"name":                                  types.StringValue(goPhase.Name),
			"automatic_deployment_targets":          util.FlattenStringList(goPhase.AutomaticDeploymentTargets),
			"optional_deployment_targets":           util.FlattenStringList(goPhase.OptionalDeploymentTargets),
			"minimum_environments_before_promotion": types.Int64Value(int64(goPhase.MinimumEnvironmentsBeforePromotion)),
			"is_optional_phase":                     types.BoolValue(goPhase.IsOptionalPhase),
			"is_priority_phase":                     types.BoolValue(goPhase.IsPriorityPhase),
		}
		if retentionWithoutStratUsed {
			attrs["release_retention_policy"] = util.Ternary(goPhase.ReleaseRetentionPolicy != nil, flattenResourceRetentionWithoutStrategy(goPhase.ReleaseRetentionPolicy), ListNullRetentionWithoutStrategy)
			attrs["tentacle_retention_policy"] = util.Ternary(goPhase.TentacleRetentionPolicy != nil, flattenResourceRetentionWithoutStrategy(goPhase.TentacleRetentionPolicy), ListNullRetentionWithoutStrategy)
			attrs["release_retention_with_strategy"] = ListNullRetention
			attrs["tentacle_retention_with_strategy"] = ListNullRetention
		} else {
			attrs["release_retention_policy"] = ListNullRetentionWithoutStrategy
			attrs["tentacle_retention_policy"] = ListNullRetentionWithoutStrategy
			attrs["release_retention_with_strategy"] = util.Ternary(goPhase.ReleaseRetentionPolicy != nil, flattenResourceRetention(goPhase.ReleaseRetentionPolicy), ListNullRetention)
			attrs["tentacle_retention_with_strategy"] = util.Ternary(goPhase.TentacleRetentionPolicy != nil, flattenResourceRetention(goPhase.TentacleRetentionPolicy), ListNullRetention)
		}
		phasesList = append(phasesList, types.ObjectValueMust(phaseAttrTypes, attrs))
	}
	return types.ListValueMust(types.ObjectType{AttrTypes: phaseAttrTypes}, phasesList)

}

func flattenResourcePhases(goPhases []*lifecycles.Phase) types.List {
	var phaseAttrTypes = getResourcePhaseAttrTypes()
	if goPhases == nil {
		return types.ListNull(types.ObjectType{AttrTypes: phaseAttrTypes})
	}
	phasesList := make([]attr.Value, 0, len(goPhases))

	for _, goPhase := range goPhases {
		attrs := map[string]attr.Value{
			"id":                                    types.StringValue(goPhase.ID),
			"name":                                  types.StringValue(goPhase.Name),
			"automatic_deployment_targets":          util.FlattenStringList(goPhase.AutomaticDeploymentTargets),
			"optional_deployment_targets":           util.FlattenStringList(goPhase.OptionalDeploymentTargets),
			"minimum_environments_before_promotion": types.Int64Value(int64(goPhase.MinimumEnvironmentsBeforePromotion)),
			"is_optional_phase":                     types.BoolValue(goPhase.IsOptionalPhase),
			"is_priority_phase":                     types.BoolValue(goPhase.IsPriorityPhase),
			"release_retention_with_strategy":       util.Ternary(goPhase.ReleaseRetentionPolicy != nil, flattenResourceRetention(goPhase.ReleaseRetentionPolicy), ListNullRetention),
			"tentacle_retention_with_strategy":      util.Ternary(goPhase.TentacleRetentionPolicy != nil, flattenResourceRetention(goPhase.TentacleRetentionPolicy), ListNullRetention),
		}
		phasesList = append(phasesList, types.ObjectValueMust(phaseAttrTypes, attrs))
	}
	return types.ListValueMust(types.ObjectType{AttrTypes: phaseAttrTypes}, phasesList)
}

func flattenResourceRetention(retentionFromGo *core.RetentionPeriod) types.List {
	var retentionAttrTypes = getResourceRetentionAttrTypes()
	if retentionFromGo == nil {
		return ListNullRetention
	}
	return types.ListValueMust(
		types.ObjectType{AttrTypes: retentionAttrTypes},
		[]attr.Value{
			types.ObjectValueMust(
				retentionAttrTypes,
				map[string]attr.Value{
					"strategy":         types.StringValue(retentionFromGo.Strategy),
					"unit":             types.StringValue(retentionFromGo.Unit),
					"quantity_to_keep": types.Int64Value(int64(retentionFromGo.QuantityToKeep)),
				},
			),
		},
	)
}
func flattenResourceRetentionWithoutStrategy(retentionFromGo *core.RetentionPeriod) types.List {
	var retentionAttrTypes = getResourceRetentionWithoutStrategyAttrTypes()
	if retentionFromGo == nil {
		return ListNullRetentionWithoutStrategy
	}
	return types.ListValueMust(
		types.ObjectType{AttrTypes: retentionAttrTypes},
		[]attr.Value{
			types.ObjectValueMust(
				retentionAttrTypes,
				map[string]attr.Value{
					"quantity_to_keep":    types.Int64Value(int64(retentionFromGo.QuantityToKeep)),
					"should_keep_forever": types.BoolValue(retentionFromGo.ShouldKeepForever),
					"unit":                types.StringValue(retentionFromGo.Unit),
				},
			),
		})
}

func expandLifecycleDeprecated(lifecycleUserInput *lifecycleTypeResourceModelDeprecated, retentionWithoutStratUsed bool) *lifecycles.Lifecycle {
	if lifecycleUserInput == nil {
		return nil
	}
	lifecycleSentToGo := lifecycles.NewLifecycle(lifecycleUserInput.Name.ValueString())
	lifecycleSentToGo.Name = lifecycleUserInput.Name.ValueString() // the constructor trims it
	lifecycleSentToGo.Description = lifecycleUserInput.Description.ValueString()
	lifecycleSentToGo.SpaceID = lifecycleUserInput.SpaceID.ValueString()
	if !lifecycleUserInput.ID.IsNull() && lifecycleUserInput.ID.ValueString() != "" {
		lifecycleSentToGo.ID = lifecycleUserInput.ID.ValueString()
	}
	lifecycleSentToGo.Phases = expandPhasesDeprecated(lifecycleUserInput.Phase)

	if retentionWithoutStratUsed {
		lifecycleSentToGo.ReleaseRetentionPolicy = expandRetentionWithoutStrategy(lifecycleUserInput.ReleaseRetentionWithoutStrategy)
		lifecycleSentToGo.TentacleRetentionPolicy = expandRetentionWithoutStrategy(lifecycleUserInput.TentacleRetentionWithoutStrategy)
	} else {
		lifecycleSentToGo.ReleaseRetentionPolicy = expandRetention(lifecycleUserInput.ReleaseRetention)
		lifecycleSentToGo.TentacleRetentionPolicy = expandRetention(lifecycleUserInput.TentacleRetention)
	}

	return lifecycleSentToGo
}

func expandLifecycle(lifecycleUserInput *lifecycleTypeResourceModel) *lifecycles.Lifecycle {
	if lifecycleUserInput == nil {
		return nil
	}
	lifecycleSentToGo := lifecycles.NewLifecycle(lifecycleUserInput.Name.ValueString())
	lifecycleSentToGo.Name = lifecycleUserInput.Name.ValueString() // the constructor trims it
	lifecycleSentToGo.Description = lifecycleUserInput.Description.ValueString()
	lifecycleSentToGo.SpaceID = lifecycleUserInput.SpaceID.ValueString()
	if !lifecycleUserInput.ID.IsNull() && lifecycleUserInput.ID.ValueString() != "" {
		lifecycleSentToGo.ID = lifecycleUserInput.ID.ValueString()
	}
	lifecycleSentToGo.Phases = expandPhases(lifecycleUserInput.Phase)
	lifecycleSentToGo.ReleaseRetentionPolicy = expandRetention(lifecycleUserInput.ReleaseRetention)
	lifecycleSentToGo.TentacleRetentionPolicy = expandRetention(lifecycleUserInput.TentacleRetention)

	return lifecycleSentToGo
}

func expandPhasesDeprecated(phasesUserInput types.List) []*lifecycles.Phase {
	if phasesUserInput.IsNull() || phasesUserInput.IsUnknown() || len(phasesUserInput.Elements()) == 0 {
		return nil
	}
	allPhasesPlan := make([]*lifecycles.Phase, 0, len(phasesUserInput.Elements()))

	for _, singlePhaseUserInput := range phasesUserInput.Elements() {
		phaseAttrsUserInput := singlePhaseUserInput.(types.Object).Attributes()

		phasePlan := &lifecycles.Phase{}

		if v, ok := phaseAttrsUserInput["id"].(types.String); ok && !v.IsNull() {
			phasePlan.ID = v.ValueString()
		}

		if v, ok := phaseAttrsUserInput["name"].(types.String); ok && !v.IsNull() {
			phasePlan.Name = v.ValueString()
		}

		if v, ok := phaseAttrsUserInput["automatic_deployment_targets"].(types.List); ok && !v.IsNull() {
			phasePlan.AutomaticDeploymentTargets = util.ExpandStringList(v)
		}

		if v, ok := phaseAttrsUserInput["optional_deployment_targets"].(types.List); ok && !v.IsNull() {
			phasePlan.OptionalDeploymentTargets = util.ExpandStringList(v)
		}

		if v, ok := phaseAttrsUserInput["minimum_environments_before_promotion"].(types.Int64); ok && !v.IsNull() {
			phasePlan.MinimumEnvironmentsBeforePromotion = int32(v.ValueInt64())
		}

		if v, ok := phaseAttrsUserInput["is_optional_phase"].(types.Bool); ok && !v.IsNull() {
			phasePlan.IsOptionalPhase = v.ValueBool()
		}

		if v, ok := phaseAttrsUserInput["is_priority_phase"].(types.Bool); ok && !v.IsNull() {
			phasePlan.IsPriorityPhase = v.ValueBool()
		}

		if v, ok := phaseAttrsUserInput["release_retention_with_strategy"].(types.List); ok && !v.IsNull() {
			phasePlan.ReleaseRetentionPolicy = expandRetention(v)
		}

		if v, ok := phaseAttrsUserInput["tentacle_retention_with_strategy"].(types.List); ok && !v.IsNull() {
			phasePlan.TentacleRetentionPolicy = expandRetention(v)
		}

		if v, ok := phaseAttrsUserInput["release_retention_policy"].(types.List); ok && !v.IsNull() {
			phasePlan.ReleaseRetentionPolicy = expandRetentionWithoutStrategy(v)
		}

		if v, ok := phaseAttrsUserInput["tentacle_retention_policy"].(types.List); ok && !v.IsNull() {
			phasePlan.TentacleRetentionPolicy = expandRetentionWithoutStrategy(v)
		}

		allPhasesPlan = append(allPhasesPlan, phasePlan)
	}

	return allPhasesPlan
}

func expandPhases(phasesUserInput types.List) []*lifecycles.Phase {
	if phasesUserInput.IsNull() || phasesUserInput.IsUnknown() || len(phasesUserInput.Elements()) == 0 {
		return nil
	}

	allPhasesPlan := make([]*lifecycles.Phase, 0, len(phasesUserInput.Elements()))

	for _, singlePhaseUserInput := range phasesUserInput.Elements() {
		phaseAttrsUserInput := singlePhaseUserInput.(types.Object).Attributes()

		phasePlan := &lifecycles.Phase{}

		if v, ok := phaseAttrsUserInput["id"].(types.String); ok && !v.IsNull() {
			phasePlan.ID = v.ValueString()
		}

		if v, ok := phaseAttrsUserInput["name"].(types.String); ok && !v.IsNull() {
			phasePlan.Name = v.ValueString()
		}

		if v, ok := phaseAttrsUserInput["automatic_deployment_targets"].(types.List); ok && !v.IsNull() {
			phasePlan.AutomaticDeploymentTargets = util.ExpandStringList(v)
		}

		if v, ok := phaseAttrsUserInput["optional_deployment_targets"].(types.List); ok && !v.IsNull() {
			phasePlan.OptionalDeploymentTargets = util.ExpandStringList(v)
		}

		if v, ok := phaseAttrsUserInput["minimum_environments_before_promotion"].(types.Int64); ok && !v.IsNull() {
			phasePlan.MinimumEnvironmentsBeforePromotion = int32(v.ValueInt64())
		}

		if v, ok := phaseAttrsUserInput["is_optional_phase"].(types.Bool); ok && !v.IsNull() {
			phasePlan.IsOptionalPhase = v.ValueBool()
		}

		if v, ok := phaseAttrsUserInput["is_priority_phase"].(types.Bool); ok && !v.IsNull() {
			phasePlan.IsPriorityPhase = v.ValueBool()
		}

		if v, ok := phaseAttrsUserInput["release_retention_with_strategy"].(types.List); ok && !v.IsNull() {
			phasePlan.ReleaseRetentionPolicy = expandRetention(v)
		}

		if v, ok := phaseAttrsUserInput["tentacle_retention_with_strategy"].(types.List); ok && !v.IsNull() {
			phasePlan.TentacleRetentionPolicy = expandRetention(v)
		}

		allPhasesPlan = append(allPhasesPlan, phasePlan)
	}

	return allPhasesPlan
}

func expandRetention(retentionUserInput types.List) *core.RetentionPeriod {
	if retentionUserInput.IsNull() || retentionUserInput.IsUnknown() || len(retentionUserInput.Elements()) == 0 {
		return nil
	}

	retentionAttrsInput := retentionUserInput.Elements()[0].(types.Object).Attributes()

	var strategy string
	if s, ok := retentionAttrsInput["strategy"].(types.String); ok && !s.IsNull() {
		strategy = s.ValueString()
	}

	if strategy == core.RetentionStrategyCount {
		var unit string
		if u, ok := retentionAttrsInput["unit"].(types.String); ok && !u.IsNull() {
			unit = u.ValueString()
		}

		var quantityToKeep int32
		if qty, ok := retentionAttrsInput["quantity_to_keep"].(types.Int64); ok && !qty.IsNull() {
			quantityToKeep = int32(qty.ValueInt64())
		}
		return core.CountBasedRetentionPeriod(quantityToKeep, unit)
	}

	if strategy == core.RetentionStrategyForever {
		return core.KeepForeverRetentionPeriod()
	}

	return core.SpaceDefaultRetentionPeriod()
}
func expandRetentionWithoutStrategy(v types.List) *core.RetentionPeriod {
	if v.IsNull() || v.IsUnknown() || len(v.Elements()) == 0 {
		return nil
	}

	obj := v.Elements()[0].(types.Object)
	attrs := obj.Attributes()

	quantityToKeep, _ := attrs["quantity_to_keep"].(types.Int64)
	shouldKeepForever, _ := attrs["should_keep_forever"].(types.Bool)
	unit, _ := attrs["unit"].(types.String)

	quantityToKeep, shouldKeepForever, unit = schemas.RetentionWithoutStrategyDefaults(
		nullIfUnknown(quantityToKeep, types.Int64Null()),
		nullIfUnknown(shouldKeepForever, types.BoolNull()),
		nullIfUnknown(unit, types.StringNull()))

	retention := core.NewRetentionPeriod(int32(quantityToKeep.ValueInt64()), unit.ValueString(), shouldKeepForever.ValueBool())
	// NewRetentionPeriod discards the unit when everything is kept
	retention.Unit = unit.ValueString()
	return retention
}

func nullIfUnknown[T attr.Value](value T, null T) T {
	if value.IsUnknown() {
		return null
	}
	return value
}

var ListNullRetention = types.ListNull(types.ObjectType{AttrTypes: getResourceRetentionAttrTypes()})
var ListNullRetentionWithoutStrategy = types.ListNull(types.ObjectType{AttrTypes: getResourceRetentionWithoutStrategyAttrTypes()})

func getResourceRetentionAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"strategy":         types.StringType,
		"quantity_to_keep": types.Int64Type,
		"unit":             types.StringType,
	}
}
func getResourceRetentionWithoutStrategyAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"quantity_to_keep":    types.Int64Type,
		"should_keep_forever": types.BoolType,
		"unit":                types.StringType,
	}
}

func getResourcePhaseAttrTypesDeprecated() map[string]attr.Type {
	var retentionAttrTypes = getResourceRetentionAttrTypes()
	var AttrTypesWithoutStrategy = getResourceRetentionWithoutStrategyAttrTypes()
	return map[string]attr.Type{
		"id":                                    types.StringType,
		"name":                                  types.StringType,
		"automatic_deployment_targets":          types.ListType{ElemType: types.StringType},
		"optional_deployment_targets":           types.ListType{ElemType: types.StringType},
		"minimum_environments_before_promotion": types.Int64Type,
		"is_optional_phase":                     types.BoolType,
		"is_priority_phase":                     types.BoolType,
		"release_retention_policy":              types.ListType{ElemType: types.ObjectType{AttrTypes: AttrTypesWithoutStrategy}},
		"tentacle_retention_policy":             types.ListType{ElemType: types.ObjectType{AttrTypes: AttrTypesWithoutStrategy}},
		"release_retention_with_strategy":       types.ListType{ElemType: types.ObjectType{AttrTypes: retentionAttrTypes}},
		"tentacle_retention_with_strategy":      types.ListType{ElemType: types.ObjectType{AttrTypes: retentionAttrTypes}},
	}
}
func getResourcePhaseAttrTypes() map[string]attr.Type {
	var resourceAttrTypes = getResourceRetentionAttrTypes()
	return map[string]attr.Type{
		"id":                                    types.StringType,
		"name":                                  types.StringType,
		"automatic_deployment_targets":          types.ListType{ElemType: types.StringType},
		"optional_deployment_targets":           types.ListType{ElemType: types.StringType},
		"minimum_environments_before_promotion": types.Int64Type,
		"is_optional_phase":                     types.BoolType,
		"is_priority_phase":                     types.BoolType,
		"release_retention_with_strategy":       types.ListType{ElemType: types.ObjectType{AttrTypes: resourceAttrTypes}},
		"tentacle_retention_with_strategy":      types.ListType{ElemType: types.ObjectType{AttrTypes: resourceAttrTypes}},
	}
}

func validateRetentionDeprecated(data *lifecycleTypeResourceModelDeprecated, diag *diag.Diagnostics, retentionWithStrategyNotSupported bool) {
	isNewRetentionBlockInConfig := isNewBlockInRetentionConfig(data)
	isRetentionWithoutStrategyBlockInConfig := isWithoutStrategyBlockInRetentionConfig(data)
	if isNewRetentionBlockInConfig && isRetentionWithoutStrategyBlockInConfig {
		diag.AddError("Retention blocks conflict", "Both release_retention_with_strategy and release_retention_policy are used. Only one can be used at a time.")
	}
	if isNewRetentionBlockInConfig && retentionWithStrategyNotSupported {
		diag.AddError("Octopus Server Upgrade Required.", "retention_with_strategy is not supported on this Octopus Server version. Please upgrade to Octopus Server 2025.3 or later or use retention_policy.")
	}
}

func determineWhichRetentionBlocksAreInConfigDeprecated(data *lifecycleTypeResourceModelDeprecated) (bool, bool, bool, bool) {
	isNewReleaseRetentionSet := attributeIsUsed(data.ReleaseRetention)
	isNewTentacleRetentionSet := attributeIsUsed(data.TentacleRetention)
	isReleaseRetentionWithoutStrategySet := attributeIsUsed(data.ReleaseRetentionWithoutStrategy)
	isTentacleRetentionWithoutStrategySet := attributeIsUsed(data.TentacleRetentionWithoutStrategy)

	return isNewReleaseRetentionSet, isNewTentacleRetentionSet, isReleaseRetentionWithoutStrategySet, isTentacleRetentionWithoutStrategySet
}
func isNewBlockInRetentionConfig(data *lifecycleTypeResourceModelDeprecated) bool {
	if attributeIsUsed(data.ReleaseRetention) || attributeIsUsed(data.TentacleRetention) {
		return true
	}
	for _, phase := range data.Phase.Elements() {
		phaseAttributes := phase.(types.Object).Attributes()
		releaseRetention, _ := phaseAttributes["release_retention_with_strategy"].(types.List)
		tentacleRetention, _ := phaseAttributes["tentacle_retention_with_strategy"].(types.List)

		if attributeIsUsed(releaseRetention) || attributeIsUsed(tentacleRetention) {
			return true
		}
	}
	return false
}
func isWithoutStrategyBlockInRetentionConfig(data *lifecycleTypeResourceModelDeprecated) bool {
	if attributeIsUsed(data.ReleaseRetentionWithoutStrategy) || attributeIsUsed(data.TentacleRetentionWithoutStrategy) {
		return true
	}
	for _, phase := range data.Phase.Elements() {
		phaseAttributes := phase.(types.Object).Attributes()
		releaseRetentionWithoutStrategy, _ := phaseAttributes["release_retention_policy"].(types.List)
		tentacleRetentionWithoutStrategy, _ := phaseAttributes["tentacle_retention_policy"].(types.List)
		if attributeIsUsed(releaseRetentionWithoutStrategy) || attributeIsUsed(tentacleRetentionWithoutStrategy) {
			return true
		}
	}
	return false
}
func isRetentionWithoutStratUsed(data *lifecycleTypeResourceModelDeprecated) bool {
	releaseRetentionIsInConfig := isNewBlockInRetentionConfig(data)
	if releaseRetentionIsInConfig {
		return false
	}
	return true
}
