package versions

import (
	"sort"
	"testing"
)

func TestCompareSort(t *testing.T) {
	v := []string{"1.20.4", "26.1.2", "1.21.11", "1.21.4", "26.4", "1.9"}
	sort.Slice(v, func(i, j int) bool { return Compare(v[i], v[j]) > 0 })
	want := []string{"26.4", "26.1.2", "1.21.11", "1.21.4", "1.20.4", "1.9"}
	for i := range want {
		if v[i] != want[i] {
			t.Fatalf("got %v", v)
		}
	}
}
