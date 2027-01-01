package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

func TestGitTriggerSourcesSendEmptyFilePathListsAsEmptyArrays(t *testing.T) {
	emptyList, _ := types.ListValue(types.StringType, []attr.Value{})
	source, _ := types.ObjectValue(sourcesObjectType(), map[string]attr.Value{
		"deployment_action_slug": types.StringValue("deploy"),
		"git_dependency_name":    types.StringValue(""),
		"include_file_paths":     emptyList,
		"exclude_file_paths":     emptyList,
	})
	sources, _ := types.ListValue(types.ObjectType{AttrTypes: sourcesObjectType()}, []attr.Value{source})

	body, err := json.Marshal(convertListToGitTriggerSources(sources))

	require.NoError(t, err)
	require.JSONEq(t, `[{"DeploymentActionSlug":"deploy","GitDependencyName":"","IncludeFilePaths":[],"ExcludeFilePaths":[]}]`, string(body))
}

func TestAccGitTriggerImport(t *testing.T) {
	t.Parallel()
	resourceID := testAccTriggerResourceID()
	resourceName := "octopusdeploy_git_trigger." + resourceID + "_first"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccGitTriggerFixtures(resourceID),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: testAccGitTriggerImportStateIdFunc(resourceName),
			},
		},
	})
}

func testAccGitTriggerImportStateIdFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("Not found: %s", resourceName)
		}

		return rs.Primary.ID, nil
	}
}
