package octopusdeploy_framework

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// The collection endpoint applies the package ID and partial package ID filters
// itself but has no ids filter, and it answers with every version of a package,
// so the ids filter is applied by the provider and a whole package ID is a
// request for one record per version.
func TestAccDataSourceBuildInformationByFilter(t *testing.T) {
	t.Parallel()
	resourceID := testAccBuildInformationResourceID()
	firstRecord := "octopusdeploy_build_information." + resourceID + "_first"
	secondRecord := "octopusdeploy_build_information." + resourceID + "_second"

	name := func(suffix string) string {
		return fmt.Sprintf("data.octopusdeploy_build_information.%s_%s", resourceID, suffix)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// The whole package ID answers with one record per version of
			// that package, carrying the read-only attributes the resource
			// reports, including the links Octopus built itself.
			{
				Config: testAccBuildInformationVersionsConfig(resourceID) +
					testAccDataSourceBuildInformationByPackageConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceBuildInformationID(name("package")),
					resource.TestCheckResourceAttr(name("package"), "build_information.#", "2"),
					testAccCheckDataSourceBuildInformationMatchesResource(name("package"), firstRecord),
					testAccCheckDataSourceBuildInformationMatchesResource(name("package"), secondRecord),
					testAccCheckDataSourceBuildInformationRecord(name("package"), resourceID, "1.0.0",
						map[string]string{
							"branch":            "main",
							"build_environment": "TeamCity",
							"vcs_type":          "Git",
							"commits.#":         "1",
							"commits.0.id":      "b7d2f10",
						},
						[]string{"created", "vcs_commit_url", "commits.0.link_url"},
					),
					// A record created without commits answers with an
					// empty list rather than nothing at all.
					testAccCheckDataSourceBuildInformationRecord(name("package"), resourceID, "1.1.0",
						map[string]string{"commits.#": "0"},
						[]string{"created"},
					),
				),
			},
			// Octopus compares package IDs without regard to case, so the
			// same package in the other case answers with the same records,
			// while a package ID that is only part of one answers with
			// nothing. A partial package ID matches both packages, which is
			// what separates it from the whole package ID.
			{
				Config: testAccBuildInformationVersionsConfig(resourceID) +
					testAccDataSourceBuildInformationByUpperPackageConfig(resourceID) +
					testAccDataSourceBuildInformationByPartialNameConfig(resourceID) +
					testAccDataSourceBuildInformationMissingPackageConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name("upper"), "build_information.#", "2"),
					resource.TestCheckResourceAttr(name("partial"), "build_information.#", "3"),
					resource.TestCheckResourceAttr(name("empty"), "build_information.#", "0"),
				),
			},
			// Records can be read by ID as well, which is the filter the
			// Octopus endpoint does not offer.
			{
				Config: testAccBuildInformationVersionsConfig(resourceID) +
					testAccDataSourceBuildInformationByIDConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDataSourceBuildInformationID(name("id")),
					resource.TestCheckResourceAttr(name("id"), "build_information.#", "1"),
					testAccCheckDataSourceBuildInformationMatchesResource(name("id"), secondRecord),
				),
			},
		},
	})
}

// A filtered read pages the records the filters left, so skip and take count
// against the filtered answer rather than against the whole collection.
func TestAccDataSourceBuildInformationPaging(t *testing.T) {
	t.Parallel()
	resourceID := testAccBuildInformationResourceID()

	name := func(suffix string) string {
		return fmt.Sprintf("data.octopusdeploy_build_information.%s_%s", resourceID, suffix)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccBuildInformationVersionsConfig(resourceID) + testAccDataSourceBuildInformationPagedConfig(resourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name("take"), "build_information.#", "1"),
					resource.TestCheckResourceAttr(name("skip"), "build_information.#", "1"),
					resource.TestCheckResourceAttr(name("all"), "build_information.#", "2"),
				),
			},
		},
	})
}

func TestFilterBuildInformations(t *testing.T) {
	records := []*buildInformation{
		{ID: "BuildInformation-1", PackageID: "Acme.Checkout", Version: "1.0.0"},
		{ID: "BuildInformation-2", PackageID: "acme.checkout", Version: "1.1.0"},
		{ID: "BuildInformation-3", PackageID: "Acme.Payments", Version: "1.0.0"},
	}

	require.Len(t, filterBuildInformations(records, nil, "", ""), 3)

	// The whole package ID ignores case, because Octopus matches package IDs
	// that way, so both spellings of one package answer.
	require.Len(t, filterBuildInformations(records, nil, "Acme.Checkout", ""), 2)

	// A package ID that is only part of a package ID matches nothing, which is
	// what separates it from the partial package ID.
	require.Empty(t, filterBuildInformations(records, nil, "Acme", ""))

	partial := filterBuildInformations(records, nil, "", "payments")
	require.Len(t, partial, 1)
	require.Equal(t, "BuildInformation-3", partial[0].ID)

	byID := filterBuildInformations(records, []string{"BuildInformation-2"}, "", "")
	require.Len(t, byID, 1)
	require.Equal(t, "1.1.0", byID[0].Version)

	require.Empty(t, filterBuildInformations(records, []string{"BuildInformation-9"}, "", ""))
}

func TestPageBuildInformations(t *testing.T) {
	records := []*buildInformation{
		{ID: "BuildInformation-1"},
		{ID: "BuildInformation-2"},
		{ID: "BuildInformation-3"},
	}

	require.Len(t, pageBuildInformations(records, 0, 0), 3)
	require.Len(t, pageBuildInformations(records, 1, 0), 2)
	require.Len(t, pageBuildInformations(records, 0, 2), 2)
	require.Len(t, pageBuildInformations(records, 2, 2), 1)
	require.Empty(t, pageBuildInformations(records, 5, 2))
}

func testAccCheckDataSourceBuildInformationID(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no data source ID is set")
		}

		return nil
	}
}

// testAccCheckDataSourceBuildInformationMatchesResource checks that the data
// source answered with the record a resource created, carrying the same package,
// version and space, which is how the elements of the list are matched without
// depending on the order Octopus returns them in.
func testAccCheckDataSourceBuildInformationMatchesResource(dataSourceName string, resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		record, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}

		element, err := findDataSourceBuildInformationElement(s, dataSourceName, record.Primary.ID)
		if err != nil {
			return err
		}

		for _, attribute := range []string{"package_id", "version", "space_id"} {
			if element[attribute] != record.Primary.Attributes[attribute] {
				return fmt.Errorf("%s %s is %q, while %s has %q", resourceName, attribute, element[attribute], dataSourceName, record.Primary.Attributes[attribute])
			}
		}

		return nil
	}
}

// testAccCheckDataSourceBuildInformationRecord checks the properties of the
// record of a package and version, which is how a record is found without
// depending on the order Octopus returns a collection in.
func testAccCheckDataSourceBuildInformationRecord(dataSourceName string, packageID string, version string, expected map[string]string, set []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[dataSourceName]
		if !ok {
			return fmt.Errorf("not found: %s", dataSourceName)
		}

		for index := 0; index < len(rs.Primary.Attributes); index++ {
			prefix := fmt.Sprintf("build_information.%d.", index)

			if rs.Primary.Attributes[prefix+"package_id"] != packageID || rs.Primary.Attributes[prefix+"version"] != version {
				continue
			}

			for attribute, expectedValue := range expected {
				if rs.Primary.Attributes[prefix+attribute] != expectedValue {
					return fmt.Errorf("%s%s is %q, expected %q", dataSourceName, prefix+attribute, rs.Primary.Attributes[prefix+attribute], expectedValue)
				}
			}

			for _, attribute := range set {
				if rs.Primary.Attributes[prefix+attribute] == "" {
					return fmt.Errorf("%s%s is not set", dataSourceName, prefix+attribute)
				}
			}

			return nil
		}

		return fmt.Errorf("%s answered with no record of %s version %s", dataSourceName, packageID, version)
	}
}

// findDataSourceBuildInformationElement returns the attributes of the element of
// a data source list that carries an ID, so a record created by a resource can
// be found among the records the data source read.
func findDataSourceBuildInformationElement(s *terraform.State, dataSourceName string, id string) (map[string]string, error) {
	rs, ok := s.RootModule().Resources[dataSourceName]
	if !ok {
		return nil, fmt.Errorf("not found: %s", dataSourceName)
	}

	for index := 0; index < len(rs.Primary.Attributes); index++ {
		prefix := fmt.Sprintf("build_information.%d.", index)

		if rs.Primary.Attributes[prefix+"id"] == id {
			return flattenAttributesFromPrefix(rs.Primary.Attributes, prefix), nil
		}
	}

	return nil, fmt.Errorf("%s answered with no record with the ID %s", dataSourceName, id)
}

// flattenAttributesFromPrefix collects the attributes of one element of a list,
// with the prefix removed so they can be compared with a resource's attributes.
func flattenAttributesFromPrefix(attributes map[string]string, prefix string) map[string]string {
	collected := map[string]string{}

	for key, value := range attributes {
		if strings.HasPrefix(key, prefix) {
			collected[strings.TrimPrefix(key, prefix)] = value
		}
	}

	return collected
}

// Each configuration reads the package ID from a resource rather than writing it
// out, which is what orders the read after the records exist: a data source that
// named the package itself would be read before anything had been created.
func testAccDataSourceBuildInformationByPackageConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_build_information" "%[1]s_package" {
  package_id = octopusdeploy_build_information.%[1]s_first.package_id
}
`, resourceID)
}

// A package ID no record carries answers with nothing at all.
func testAccDataSourceBuildInformationMissingPackageConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_build_information" "%[1]s_empty" {
  package_id = "${octopusdeploy_build_information.%[1]s_first.package_id}-missing"
}
`, resourceID)
}

// The same package ID in the other case answers with the same records, because
// Octopus compares package IDs without regard to case.
func testAccDataSourceBuildInformationByUpperPackageConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_build_information" "%[1]s_upper" {
  package_id = upper(octopusdeploy_build_information.%[1]s_first.package_id)
}
`, resourceID)
}

func testAccDataSourceBuildInformationByPartialNameConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_build_information" "%[1]s_partial" {
  partial_name = octopusdeploy_build_information.%[1]s_first.package_id
}
`, resourceID)
}

// The ids filter reads one record by the identifier Octopus gave it, which is
// only known once the resource that created it exists.
func testAccDataSourceBuildInformationByIDConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_build_information" "%[1]s_id" {
  ids = [octopusdeploy_build_information.%[1]s_second.id]
}
`, resourceID)
}

func testAccDataSourceBuildInformationPagedConfig(resourceID string) string {
	return fmt.Sprintf(`
data "octopusdeploy_build_information" "%[1]s_take" {
  package_id = octopusdeploy_build_information.%[1]s_first.package_id
  take       = 1
}

data "octopusdeploy_build_information" "%[1]s_skip" {
  package_id = octopusdeploy_build_information.%[1]s_first.package_id
  skip       = 1
}

data "octopusdeploy_build_information" "%[1]s_all" {
  package_id = octopusdeploy_build_information.%[1]s_first.package_id
}
`, resourceID)
}
