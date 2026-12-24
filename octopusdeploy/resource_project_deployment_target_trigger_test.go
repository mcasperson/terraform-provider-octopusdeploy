package octopusdeploy

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKeepOrderOfEqualSet(t *testing.T) {
	list := func(values ...interface{}) []interface{} { return values }

	for _, test := range []struct {
		name     string
		current  []interface{}
		actual   []string
		expected []string
	}{
		{"another order", list("b", "a"), []string{"a", "b"}, []string{"b", "a"}},
		{"repeated", list("a", "a"), []string{"a"}, []string{"a", "a"}},
		{"another case", list("Web", "web"), []string{"Web"}, []string{"Web", "web"}},
		{"added in Octopus", list("b"), []string{"a", "b"}, []string{"a", "b"}},
		{"removed in Octopus", list("b", "a"), []string{"a"}, []string{"a"}},
		{"replaced in Octopus", list("b", "a"), []string{"a", "c"}, []string{"a", "c"}},
		{"emptied in Octopus", list("a"), nil, nil},
		{"imported", list(), []string{"a", "b"}, []string{"a", "b"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.expected, keepOrderOfEqualSet(test.current, test.actual))
		})
	}
}
