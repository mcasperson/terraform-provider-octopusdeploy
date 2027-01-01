package octopusdeploy_framework

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

// The list shapes and space IDs the plan must refuse. Every one of these
// ended in an inconsistent result, a write that could never converge, or a
// request to an endpoint the configuration does not name.
func TestAccEnvironmentSortOrderRefusesInvalidValues(t *testing.T) {
	parallelExclusive(t, "environment_sort_order")
	for name, test := range map[string]struct{ space, ids, want string }{
		"ID repeated exactly":         {"Spaces-1", `["Environments-1", "Environments-1"]`, "Repeated ID"},
		"ID repeated in another case": {"Spaces-1", `["Environments-1", "environments-1"]`, "Repeated ID"},
		"null element":                {"Spaces-1", `["Environments-1", null]`, "must not contain null elements"},
		"blank element":               {"Spaces-1", `[""]`, "Blank ID"},
		"padded element":              {"Spaces-1", `[" Environments-1"]`, "Padded ID"},
		"empty list":                  {"Spaces-1", `[]`, "at least 1 elements"},
		"empty space_id":              {"", `["Environments-1"]`, "space_id is empty"},
		"space_id with a path":        {"Spaces-1/environments", `["Environments-1"]`, "not the ID of a space"},
		"space_id with dot segments":  {"Spaces-1/../Spaces-1", `["Environments-1"]`, "not the ID of a space"},
		"space_id with a query":       {"Spaces-1?x=1", `["Environments-1"]`, "not the ID of a space"},
		"space_id with a fragment":    {"Spaces-1#f", `["Environments-1"]`, "not the ID of a space"},
		"space slug":                  {"production", `["Environments-1"]`, "not the ID of a space"},
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      fmt.Sprintf("resource \"octopusdeploy_environment_sort_order\" \"test\" {\nspace_id = %q\nenvironment_ids = %s\n}", test.space, test.ids),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(strings.ReplaceAll(test.want, " ", `\s+`)),
				}},
			})
		})
	}
}

// The import ID is written into request paths too, so it is held to the same
// shape as a configured space_id.
func TestSortOrderImportRefusesIDsThatDoNotAddressASpace(t *testing.T) {
	server := sortOrderByServer(t, schemas.EnvironmentSortOrderKind, &[]string{}, func(int) string { return "" })
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(t.Context()).Errors())
	r := &sortOrderResource{Config: config, kind: schemas.EnvironmentSortOrderKind}

	for _, id := range []string{"", "  ", "Spaces-1/environments", "Spaces-1/../Spaces-1", "Spaces-1?x=1", "Spaces-1#f", "production", "Spaces-", "Projects-1"} {
		t.Run(fmt.Sprintf("%q", id), func(t *testing.T) {
			resp := &fwresource.ImportStateResponse{}
			r.ImportState(t.Context(), fwresource.ImportStateRequest{ID: id}, resp)
			require.True(t, resp.Diagnostics.HasError(), "import of %q was not refused", id)
			require.Equal(t, "Invalid import ID", resp.Diagnostics.Errors()[0].Summary())
		})
	}
}

// sortOrderByServer holds one space's order of the kind's collection.
// intercept runs before each PUT and can refuse it with a message, or change
// the held order. Any other request answers the version document, which is all
// SetOctopus needs.
func sortOrderByServer(t *testing.T, kind schemas.SortOrderKind, held *[]string, intercept func(write int) string) *httptest.Server {
	writes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/"+kind.Collection+"/all"):
			items := make([]map[string]any, 0, len(*held))
			for i, id := range *held {
				items = append(items, map[string]any{"Id": id, "Name": id, "SortOrder": i})
			}
			_ = json.NewEncoder(w).Encode(items)
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/"+kind.Collection+"/sortorder"):
			writes++
			var order []string
			_ = json.NewDecoder(r.Body).Decode(&order)
			if refusal := intercept(writes); refusal != "" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"ErrorMessage": "There was a problem with your request.",
					"Errors":       []string{refusal},
				})
				return
			}
			*held = order
			w.WriteHeader(http.StatusNoContent)
		default:
			_, _ = w.Write([]byte(`{"Version":"2099.1.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],"Links":{"Self":"/api","Spaces":"/api/spaces{/id}"}}`))
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func sortOrderByResource(t *testing.T, server *httptest.Server, kind schemas.SortOrderKind) *sortOrderResource {
	t.Helper()
	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(t.Context()).Errors())
	return &sortOrderResource{Config: config, kind: kind}
}

const sortOrderRaceRefusal = "The sort order for one or more environments was not specified; an item may have been added recently by another user. Please try again."

// An item created between the read and the write makes Octopus refuse the
// body. The provider reads the collection again and retries, so the order
// still converges.
func TestSortOrderWriteOrderRetriesTheRaceRefusal(t *testing.T) {
	t.Run("item created mid-flight", func(t *testing.T) {
		held := []string{"Environments-1", "Environments-2"}
		writes := 0
		server := sortOrderByServer(t, schemas.EnvironmentSortOrderKind, &held, func(write int) string {
			writes = write
			if write > 1 {
				return ""
			}
			// Another client adds an item after the provider's read.
			held = append(held, "Environments-3")
			return sortOrderRaceRefusal
		})

		order, unknown, err := sortOrderByResource(t, server, schemas.EnvironmentSortOrderKind).writeOrder("Spaces-1", []string{"environments-2"})
		require.NoError(t, err)
		require.Empty(t, unknown)
		require.Equal(t, []string{"Environments-2", "Environments-1", "Environments-3"}, order)
		require.Equal(t, []string{"Environments-2", "Environments-1", "Environments-3"}, held)
		require.Equal(t, 2, writes, "the refusal should be retried once with a fresh read")
	})

	t.Run("gives up after the attempt limit", func(t *testing.T) {
		held := []string{"Environments-1"}
		writes := 0
		server := sortOrderByServer(t, schemas.EnvironmentSortOrderKind, &held, func(write int) string {
			writes = write
			return sortOrderRaceRefusal
		})

		_, _, err := sortOrderByResource(t, server, schemas.EnvironmentSortOrderKind).writeOrder("Spaces-1", []string{"Environments-1"})
		require.ErrorContains(t, err, "was not specified")
		require.Equal(t, sortOrderRaceAttempts, writes)
	})

	t.Run("another refusal is not retried", func(t *testing.T) {
		held := []string{"Environments-1"}
		writes := 0
		server := sortOrderByServer(t, schemas.EnvironmentSortOrderKind, &held, func(write int) string {
			writes = write
			return "You do not have permission to perform this action."
		})

		_, _, err := sortOrderByResource(t, server, schemas.EnvironmentSortOrderKind).writeOrder("Spaces-1", []string{"Environments-1"})
		require.ErrorContains(t, err, "permission")
		require.Equal(t, 1, writes)
	})

	t.Run("an unknown ID is refused before any write", func(t *testing.T) {
		held := []string{"Environments-1"}
		writes := 0
		server := sortOrderByServer(t, schemas.EnvironmentSortOrderKind, &held, func(write int) string {
			writes = write
			return ""
		})

		order, unknown, err := sortOrderByResource(t, server, schemas.EnvironmentSortOrderKind).writeOrder("Spaces-1", []string{"Environments-999999"})
		require.NoError(t, err)
		require.Equal(t, []string{"Environments-999999"}, unknown)
		require.Equal(t, []string{"Environments-1"}, order, "the order it would have written, which the caller must not")
		require.Equal(t, 0, writes)
	})
}
