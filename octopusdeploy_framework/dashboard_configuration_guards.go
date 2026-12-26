package octopusdeploy_framework

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var dashboardConfigurationImportID = regexp.MustCompile(`^(?i:spaces)-\d+$`)

// dashboardLookupSize is the number of IDs one request names, which keeps its address short.
const dashboardLookupSize = 50

// ImportState takes the ID of the space, because Octopus refers to the configuration by its space.
func (r *dashboardConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !dashboardConfigurationImportID.MatchString(req.ID) {
		resp.Diagnostics.AddError("Incorrect Import Identifier", fmt.Sprintf("%q is not the ID of a space, such as Spaces-1.", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), req.ID)...)
}

// dashboardFilter is one list of the configuration, in the model and in the answer of Octopus.
type dashboardFilter struct {
	name string
	// entities is the last part of the address that lists what the filter names. It is empty for tags.
	entities string
	// scope is what the tags of the filter must be allowed on.
	scope string
	model *types.List
	held  *[]string
}

func dashboardFilters(model *schemas.DashboardConfigurationResourceModel, held *dashboardConfiguration) []dashboardFilter {
	return []dashboardFilter{
		{name: "included_environment_ids", entities: "environments/v2", model: &model.IncludedEnvironmentIDs, held: &held.IncludedEnvironmentIDs},
		{name: "included_environment_tags", scope: "Environment", model: &model.IncludedEnvironmentTags, held: &held.IncludedEnvironmentTags},
		{name: "included_project_group_ids", entities: "projectgroups", model: &model.IncludedProjectGroupIDs, held: &held.IncludedProjectGroupIDs},
		{name: "included_project_ids", entities: "projects", model: &model.IncludedProjectIDs, held: &held.IncludedProjectIDs},
		{name: "included_project_tags", scope: "Project", model: &model.IncludedProjectTags, held: &held.IncludedProjectTags},
		{name: "included_tenant_ids", entities: "tenants", model: &model.IncludedTenantIDs, held: &held.IncludedTenantIDs},
		{name: "included_tenant_tags", scope: "Tenant", model: &model.IncludedTenantTags, held: &held.IncludedTenantTags},
	}
}

// ModifyPlan refuses two resources that give one dashboard different settings, and warns about what the plan does not
// show. Nothing else is an error here, because that would also stop terraform destroy.
func (r *dashboardConfigurationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.Config == nil || r.Client == nil || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state schemas.DashboardConfigurationResourceModel
	var configuredSpace types.String
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("space_id"), &configuredSpace)...)
	exists := !req.State.Raw.IsNull()
	if exists {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() || configuredSpace.IsUnknown() {
		return
	}

	spaceID := resolveDashboardConfigurationSpaceID(r.Client, plan.SpaceID)
	if err := r.claim(spaceID, &plan); err != nil {
		resp.Diagnostics.AddError("Conflicting dashboard configurations", err.Error())
		return
	}

	switch {
	case !exists || !strings.EqualFold(state.SpaceID.ValueString(), spaceID):
		r.warnAboutReplacedFilters(spaceID, &plan, &resp.Diagnostics)
	case state.IncludedEnvironmentTags.IsNull() || state.IncludedProjectTags.IsNull() || state.IncludedTenantTags.IsNull():
		resp.Diagnostics.AddWarning("Octopus may filter the dashboard by a deleted tag",
			"Octopus no longer reports a tag that this resource wrote. If the tag was deleted, Octopus still filters by it, which can leave the dashboard empty. This apply writes the list again.")
	}
	r.warnAboutUnmatchedFilters(spaceID, &plan, &resp.Diagnostics)
}

// claim refuses a second resource with other settings. Values that are only known during the apply are compared then,
// because Terraform plans again before each write.
func (r *dashboardConfigurationResource) claim(spaceID string, model *schemas.DashboardConfigurationResourceModel) error {
	if model.ProjectLimit.IsUnknown() || model.HideInactiveProjects.IsUnknown() {
		return nil
	}
	settings := fmt.Sprintf("%s %s", model.HideInactiveProjects, model.ProjectLimit)
	for _, filter := range dashboardFilters(model, &dashboardConfiguration{}) {
		members, known := knownStrings(*filter.model)
		if !known {
			return nil
		}
		for index, member := range members {
			members[index] = strings.ToLower(member)
		}
		slices.Sort(members)
		settings += fmt.Sprintf(" %q", members)
	}
	if claimed, found := r.dashboardConfigurationClaims.LoadOrStore(strings.ToLower(spaceID), settings); found && claimed != settings {
		return fmt.Errorf("another resource gives the dashboard of space %s different settings. Octopus holds one dashboard configuration for each user and space, so manage it with one resource", spaceID)
	}
	return nil
}

// knownStrings returns the known elements of a list, and whether that is all of them.
func knownStrings(list types.List) (values []string, all bool) {
	all = !list.IsUnknown()
	for _, element := range list.Elements() {
		value, ok := element.(types.String)
		if !ok || value.IsUnknown() || value.IsNull() {
			all = false
			continue
		}
		values = append(values, value.ValueString())
	}
	return values, all
}

func containsFold(values []string, wanted string) bool {
	return slices.ContainsFunc(values, func(value string) bool { return strings.EqualFold(value, wanted) })
}

func withoutFold(values, removed []string) []string {
	return slices.DeleteFunc(slices.Clone(values), func(value string) bool { return containsFold(removed, value) })
}

func (r *dashboardConfigurationResource) warnAboutReplacedFilters(spaceID string, plan *schemas.DashboardConfigurationResourceModel, diags *diag.Diagnostics) {
	current, err := getDashboardConfiguration(r.Client, spaceID)
	if err != nil {
		return // The apply reports it
	}
	var lost []string
	for _, filter := range dashboardFilters(plan, current) {
		planned, known := knownStrings(*filter.model)
		if removed := withoutFold(*filter.held, planned); known && len(removed) > 0 {
			lost = append(lost, fmt.Sprintf("%s: %s", filter.name, strings.Join(removed, ", ")))
		}
	}
	if len(lost) > 0 {
		diags.AddWarning("The dashboard already has filters",
			fmt.Sprintf("The user of the provider already filters the dashboard of space %[1]s. This apply removes these filters:\n\n  %[2]s\n\nTo keep them, add them to the configuration.", current.SpaceID, strings.Join(lost, "\n  ")))
	}
}

// warnAboutUnmatchedFilters names the filters that match nothing. Octopus stores them without an error, and the
// dashboard is then empty. A failed request is ignored, because the filters may still be right.
func (r *dashboardConfigurationResource) warnAboutUnmatchedFilters(spaceID string, plan *schemas.DashboardConfigurationResourceModel, diags *diag.Diagnostics) {
	var tags []dashboardFilter
	for _, filter := range dashboardFilters(plan, &dashboardConfiguration{}) {
		names, _ := knownStrings(*filter.model)
		if len(names) == 0 {
			continue
		}
		if filter.entities == "" {
			tags = append(tags, filter)
			continue
		}
		var missing []string
		for chunk := range slices.Chunk(names, dashboardLookupSize) {
			found, err := listDashboardEntities(r.Client, spaceID, filter.entities, chunk)
			if err != nil {
				break
			}
			missing = append(missing, withoutFold(chunk, found)...)
		}
		if len(missing) > 0 {
			diags.AddAttributeWarning(path.Root(filter.name), "The dashboard filter matches nothing",
				fmt.Sprintf("Space %s does not have %s, or the user of the provider cannot see it. Octopus stores the ID anyway, and a list with only such IDs leaves the dashboard empty.", spaceID, strings.Join(missing, ", ")))
		}
	}
	if len(tags) == 0 {
		return
	}
	tagSets, err := listDashboardTagSets(r.Client, spaceID)
	if err != nil {
		return
	}
	for _, filter := range tags {
		names, _ := knownStrings(*filter.model)
		for _, name := range names {
			tagSet := findDashboardTagSet(tagSets, name)
			switch {
			case tagSet == nil: // The same apply can create it, and Octopus refuses a tag that does not exist
			case tagSet.isUnreadable(name):
				diags.AddAttributeWarning(path.Root(filter.name), "Octopus cannot read this tag", unreadableTagMessage(name)+" The apply will fail.")
			case !containsFold(tagSet.Scopes, filter.scope):
				diags.AddAttributeWarning(path.Root(filter.name), "The dashboard filter matches nothing",
					fmt.Sprintf("The tag set %q does not have the scope %s, so nothing that this list filters can have the tag %q. The dashboard will be empty.", tagSet.Name, filter.scope, name))
			}
		}
	}
}

type dashboardPage[T any] struct {
	Items []T `json:"Items"`
}

// listDashboardEntities returns which of the IDs exist.
func listDashboardEntities(client newclient.Client, spaceID, entities string, ids []string) ([]string, error) {
	query := url.Values{"ids": {strings.Join(ids, ",")}, "skip": {"0"}, "take": {fmt.Sprint(len(ids))}}
	page, err := newclient.Get[dashboardPage[struct {
		ID string `json:"Id"`
	}]](client.HttpSession(), fmt.Sprintf("/api/%s/%s?%s", spaceID, entities, query.Encode()))
	if err != nil {
		return nil, err
	}
	var found []string
	for _, item := range page.Items {
		found = append(found, item.ID)
	}
	return found, nil
}

type dashboardTagSet struct {
	Name   string   `json:"Name"`
	Type   string   `json:"Type"`
	Scopes []string `json:"Scopes"`
}

func listDashboardTagSets(client newclient.Client, spaceID string) ([]dashboardTagSet, error) {
	page, err := newclient.Get[dashboardPage[dashboardTagSet]](client.HttpSession(), fmt.Sprintf("/api/%s/tagsets?skip=0&take=2147483647", spaceID))
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

func findDashboardTagSet(tagSets []dashboardTagSet, tag string) *dashboardTagSet {
	name, _, _ := strings.Cut(tag, "/")
	index := slices.IndexFunc(tagSets, func(tagSet dashboardTagSet) bool { return strings.EqualFold(tagSet.Name, name) })
	if index < 0 {
		return nil
	}
	return &tagSets[index]
}

// isUnreadable reports whether Octopus can store the tag and not read it again. It stores the text of a free text tag,
// and separates tags with a |. Other tags are stored by their ID.
func (tagSet dashboardTagSet) isUnreadable(tag string) bool {
	return tagSet.Type == "FreeText" && strings.Contains(tag, "|")
}

func unreadableTagMessage(tag string) string {
	return fmt.Sprintf("%q is a free text tag with a | in it. Octopus uses that character to separate tags, and could no longer read the dashboard or its filters.", tag)
}

// checkReadableTags refuses to write a tag that breaks the dashboard.
func (r *dashboardConfigurationResource) checkReadableTags(spaceID string, model *schemas.DashboardConfigurationResourceModel) error {
	var tagSets []dashboardTagSet
	for _, filter := range dashboardFilters(model, &dashboardConfiguration{}) {
		names, _ := knownStrings(*filter.model)
		for _, name := range names {
			if filter.entities != "" || !strings.Contains(name, "|") {
				continue
			}
			if tagSets == nil {
				var err error
				if tagSets, err = listDashboardTagSets(r.Client, spaceID); err != nil {
					return err
				}
			}
			if tagSet := findDashboardTagSet(tagSets, name); tagSet != nil && tagSet.isUnreadable(name) {
				return fmt.Errorf("%s", unreadableTagMessage(name))
			}
		}
	}
	return nil
}

// isUnreadableDashboardConfiguration recognises the answer of Octopus when it already holds such a tag.
func isUnreadableDashboardConfiguration(err error) bool {
	return err != nil && strings.Contains(err.Error(), "is not a valid tag ID")
}

// dashboardConfigurationHiddenTags finds the tag lists of the state that lost a tag and gained none. Octopus does not
// report a tag that was deleted, but filters by it until the list is written again. These lists become null in the
// state, so that the next plan writes them, also when the configuration no longer names the tag. A list that gained a
// tag was written by somebody else, which removed the deleted ones.
func dashboardConfigurationHiddenTags(state *schemas.DashboardConfigurationResourceModel, answer *dashboardConfiguration) []*types.List {
	var hidden []*types.List
	for _, filter := range dashboardFilters(state, answer) {
		if filter.entities != "" {
			continue
		}
		current := util.ExpandStringList(*filter.model)
		lost, gained := withoutFold(current, *filter.held), withoutFold(*filter.held, current)
		if filter.model.IsNull() || len(lost) > 0 && len(gained) == 0 {
			hidden = append(hidden, filter.model)
		}
	}
	return hidden
}

func (r *dashboardConfigurationResource) lock(spaceID string) (unlock func()) {
	key := "dashboard_configuration/" + strings.ToLower(spaceID)
	internal.KeyedMutex.Lock(key)
	return func() { internal.KeyedMutex.Unlock(key) }
}

// write stores the planned configuration, and puts what Octopus answers into the plan.
func (r *dashboardConfigurationResource) write(ctx context.Context, plan *schemas.DashboardConfigurationResourceModel) error {
	spaceID := resolveDashboardConfigurationSpaceID(r.Client, plan.SpaceID)
	if err := r.checkReadableTags(spaceID, plan); err != nil {
		return err
	}
	defer r.lock(spaceID)()
	configuration, err := putDashboardConfiguration(ctx, r.Client, spaceID, expandDashboardConfiguration(plan))
	if err != nil {
		return err
	}
	r.dashboardConfigurationWrites.Store(strings.ToLower(spaceID), true)
	flattenDashboardConfiguration(configuration, plan)
	return nil
}

// clear removes every filter, unless this run has written the configuration. Terraform does not order the create and
// the destroy of a renamed resource.
func (r *dashboardConfigurationResource) clear(ctx context.Context, spaceID string) error {
	defer r.lock(spaceID)()
	if _, written := r.dashboardConfigurationWrites.Load(strings.ToLower(spaceID)); written {
		return nil
	}
	_, err := putDashboardConfiguration(ctx, r.Client, spaceID, expandDashboardConfiguration(&schemas.DashboardConfigurationResourceModel{}))
	return err
}

// putDashboardConfiguration repeats the first write for a user when another client made it at the same moment. The repeated one is an update.
func putDashboardConfiguration(ctx context.Context, client newclient.Client, spaceID string, request *dashboardConfigurationRequest) (configuration *dashboardConfiguration, err error) {
	retryable := func(err error) bool {
		return errors.IsTransientFailure(err) || strings.Contains(err.Error(), "IX_DashboardConfiguration_SpaceId_UserId")
	}
	err = errors.RetryWhile(ctx, "Writing the dashboard configuration of "+spaceID, retryable, func() error {
		configuration, err = modifyDashboardConfiguration(client, spaceID, request)
		return err
	})
	return configuration, err
}
