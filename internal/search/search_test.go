package search

import (
	"testing"

	"github.com/BBDXF/oh-my-mise/internal/source"
)

func TestEnrichKeepsMiseDescription(t *testing.T) {
	r := Row{Source: "mise", Name: "x", Desc: "from mise"}
	enrich(&r, nil, nil) // no indexes: unchanged
	if r.Version != "" || r.Desc != "from mise" {
		t.Fatalf("%+v", r)
	}
	_ = source.Package{}
}

func TestMatchesTokens(t *testing.T) {
	if !matchesTokens("fonts-firacode monospaced font", []string{"fira", "code"}) {
		t.Fatal("expected all tokens to match")
	}
	if matchesTokens("fonts-firacode", []string{"fira", "code", "missing"}) {
		t.Fatal("missing token matched")
	}
	if matchesTokens("anything", nil) {
		t.Fatal("empty token list must not match")
	}
}
