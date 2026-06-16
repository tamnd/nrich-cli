package nrich

import (
	"testing"
)

// These tests are offline: they exercise the URI driver's pure string functions.
// Client HTTP behaviour is covered in nrich_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "nrich" {
		t.Errorf("Scheme = %q, want nrich", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "nrich" {
		t.Errorf("Identity.Binary = %q, want nrich", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		in, typ, id string
	}{
		{"agile-algebra", "problem", "agile-algebra"},
		{"64942", "problem", "64942"},
		{"https://nrich.maths.org/problems/agile-algebra", "problem", "agile-algebra"},
		{"problems/triangular-algebra", "problem", "triangular-algebra"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestLocate(t *testing.T) {
	cases := []struct {
		uriType, id, want string
	}{
		{"problem", "agile-algebra", "https://nrich.maths.org/problems/agile-algebra"},
		{"problem", "64942", "https://nrich.maths.org/node/64942"},
	}
	for _, tc := range cases {
		got, err := Domain{}.Locate(tc.uriType, tc.id)
		if err != nil || got != tc.want {
			t.Errorf("Locate(%q, %q) = (%q, %v), want (%q, nil)", tc.uriType, tc.id, got, err, tc.want)
		}
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("expected error for empty input")
	}
}
