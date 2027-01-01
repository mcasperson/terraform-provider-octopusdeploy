package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// The adversarial tests of octopusdeploy_tag_set_sort_order. The three sort
// order resources share one implementation, which the environment resource's
// tests cover; these add what is specific to the tag set collection, measured
// on the local server (2027.0.13664) and in the decompiled
// SortTagSetsCommandHandler:
//
//   - the handler matches IDs with `==`, so it is case-sensitive even though
//     the rest of the API is not; a lower-case ID in the body is refused as
//     "not specified". The provider must therefore write the server's
//     spelling, and keep the configuration's spelling in state;
//   - the refusal for an order that leaves an item out names "tag sets";
//   - every space carries a system tag set ("Default Target Tags") that the
//     resource must carry in its tail, never drop;
//   - a tag set deleted outside Terraform must be reported, not written back.

// The list shapes and space IDs the plan must refuse, for the tag set
// resource. These are the shapes the environment tests refuse; the resource
// shares their schema, and these pin that the tag set kind is wired to the
// same validators.
func TestAccTagSetSortOrderRefusesInvalidValues(t *testing.T) {
	parallelExclusive(t, "tag_set_sort_order")
	for name, test := range map[string]struct{ space, ids, want string }{
		"ID repeated exactly":         {"Spaces-1", `["TagSets-1", "TagSets-1"]`, "Repeated ID"},
		"ID repeated in another case": {"Spaces-1", `["TagSets-1", "tagsets-1"]`, "Repeated ID"},
		"null element":                {"Spaces-1", `["TagSets-1", null]`, "must not contain null elements"},
		"blank element":               {"Spaces-1", `[""]`, "Blank ID"},
		"padded element":              {"Spaces-1", `[" TagSets-1"]`, "Padded ID"},
		"empty list":                  {"Spaces-1", `[]`, "at least 1 elements"},
		"empty space_id":              {"", `["TagSets-1"]`, "space_id is empty"},
		"space_id with a path":        {"Spaces-1/tagsets", `["TagSets-1"]`, "not the ID of a space"},
		"space_id with dot segments":  {"Spaces-1/../Spaces-1", `["TagSets-1"]`, "not the ID of a space"},
		"space_id with a query":       {"Spaces-1?x=1", `["TagSets-1"]`, "not the ID of a space"},
		"space_id with a fragment":    {"Spaces-1#f", `["TagSets-1"]`, "not the ID of a space"},
		"space slug":                  {"production", `["TagSets-1"]`, "not the ID of a space"},
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      fmt.Sprintf("resource \"octopusdeploy_tag_set_sort_order\" \"test\" {\nspace_id = %q\ntag_set_ids = %s\n}", test.space, test.ids),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(strings.ReplaceAll(test.want, " ", `\s+`)),
				}},
			})
		})
	}
}

// A tag set ID is not a space ID, even though it names an item of the order
// this resource manages.
func TestTagSetSortOrderImportRefusesIDsThatDoNotAddressASpace(t *testing.T) {
	server := sortOrderByServer(t, schemas.TagSetSortOrderKind, &[]string{}, func(int) string { return "" })
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(t.Context()).Errors())
	r := &sortOrderResource{Config: config, kind: schemas.TagSetSortOrderKind}

	for _, id := range []string{"", "  ", "Spaces-1/tagsets", "Spaces-1/../Spaces-1", "Spaces-1?x=1", "Spaces-1#f", "production", "Spaces-", "TagSets-1", "Environments-1"} {
		t.Run(fmt.Sprintf("%q", id), func(t *testing.T) {
			resp := &fwresource.ImportStateResponse{}
			r.ImportState(t.Context(), fwresource.ImportStateRequest{ID: id}, resp)
			require.True(t, resp.Diagnostics.HasError(), "import of %q was not refused", id)
			require.Equal(t, "Invalid import ID", resp.Diagnostics.Errors()[0].Summary())
		})
	}
}

const tagSetSortOrderRaceRefusal = "The sort order for one or more tag sets was not specified; an item may have been added recently by another user. Please try again."

// A tag set created between the read and the write makes Octopus refuse the
// body with its own wording. The provider reads the collection again and
// retries, and writes the server's spelling of a lower-case configured ID,
// which the handler's case-sensitive match would otherwise refuse.
func TestTagSetSortOrderWriteOrderRetriesTheRaceRefusal(t *testing.T) {
	held := []string{"TagSets-1", "TagSets-2"}
	writes := 0
	server := sortOrderByServer(t, schemas.TagSetSortOrderKind, &held, func(write int) string {
		writes = write
		if write > 1 {
			return ""
		}
		held = append(held, "TagSets-3")
		return tagSetSortOrderRaceRefusal
	})

	order, unknown, err := sortOrderByResource(t, server, schemas.TagSetSortOrderKind).writeOrder("Spaces-1", []string{"tagsets-2"})
	require.NoError(t, err)
	require.Empty(t, unknown)
	require.Equal(t, []string{"TagSets-2", "TagSets-1", "TagSets-3"}, order, "the write must use the server's spelling")
	require.Equal(t, []string{"TagSets-2", "TagSets-1", "TagSets-3"}, held)
	require.Equal(t, 2, writes, "the refusal should be retried once with a fresh read")
}

// Lower-case IDs converge through Terraform: the handler is case-sensitive,
// so the write carries the server's spelling, while state keeps the
// configuration's. The space's system tag set stays in the tail.
func TestAccTagSetSortOrderLowerCaseIDs(t *testing.T) {
	parallelExclusive(t, "tag_set_sort_order")
	localName := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_tag_set_sort_order." + localName

	var spaceID string
	ids := map[string]string{}
	capture := func(s *terraform.State) error {
		space, ok := s.RootModule().Resources["octopusdeploy_space."+localName]
		if !ok {
			return fmt.Errorf("space not found in state")
		}
		spaceID = space.Primary.ID
		for _, suffix := range []string{"a", "b", "c"} {
			item, ok := s.RootModule().Resources["octopusdeploy_tag_set."+localName+"_"+suffix]
			if !ok {
				return fmt.Errorf("tag set %s not found in state", suffix)
			}
			ids[suffix] = item.Primary.ID
		}
		return nil
	}

	config := func() string {
		var b strings.Builder
		fmt.Fprintf(&b, `
resource "octopusdeploy_space" "%[1]s" {
  name                  = "%[1]s"
  space_managers_teams  = ["teams-everyone"]
  is_task_queue_stopped = true
}
`, localName)
		for _, suffix := range []string{"a", "b", "c"} {
			fmt.Fprintf(&b, "\nresource \"octopusdeploy_tag_set\" \"%s_%s\" {\n  name = \"%s-%s\"\n  space_id = octopusdeploy_space.%s.id\n}\n", localName, suffix, localName, suffix, localName)
		}
		fmt.Fprintf(&b, `
resource "octopusdeploy_tag_set_sort_order" "%[1]s" {
  space_id    = octopusdeploy_space.%[1]s.id
  tag_set_ids = [lower(octopusdeploy_tag_set.%[1]s_c.id), lower(octopusdeploy_tag_set.%[1]s_a.id), lower(octopusdeploy_tag_set.%[1]s_b.id)]
}
`, localName)
		return b.String()
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config(),
				Check: resource.ComposeTestCheckFunc(
					capture,
					resource.TestCheckResourceAttr(resourceName, "tag_set_ids.#", "3"),
					testAccSortOrderInOctopus(schemas.TagSetSortOrderKind, &spaceID, ids, []string{"c", "a", "b"}),
					func(*terraform.State) error {
						items, err := listSortableItems(octoClient, spaceID, schemas.TagSetSortOrderKind)
						if err != nil {
							return err
						}
						if len(items) != 4 {
							return fmt.Errorf("space has %d tag sets, want the three test sets and the system set", len(items))
						}
						last := items[len(items)-1]
						if last.Name != "Default Target Tags" {
							return fmt.Errorf("last tag set is %q, want the system set in the tail", last.Name)
						}
						return nil
					},
				),
			},
			{
				Config: config(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				PreConfig: func() {
					testAccSortOrderSetInOctopus(t, schemas.TagSetSortOrderKind, spaceID, ids, []string{"a", "b", "c"})
				},
				Config: config(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate)},
				},
				Check: testAccSortOrderInOctopus(schemas.TagSetSortOrderKind, &spaceID, ids, []string{"c", "a", "b"}),
			},
			{
				// An ID that is not a tag set of the space is refused at
				// apply, before any write: the same path a tag set deleted
				// outside Terraform takes, since the refresh then drops it
				// from the collection the write is built from.
				Config: strings.Replace(config(), "lower(octopusdeploy_tag_set."+localName+"_b.id)",
					`"TagSets-999999"`, 1),
				ExpectError: regexp.MustCompile("Unknown tag sets"),
			},
		},
	})
}
