package util

import "testing"

func TestSameMembers(t *testing.T) {
	for _, test := range []struct {
		a, b []string
		want bool
	}{
		{nil, []string{}, true},
		{[]string{"a", "b"}, []string{"b", "a"}, true},
		{[]string{"a", "a", "b"}, []string{"b", "a"}, true},
		{[]string{"a"}, []string{"a", "b"}, false},
		{[]string{"a", "b"}, []string{"a"}, false},
		{[]string{"a"}, []string{"A"}, false},
		{nil, []string{"a"}, false},
	} {
		if got := SameMembers(test.a, test.b); got != test.want {
			t.Errorf("SameMembers(%v, %v) = %v, want %v", test.a, test.b, got, test.want)
		}
	}
}
