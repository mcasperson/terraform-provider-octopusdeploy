package octopusdeploy

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/userroles"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// canonicalUserRolePermissions maps permission names case-insensitively to the
// spelling Octopus stores, and adds the View permission Octopus implies for
// every Edit/Delete grant (PermissionListExtensionMethods.WithRequiredViewPermissions).
func canonicalUserRolePermissions(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, v := range values {
		if c, ok := userRolePermissionByLower[strings.ToLower(strings.TrimSpace(v))]; ok {
			add(c)
		}
	}
	for _, p := range append([]string{}, out...) {
		switch {
		case strings.HasSuffix(p, "EditUnscoped"):
			if c, ok := userRolePermissionByLower[strings.ToLower(strings.TrimSuffix(p, "EditUnscoped")+"ViewUnscoped")]; ok {
				add(c)
			}
		case strings.HasSuffix(p, "Edit"), strings.HasSuffix(p, "Delete"):
			if c, ok := userRolePermissionByLower[strings.ToLower(strings.TrimSuffix(p, "Edit")+"View")]; ok {
				add(c)
			}
			if c, ok := userRolePermissionByLower[strings.ToLower(strings.TrimSuffix(p, "Delete")+"View")]; ok {
				add(c)
			}
		}
	}
	sort.Strings(out)
	return out
}

func validateUserRolePermission(system bool) schema.SchemaValidateFunc {
	return func(v interface{}, k string) ([]string, []error) {
		s, ok := v.(string)
		if !ok {
			return nil, []error{fmt.Errorf("%s: expected a permission name string", k)}
		}
		c, known := userRolePermissionByLower[strings.ToLower(strings.TrimSpace(s))]
		if !known {
			return nil, []error{fmt.Errorf("%s: %q is not a known Octopus permission", k, s)}
		}
		if system {
			if !userRoleSystemOnlyPermissions[c] && !userRoleMixedScopePermissions[c] {
				return nil, []error{fmt.Errorf("%s: %q is a space-only permission and cannot be granted at system level", k, c)}
			}
		} else if userRoleSystemOnlyPermissions[c] && !userRoleMixedScopePermissions[c] {
			return nil, []error{fmt.Errorf("%s: %q is a system-only permission and cannot be granted at space level", k, c)}
		}
		return nil, nil
	}
}

func planUserRolePermissions(d *schema.ResourceDiff) error {
	for _, attr := range []string{"granted_space_permissions", "granted_system_permissions"} {
		if v, ok := d.GetOk(attr); ok {
			if err := d.SetNew(attr, canonicalUserRolePermissions(getSliceFromTerraformTypeList(v))); err != nil {
				return fmt.Errorf("planning %s: %s", attr, err)
			}
		}
	}
	return nil
}

func expandUserRole(d *schema.ResourceData) *userroles.UserRole {
	userRole := &userroles.UserRole{}
	userRole.ID = d.Id()

	// Octopus forces CanBeDeleted=true on create and ignores it on update, so
	// it is never sent; the server-derived description lists are likewise
	// never sent (they are Computed only).
	if v, ok := d.GetOk("description"); ok {
		userRole.Description = strings.TrimSpace(v.(string))
	}

	if v, ok := d.GetOk("granted_space_permissions"); ok {
		userRole.GrantedSpacePermissions = canonicalUserRolePermissions(getSliceFromTerraformTypeList(v))
	} else {
		userRole.GrantedSpacePermissions = []string{}
	}

	if v, ok := d.GetOk("granted_system_permissions"); ok {
		userRole.GrantedSystemPermissions = canonicalUserRolePermissions(getSliceFromTerraformTypeList(v))
	} else {
		userRole.GrantedSystemPermissions = []string{}
	}

	if v, ok := d.GetOk("name"); ok {
		userRole.Name = v.(string)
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
	// Computed-only fields cannot carry validators.
	for _, field := range dataSchema {
		field.ValidateFunc = nil
		if elem, ok := field.Elem.(*schema.Schema); ok {
			elem.ValidateFunc = nil
		}
	}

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
	name := &schema.Schema{
		Description: "The name of this user role, 1-200 characters. Octopus stores it exactly as written, including leading or trailing spaces, " +
			"and refuses a name another user role already holds, case-insensitively (`A user role with this name already exists.`). " +
			"The name `all` (any case) is reserved. A name over 200 characters is refused at plan instead of failing with a server 500.",
		Required: true,
		Type:     schema.TypeString,
		ValidateFunc: func(v interface{}, k string) ([]string, []error) {
			s, ok := v.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return nil, []error{fmt.Errorf("%s: name must not be empty or only whitespace", k)}
			}
			if strings.EqualFold(s, "all") {
				return nil, []error{fmt.Errorf("%s: %q is reserved", k, s)}
			}
			if len(s) > 200 {
				return nil, []error{fmt.Errorf("%s: name must be at most 200 characters (got %d)", k, len(s))}
			}
			return nil, nil
		},
	}
	description := getDescriptionSchema("user role")
	description.ValidateFunc = func(v interface{}, k string) ([]string, []error) {
		if s, ok := v.(string); ok && len(strings.TrimSpace(s)) > 10240 {
			return nil, []error{fmt.Errorf("%s: description must be at most 10240 characters after trimming", k)}
		}
		return nil, nil
	}
	// Octopus trims the description on save; suppress the resulting diff.
	description.DiffSuppressFunc = func(k, old, new string, d *schema.ResourceData) bool {
		return strings.TrimSpace(old) == strings.TrimSpace(new)
	}

	return map[string]*schema.Schema{
		"can_be_deleted": {
			Computed: true,
			Description: "Whether Octopus allows this user role to be deleted. Octopus always stores `true` for roles created " +
				"through this resource and ignores the value on update, so it is read-only.",
			Type: schema.TypeBool,
		},
		"description": description,
		"granted_space_permissions": {
			Description: "The space permissions this user role grants, by Octopus permission name, for example `DeploymentView`. " +
				"Names are case-insensitive and are stored in canonical form. Octopus adds the `View` permission implied by an " +
				"`Edit`/`Delete` grant; the plan shows those implied permissions. System-only permissions such as `SpaceCreate` are refused.",
			Elem:     &schema.Schema{Type: schema.TypeString, ValidateFunc: validateUserRolePermission(false)},
			Computed: true,
			Optional: true,
			Type:     schema.TypeSet,
		},
		"granted_system_permissions": {
			Description: "The system permissions this user role grants, by Octopus permission name, for example `SpaceCreate`. " +
				"Names are case-insensitive and are stored in canonical form. Octopus adds the `View` permission implied by an " +
				"`Edit`/`Delete` grant; the plan shows those implied permissions. Space-only permissions are refused.",
			Elem:     &schema.Schema{Type: schema.TypeString, ValidateFunc: validateUserRolePermission(true)},
			Computed: true,
			Optional: true,
			Type:     schema.TypeSet,
		},
		"id":   getIDSchema(),
		"name": name,
		"space_permission_descriptions": {
			Computed: true,
			Description: "The descriptions Octopus gives the space permissions this user role grants. Octopus derives them from " +
				"`granted_space_permissions`, so this attribute is read-only.",
			Elem: &schema.Schema{Type: schema.TypeString},
			Type: schema.TypeList,
		},
		"supported_restrictions": {
			Computed:    true,
			Description: "Octopus never returns a value for this attribute for user roles, so it is read-only and always empty.",
			Elem:        &schema.Schema{Type: schema.TypeString},
			Type:        schema.TypeList,
		},
		"system_permission_descriptions": {
			Computed: true,
			Description: "The descriptions Octopus gives the system permissions this user role grants. Octopus derives them from " +
				"`granted_system_permissions`, so this attribute is read-only.",
			Elem: &schema.Schema{Type: schema.TypeString},
			Type: schema.TypeList,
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

	if userRole.SpacePermissionDescriptions == nil {
		userRole.SpacePermissionDescriptions = []string{}
	}
	if err := d.Set("space_permission_descriptions", userRole.SpacePermissionDescriptions); err != nil {
		return fmt.Errorf("error setting space_permission_descriptions: %s", err)
	}

	if userRole.SupportedRestrictions == nil {
		userRole.SupportedRestrictions = []string{}
	}
	if err := d.Set("supported_restrictions", userRole.SupportedRestrictions); err != nil {
		return fmt.Errorf("error setting supported_restrictions: %s", err)
	}

	if userRole.SystemPermissionDescriptions == nil {
		userRole.SystemPermissionDescriptions = []string{}
	}
	if err := d.Set("system_permission_descriptions", userRole.SystemPermissionDescriptions); err != nil {
		return fmt.Errorf("error setting system_permission_descriptions: %s", err)
	}

	d.SetId(userRole.GetID())

	return nil
}
