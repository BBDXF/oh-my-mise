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
