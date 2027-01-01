package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Only disabled tenants can be created on an unlicensed server
// (CreateTenantCommandHandler checks the license only when IsDisabled is
// false), so the apply tests below use is_disabled = true throughout.

// Octopus answers tenant tags in canonical "TagSet/Name" form. Naming the
// same tag by its "TagSets-N/Tags-M" ID used to fail with "Provider
// produced inconsistent result after apply"; the spelling in state is kept.
func TestAccTenantAdversarialTagByID(t *testing.T) {
	t.Parallel()
	suffix := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "octopusdeploy_tag_set" "ts" {
  name   = "TenantTagsAdv%s"
  scopes = ["Tenant"]
}
resource "octopusdeploy_tag" "east" {
  name       = "east"
  color      = "#000000"
  tag_set_id = octopusdeploy_tag_set.ts.id
}
resource "octopusdeploy_tenant" "t" {
  name         = "TenantAdv%s"
  is_disabled  = true
  tenant_tags  = [octopusdeploy_tag.east.id]
}`, suffix, suffix),
			// The post-apply plan check in resource.Test fails if the
			// canonical answer does not match the ID spelling in config.
		}},
	})
}

// A whitespace-padded name is trimmed by Octopus (Tenant.ChangeName), so
// state disagreed with the plan. It is refused at plan now.
func TestAccTenantAdversarialPaddedName(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config:      fmt.Sprintf("resource \"octopusdeploy_tenant\" \"t\" {\n name = \"  %s  \"\n is_disabled = true\n}", name),
			ExpectError: regexp.MustCompile(`must not start or end with whitespace`),
		}, {
			Config:      "resource \"octopusdeploy_tenant\" \"t\" {\n name = \"   \"\n is_disabled = true\n}",
			ExpectError: regexp.MustCompile(`must not be blank`),
		}},
	})
}

// Blank and padded tags fail Octopus's tag lookup at apply; refused at plan.
func TestAccTenantAdversarialBlankTag(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	base := fmt.Sprintf("resource \"octopusdeploy_tenant\" \"t\" {\n name = \"%s\"\n is_disabled = true\n tenant_tags = [%s]\n}", name, "%s")
	for _, tag := range []string{`""`, `" "`, `" TenantTagsAdv/east "`} {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			Steps: []resource.TestStep{{
				Config:      fmt.Sprintf(base, tag),
				ExpectError: regexp.MustCompile(`must not be blank|must not start or end with whitespace`),
			}},
		})
	}
}

// ModifyTenantCommandHandler refuses descriptions of 10240+ characters.
func TestAccTenantAdversarialLongDescription(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config:      fmt.Sprintf("resource \"octopusdeploy_tenant\" \"t\" {\n name = \"%s\"\n is_disabled = true\n description = \"%s\"\n}", name, strings.Repeat("x", 10240)),
			ExpectError: regexp.MustCompile(`10239`),
		}},
	})
}

// Changing space_id used to attempt an in-place update against the new
// space and fail with "unable to load tenant". It must replace.
func TestAccTenantAdversarialSpaceChangeReplaces(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	space := NewTestSpace(t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: fmt.Sprintf("resource \"octopusdeploy_tenant\" \"t\" {\n name = \"%s\"\n is_disabled = true\n}", name)},
			{Config: fmt.Sprintf("resource \"octopusdeploy_tenant\" \"t\" {\n name = \"%s\"\n is_disabled = true\n space_id = \"%s\"\n}", name, space.ID)},
		},
	})
}

func TestAccTenantAdversarialImportWithSpace(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: fmt.Sprintf("resource \"octopusdeploy_tenant\" \"t\" {\n name = \"%s\"\n is_disabled = true\n}", name)},
			{
				ResourceName: "octopusdeploy_tenant.t",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return "Spaces-1:" + s.RootModule().Resources["octopusdeploy_tenant.t"].Primary.ID, nil
				},
				ImportStateVerify: true,
			},
		},
	})
}

func TestTenantSpaceIDRequiresReplace(t *testing.T) {
	s := schemas.TenantSchema{}.GetResourceSchema()
	sa, ok := s.Attributes["space_id"].(resourceSchema.StringAttribute)
	if !ok {
		t.Fatalf("space_id is %T, expected StringAttribute", s.Attributes["space_id"])
	}
	if len(sa.PlanModifiers) < 2 {
		t.Errorf("space_id has %d plan modifiers, expected UseStateForUnknown and RequiresReplace", len(sa.PlanModifiers))
	}
}
