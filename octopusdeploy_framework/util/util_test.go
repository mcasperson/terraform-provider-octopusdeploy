package util

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Issue #255: a repeated value hid one that was missing.
func TestStringSlicesEqual(t *testing.T) {
	for _, test := range []struct {
		a, b []string
		want bool
	}{
		{nil, []string{}, true},
		{[]string{"a", "b"}, []string{"b", "a"}, true},
		{[]string{"a", "a", "b"}, []string{"a", "b", "a"}, true},
		{[]string{"a", "a", "b"}, []string{"a", "b", "b"}, false},
		{[]string{"a", "b"}, []string{"a", "a"}, false},
		{[]string{"a", "a"}, []string{"a", "b"}, false},
		{[]string{"a"}, []string{"a", "a"}, false},
	} {
		require.Equal(t, test.want, StringSlicesEqual(test.a, test.b), "%v %v", test.a, test.b)
		require.Equal(t, test.want, StringSlicesEqual(test.b, test.a), "%v %v", test.b, test.a)
	}
}

func TestSplitCompositeId(t *testing.T) {
	parts, err := SplitCompositeId(BuildCompositeId("Spaces-1", "Tenants-1"), "SpaceID", "TenantID")
	require.NoError(t, err)
	require.Equal(t, []string{"Spaces-1", "Tenants-1"}, parts)

	for _, id := range []string{"", ":", "Spaces-1", "Spaces-1:", ":Tenants-1", "Spaces-1: ", "Spaces-1:Tenants-1:", "Spaces-1:Tenants-1:Projects-1"} {
		_, err := SplitCompositeId(id, "SpaceID", "TenantID")
		require.ErrorContains(t, err, "expected SpaceID:TenantID", id)
	}
}
