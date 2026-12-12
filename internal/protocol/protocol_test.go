package protocol

import "testing"

func TestJavaMajorFor(t *testing.T) {
	cases := map[string]int{
		"26.4":     25,
		"26.1.2":   25,
		"1.21.11":  21,
		"1.20.5":   21,
		"1.20.4":   17,
		"1.18.2":   17,
		"1.17":     17,
		"1.16.5":   8,
		"1.21-rc1": 21,
		"garbage":  21,
	}
	for v, want := range cases {
		if got := JavaMajorFor(v); got != want {
			t.Errorf("JavaMajorFor(%q) = %d, attendu %d", v, got, want)
		}
	}
	if got := JavaImageFor("1.21.4"); got != "docker.io/library/eclipse-temurin:21-jre" {
		t.Errorf("JavaImageFor = %q", got)
	}
}
