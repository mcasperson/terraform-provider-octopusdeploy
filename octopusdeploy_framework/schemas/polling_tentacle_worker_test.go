package schemas

// Registered here rather than in the testableSchemas literal in schema_test.go, so this schema is covered by
// TestResourceSchemaDefinitionIsUsingCorrectTypes / TestDatasourceSchemaDefinitionIsUsingCorrectTypes without
// editing a list other changes also touch.
func init() {
	testableSchemas = append(testableSchemas, PollingTentacleWorkerSchema{})
}
