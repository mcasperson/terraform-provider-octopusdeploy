package octopusdeploy_framework

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func TestAccDeploymentTargetTagBasic(t *testing.T) {
	parallelExclusive(t, "deployment_target_tag")
	tag := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourcePrefix := "octopusdeploy_deployment_target_tag." + tag

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccDeploymentTargetTagConfig(tag, tag),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDeploymentTargetTagExists(resourcePrefix),
					resource.TestCheckResourceAttr(resourcePrefix, "tag", tag),
					resource.TestCheckResourceAttr(resourcePrefix, "id", tag),
					resource.TestCheckResourceAttrSet(resourcePrefix, "space_id"),
				),
			},
			{
				ResourceName:      resourcePrefix,
				ImportState:       true,
				ImportStateId:     tag,
				ImportStateVerify: true,
			},
		},
	})
}

// A tag has nothing but its own value, so changing it replaces the tag; Octopus
// has no modify endpoint to change it in place.
func TestAccDeploymentTargetTagReplacement(t *testing.T) {
	parallelExclusive(t, "deployment_target_tag")
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourcePrefix := "octopusdeploy_deployment_target_tag." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccDeploymentTargetTagConfig(name, name+"-first"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourcePrefix, "tag", name+"-first"),
				),
			},
			{
				Config: testAccDeploymentTargetTagConfig(name, name+"-second"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDeploymentTargetTagExists(resourcePrefix),
					resource.TestCheckResourceAttr(resourcePrefix, "tag", name+"-second"),
					testAccCheckDeploymentTargetTagAbsent(name+"-first"),
				),
			},
		},
	})
}

// Octopus registers tags case-insensitively, and a tag is often registered by a
// deployment target before Terraform gets to it, so the provider looks the tag
// up rather than surfacing the database duplicate key error.
func TestAccDeploymentTargetTagRejectsTagThatAlreadyExists(t *testing.T) {
	parallelExclusive(t, "deployment_target_tag")
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:      testAccDeploymentTargetTagDuplicateConfig(name),
				ExpectError: regexp.MustCompile(`(?i)already\s+exists\s+in`),
			},
		},
	})
}

func TestAccDeploymentTargetTagValidatesTag(t *testing.T) {
	parallelExclusive(t, "deployment_target_tag")
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				// The server stores a tag containing a slash but can never read it
				// back, so the provider refuses it up front.
				Config:      testAccDeploymentTargetTagConfig(name, "aws/eu"),
				ExpectError: regexp.MustCompile(`(?i)forward\s+slash`),
			},
			{
				Config:      testAccDeploymentTargetTagConfig(name, ""),
				ExpectError: regexp.MustCompile(`must not be blank`),
			},
			{
				Config:      testAccDeploymentTargetTagConfig(name, strings.Repeat("t", schemas.DeploymentTargetTagMaxLength+1)),
				ExpectError: regexp.MustCompile(`must not be\s+longer than 200`),
			},
		},
	})
}

func TestResolveDeploymentTargetTagSpaceID(t *testing.T) {
	client := newclient.NewClientS(&newclient.HttpSession{}, "Spaces-7")

	require.Equal(t, "Spaces-7", resolveDeploymentTargetTagSpaceID(client, types.StringNull()))
	require.Equal(t, "Spaces-7", resolveDeploymentTargetTagSpaceID(client, types.StringValue("")))
	require.Equal(t, "Spaces-9", resolveDeploymentTargetTagSpaceID(client, types.StringValue("Spaces-9")))
}

func TestDeploymentTargetTagPaths(t *testing.T) {
	require.Equal(t, "/api/Spaces-1/deploymenttargettags", deploymentTargetTagsPath("Spaces-1"))

	// The tag is free text, so it is escaped when it is addressed as a path
	// segment; a tag is also its ID, so the escaped form is what the read and
	// delete endpoints are given.
	require.Equal(t, "/api/Spaces-1/deploymenttargettags/web", deploymentTargetTagPath("Spaces-1", "web"))
	require.Equal(t, "/api/Spaces-1/deploymenttargettags/eu%20west", deploymentTargetTagPath("Spaces-1", "eu west"))
	require.Equal(t, "/api/Spaces-1/deploymenttargettags/50%25", deploymentTargetTagPath("Spaces-1", "50%"))
	require.Equal(t, "/api/Spaces-1/deploymenttargettags/canary%23canary", deploymentTargetTagPath("Spaces-1", "canary#canary"))
}

func TestFlattenDeploymentTargetTag(t *testing.T) {
	tag := &deploymentTargetTag{Tag: "canary", SpaceID: "Spaces-1"}

	var model schemas.DeploymentTargetTagResourceModel
	flattenDeploymentTargetTag(tag, &model)

	require.Equal(t, "canary", model.ID.ValueString())
	require.Equal(t, "canary", model.Tag.ValueString())
	require.Equal(t, "Spaces-1", model.SpaceID.ValueString())
}

func TestFlattenDeploymentTargetTagForDataSource(t *testing.T) {
	value, diags := flattenDeploymentTargetTagForDataSource(&deploymentTargetTag{Tag: "canary", SpaceID: "Spaces-1"})
	require.False(t, diags.HasError())

	object, ok := value.(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("canary"), object.Attributes()["id"])
	require.Equal(t, types.StringValue("canary"), object.Attributes()["tag"])
	require.Equal(t, types.StringValue("Spaces-1"), object.Attributes()["space_id"])
}

func TestFilterDeploymentTargetTags(t *testing.T) {
	tags := []*deploymentTargetTag{
		{Tag: "canary", SpaceID: "Spaces-1"},
		{Tag: "Canary archive", SpaceID: "Spaces-1"},
		{Tag: "blue-green", SpaceID: "Spaces-1"},
	}

	require.Len(t, filterDeploymentTargetTags(tags, nil, "", ""), 3)

	// The name filter matches the whole tag but ignores case, because Octopus
	// stores tags case-insensitively.
	exact := filterDeploymentTargetTags(tags, nil, "canary", "")
	require.Len(t, exact, 1)
	require.Equal(t, "canary", exact[0].Tag)

	caseInsensitive := filterDeploymentTargetTags(tags, nil, "CANARY", "")
	require.Len(t, caseInsensitive, 1)
	require.Equal(t, "canary", caseInsensitive[0].Tag)

	partial := filterDeploymentTargetTags(tags, nil, "", "CANARY")
	require.Len(t, partial, 2)

	// A tag is its own ID, so the id filter addresses tags directly.
	byID := filterDeploymentTargetTags(tags, []string{"Blue-Green"}, "", "")
	require.Len(t, byID, 1)
	require.Equal(t, "blue-green", byID[0].Tag)

	require.Empty(t, filterDeploymentTargetTags(tags, nil, "missing", ""))
}

func TestPageDeploymentTargetTags(t *testing.T) {
	tags := []*deploymentTargetTag{
		{Tag: "one"},
		{Tag: "two"},
		{Tag: "three"},
	}

	require.Len(t, pageDeploymentTargetTags(tags, 0, 0), 3)
	require.Len(t, pageDeploymentTargetTags(tags, 1, 0), 2)
	require.Len(t, pageDeploymentTargetTags(tags, 0, 2), 2)
	require.Len(t, pageDeploymentTargetTags(tags, 2, 2), 1)
	require.Empty(t, pageDeploymentTargetTags(tags, 5, 2))
}

func testAccCheckDeploymentTargetTagExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		if _, err := getDeploymentTargetTag(octoClient, octoClient.GetSpaceID(), rs.Primary.ID); err != nil {
			return fmt.Errorf("error retrieving deployment target tag: %s", err)
		}

		return nil
	}
}

func testAccCheckDeploymentTargetTagAbsent(tag string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		_, err := getDeploymentTargetTag(octoClient, octoClient.GetSpaceID(), tag)
		if err == nil {
			return fmt.Errorf("the deployment target tag '%s' should have been deleted", tag)
		}

		if apiError, ok := err.(*core.APIError); !ok || apiError.StatusCode != http.StatusNotFound {
			return fmt.Errorf("error retrieving deployment target tag: %s", err)
		}

		return nil
	}
}

func testAccDeploymentTargetTagConfig(resourceID string, tag string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_deployment_target_tag" "%[1]s" {
  tag = "%[2]s"
}
`, resourceID, tag)
}

// The second resource names the tag the first one registered, in the other case,
// so the provider has to reject it rather than let Octopus report a duplicate
// key. depends_on keeps the two creations ordered, which makes the failure the
// provider raises rather than a race between them.
func testAccDeploymentTargetTagDuplicateConfig(name string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_deployment_target_tag" "%[1]s_lower" {
  tag = "%[2]s"
}

resource "octopusdeploy_deployment_target_tag" "%[1]s_upper" {
  tag        = "%[3]s"
  depends_on = [octopusdeploy_deployment_target_tag.%[1]s_lower]
}
`, name, strings.ToLower(name), strings.ToUpper(name))
}
