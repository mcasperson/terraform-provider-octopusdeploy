package octopusdeploy

import (
	"context"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/userroles"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandUserRole(d *schema.ResourceData) *userroles.UserRole {
	userRole := &userroles.UserRole{}
	userRole.ID = d.Id()

	if v, ok := d.GetOk("can_be_deleted"); ok {
		userRole.CanBeDeleted = v.(bool)
	}

	if v, ok := d.GetOk("description"); ok {
		userRole.Description = v.(string)
	}

	if v, ok := d.GetOk("granted_space_permissions"); ok {
		userRole.GrantedSpacePermissions = getSliceFromTerraformTypeList(v)
	} else {
		userRole.GrantedSpacePermissions = []string{}
	}

	if v, ok := d.GetOk("granted_system_permissions"); ok {
		userRole.GrantedSystemPermissions = getSliceFromTerraformTypeList(v)
	} else {
		userRole.GrantedSystemPermissions = []string{}
	}

	if v, ok := d.GetOk("name"); ok {
		userRole.Name = v.(string)
	}

	if v, ok := d.GetOk("space_permission_descriptions"); ok {
		userRole.SpacePermissionDescriptions = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("supported_restrictions"); ok {
		userRole.SupportedRestrictions = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("system_permission_descriptions"); ok {
		userRole.SystemPermissionDescriptions = getSliceFromTerraformTypeList(v)
	}

	return userRole
}

func flattenUserRole(userRole *userroles.UserRole) map[string]interface{} {
	if userRole == nil {
		return nil
	}

	return map[string]interface{}{
		"can_be_deleted":                 userRole.CanBeDeleted,
		"description":                    userRole.Description,
		"granted_space_permissions":      userRole.GrantedSpacePermissions,
		"granted_system_permissions":     userRole.GrantedSystemPermissions,
		"id":                             userRole.GetID(),
		"name":                           userRole.Name,
		"space_permission_descriptions":  userRole.SpacePermissionDescriptions,
		"supported_restrictions":         userRole.SupportedRestrictions,
		"system_permission_descriptions": userRole.SystemPermissionDescriptions,
	}
}

func getUserRoleDataSchema() map[string]*schema.Schema {
	dataSchema := getUserRoleSchema()
	setDataSchema(&dataSchema)

	return map[string]*schema.Schema{
		"id":           getDataSchemaID(),
		"ids":          getQueryIDs(),
		"partial_name": getQueryPartialName(),
		"skip":         getQuerySkip(),
		"take":         getQueryTake(),
		"space_id":     getQuerySpaceID(),
		"user_roles": {
			Computed:    true,
			Description: "A list of user roles that match the filter(s).",
			Elem:        &schema.Resource{Schema: dataSchema},
			Optional:    false,
			Type:        schema.TypeList,
		},
	}
}

func getUserRoleSchema() map[string]*schema.Schema {
	name := getNameSchema(true)
	name.Description = "The name of this user role. Octopus stores it exactly as written, including any leading or trailing spaces, " +
		"and refuses a name another user role already holds (`A user role with this name already exists. Please choose a different name.`). " +
		"A name of 200 characters is accepted; a longer one is answered with a 500 error about truncating the database column, which is not a message a client can act on."

	return map[string]*schema.Schema{
		"can_be_deleted": {
			Computed: true,
			Description: "Whether Octopus allows this user role to be deleted. Octopus stores `true` for every role this resource writes, " +
				"whatever is sent, so `false` never converges and every plan shows `true -> false`. Leave the attribute out, or set it to `true`.",
			Optional: true,
			Type:     schema.TypeBool,
		},
		"description": getDescriptionSchema("user role"),
		"granted_space_permissions": {
			Description: "The space permissions this user role grants, by Octopus permission name, for example `DeploymentView`. " +
				"Octopus refuses an unknown name, and refuses a system-only permission such as `SpaceCreate` here " +
				"(`The following are not valid Space permissions: SpaceCreate.`). The attribute is a set, so the order written is not significant.",
			Elem:     &schema.Schema{Type: schema.TypeString},
			Optional: true,
			Type:     schema.TypeSet,
		},
		"granted_system_permissions": {
			Description: "The system permissions this user role grants, by Octopus permission name, for example `SpaceCreate`. " +
				"Octopus adds the permissions a grant depends on (granting `SpaceDelete` also grants `SpaceView`) and answers the list in " +
				"alphabetical order, so write the list alphabetically and include the implied permissions. Otherwise every plan shows a diff.",
			Elem:     &schema.Schema{Type: schema.TypeString},
			Optional: true,
			Type:     schema.TypeList,
		},
		"id":   getIDSchema(),
		"name": name,
		"space_permission_descriptions": {
			Computed: true,
			Description: "The descriptions Octopus gives the space permissions this user role grants. Octopus derives them from " +
				"`granted_space_permissions`, so leave the attribute out. A list that does not match what Octopus derives, such as one " +
				"that omits the description of a permission added later, plans a removal on every run.",
			Elem:     &schema.Schema{Type: schema.TypeString},
			Optional: true,
			Type:     schema.TypeList,
		},
		"supported_restrictions": {
			Description: "Octopus ignores this value on create and on update, and never returns one, so any value shows as an addition " +
				"on every plan. Leave the attribute out.",
			Elem:     &schema.Schema{Type: schema.TypeString},
			Optional: true,
			Type:     schema.TypeList,
		},
		"system_permission_descriptions": {
			Computed: true,
			Description: "The descriptions Octopus gives the system permissions this user role grants. Octopus derives them from " +
				"`granted_system_permissions`, so leave the attribute out.",
			Elem:     &schema.Schema{Type: schema.TypeString},
			Optional: true,
			Type:     schema.TypeList,
		},
	}
}

func setUserRole(ctx context.Context, d *schema.ResourceData, userRole *userroles.UserRole) error {
	if err := setAttributes(d, map[string]interface{}{
		"can_be_deleted": userRole.CanBeDeleted,
		"description":    userRole.Description,
		"id":             userRole.GetID(),
	}); err != nil {
		return err
	}

	if err := d.Set("granted_space_permissions", userRole.GrantedSpacePermissions); err != nil {
		return fmt.Errorf("error setting granted_space_permissions: %s", err)
	}

	if err := d.Set("granted_system_permissions", userRole.GrantedSystemPermissions); err != nil {
		return fmt.Errorf("error setting granted_system_permissions: %s", err)
	}

	if err := d.Set("name", userRole.Name); err != nil {
		return err
	}

	if err := d.Set("space_permission_descriptions", userRole.SpacePermissionDescriptions); err != nil {
		return fmt.Errorf("error setting space_permission_descriptions: %s", err)
	}

	if err := d.Set("supported_restrictions", userRole.SupportedRestrictions); err != nil {
		return fmt.Errorf("error setting supported_restrictions: %s", err)
	}

	if err := d.Set("system_permission_descriptions", userRole.SystemPermissionDescriptions); err != nil {
		return fmt.Errorf("error setting system_permission_descriptions: %s", err)
	}

	d.SetId(userRole.GetID())

	return nil
}
