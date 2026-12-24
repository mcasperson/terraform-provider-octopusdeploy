package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/projects"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	projectQueryTemplate = "/api/{spaceId}/projects{/id}{?name,skip,ids,clone,take,partialName,clonedFromProjectId}"
	projectIconTemplate  = "/api/{spaceId}/projects/{id}/logo/icon"
)

// projectIcon is nil for a project whose logo is an uploaded image.
type projectIcon struct {
	ID    string `json:"Id"`
	Color string `json:"Color"`
}

// projectDocument is a project as Octopus answers it, with the icon and the project template the client library does
// not model.
type projectDocument struct {
	projects.Project
	Icon                   *projectIcon
	ProjectTemplateDetails *projectTemplateDetails
}

// UnmarshalJSON is needed because the one of the embedded project would otherwise read the whole
// document and leave out the other fields.
func (d *projectDocument) UnmarshalJSON(data []byte) error {
	if err := json.Unmarshal(data, &d.Project); err != nil {
		return err
	}

	var fields struct {
		Icon                   *projectIcon
		ProjectTemplateDetails *projectTemplateDetails
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	d.Icon = fields.Icon
	d.ProjectTemplateDetails = fields.ProjectTemplateDetails
	return nil
}

func getProject(client newclient.Client, spaceID string, id string) (*projectDocument, error) {
	return newclient.GetByID[projectDocument](client, projectQueryTemplate, spaceID, id)
}

func queryProjects(client newclient.Client, spaceID string, query projects.ProjectsQuery) (*resources.Resources[*projectDocument], error) {
	return newclient.GetByQuery[projectDocument](client, projectQueryTemplate, spaceID, query)
}

// writeProjectIcon gives the project the configured icon. Octopus ignores an icon in the project document
// itself, so it has a request of its own. That request also deletes an uploaded logo. Pass the icon of the
// configuration, not of the plan: the plan repeats the icon in the state when the configuration names none,
// and writing that would undo a logo that was changed in Octopus after the plan was made.
func writeProjectIcon(client newclient.Client, spaceID string, projectID string, configured types.Object, held *projectIcon) error {
	icon := expandProjectIcon(configured)
	if icon == nil || (held != nil && *icon == *held) {
		return nil
	}

	path, err := client.URITemplateCache().Expand(projectIconTemplate, map[string]any{"spaceId": spaceID, "id": projectID})
	if err != nil {
		return err
	}

	body := map[string]string{"IconId": icon.ID, "IconColor": icon.Color}
	if _, err := newclient.Post[struct{}](client.HttpSession(), path, body); err != nil {
		return fmt.Errorf("error setting icon %q with color %q: %w", icon.ID, icon.Color, err)
	}
	return nil
}

// keepPlannedProjectIcon answers the planned icon, as Terraform requires, even when the icon was changed in
// Octopus after the plan was made. The next refresh reads that change.
func keepPlannedProjectIcon(target *projectResourceModel, plan projectResourceModel) {
	if !plan.Icon.IsUnknown() {
		target.Icon = plan.Icon
	}
}

func getProjectIconAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"id":    types.StringType,
		"color": types.StringType,
	}
}

func expandProjectIcon(icon types.Object) *projectIcon {
	if icon.IsNull() || icon.IsUnknown() {
		return nil
	}

	id, _ := icon.Attributes()["id"].(types.String)
	color, _ := icon.Attributes()["color"].(types.String)
	return &projectIcon{ID: id.ValueString(), Color: color.ValueString()}
}

func flattenProjectIcon(icon *projectIcon) types.Object {
	if icon == nil {
		return types.ObjectNull(getProjectIconAttrTypes())
	}

	return util.ObjectValue(getProjectIconAttrTypes(), map[string]attr.Value{
		"id":    types.StringValue(icon.ID),
		"color": types.StringValue(icon.Color),
	})
}
