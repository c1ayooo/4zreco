package envcompat

import "testing"

func TestGetPrefersCurrentName(t *testing.T) {
	t.Setenv(Name("X"), "new")
	t.Setenv(legacyPrefix+"X", "old")
	if got := Get("X"); got != "new" {
		t.Fatalf("Get = %q, want the current variable to win", got)
	}
	if _, from := GetNamed("X"); from != Name("X") {
		t.Fatalf("GetNamed from = %q, want %q", from, Name("X"))
	}
}

func TestGetFallsBackToLegacyName(t *testing.T) {
	t.Setenv(legacyPrefix+"X", "old")
	if got := Get("X"); got != "old" {
		t.Fatalf("Get = %q, want the legacy variable", got)
	}
	if _, from := GetNamed("X"); from != legacyPrefix+"X" {
		t.Fatalf("GetNamed from = %q, want the legacy name", from)
	}
}

func TestEmptyCurrentVariableIsAnExplicitOverride(t *testing.T) {
	t.Setenv(Name("X"), "")
	t.Setenv(legacyPrefix+"X", "old")
	if got := Get("X"); got != "" {
		t.Fatalf("Get = %q, want the explicit empty value to stand", got)
	}
}

func TestUnsetEverywhere(t *testing.T) {
	// A suffix no environment defines, so neither name can be set.
	const probe = "ENVCOMPACT_PROBE"
	if got, from := GetNamed(probe); got != "" || from != "" {
		t.Fatalf("GetNamed = %q, %q; want both empty", got, from)
	}
	if got := Get(probe); got != "" {
		t.Fatalf("Get = %q, want empty", got)
	}
}
