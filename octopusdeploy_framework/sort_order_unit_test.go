package octopusdeploy_framework

import (
	"slices"
	"testing"
)

func TestMergeSortOrderPutsConfiguredFirstAndKeepsTheRestInOrder(t *testing.T) {
	order, unknown := mergeSortOrder(
		[]string{"Environments-3", "Environments-1"},
		[]string{"Environments-1", "Environments-2", "Environments-3", "Environments-4"},
	)

	if want := []string{"Environments-3", "Environments-1", "Environments-2", "Environments-4"}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	if len(unknown) != 0 {
		t.Fatalf("unknown = %v, want none", unknown)
	}
}

func TestMergeSortOrderReportsUnknownIDs(t *testing.T) {
	order, unknown := mergeSortOrder(
		[]string{"Environments-9", "Environments-2"},
		[]string{"Environments-1", "Environments-2"},
	)

	if want := []string{"Environments-9"}; !slices.Equal(unknown, want) {
		t.Fatalf("unknown = %v, want %v", unknown, want)
	}
	if want := []string{"Environments-2", "Environments-1"}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

// Octopus compares IDs without regard to case, and the body must name every
// item exactly once, in the server's spelling.
func TestMergeSortOrderIgnoresCaseAndSendsTheServerSpelling(t *testing.T) {
	order, unknown := mergeSortOrder(
		[]string{"tagsets-2", "TagSets-2"},
		[]string{"TagSets-1", "TagSets-2"},
	)

	if len(unknown) != 0 {
		t.Fatalf("unknown = %v, want none", unknown)
	}
	if want := []string{"TagSets-2", "TagSets-1"}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestLeadingSortOrder(t *testing.T) {
	current := []string{"a", "b", "c"}

	cases := map[string]struct {
		n    int
		want []string
	}{
		"import takes everything":        {n: 0, want: []string{"a", "b", "c"}},
		"configured prefix":              {n: 2, want: []string{"a", "b"}},
		"more configured than exist":     {n: 5, want: []string{"a", "b", "c"}},
		"exactly as many as are present": {n: 3, want: []string{"a", "b", "c"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := leadingSortOrder(current, c.n); !slices.Equal(got, c.want) {
				t.Fatalf("leadingSortOrder(%d) = %v, want %v", c.n, got, c.want)
			}
		})
	}
}

func TestWithConfiguredSpellingKeepsTheConfiguredCase(t *testing.T) {
	got := withConfiguredSpelling([]string{"WorkerPools-1", "WorkerPools-2"}, []string{"workerpools-1"})
	if want := []string{"workerpools-1", "WorkerPools-2"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
