package service

import (
	"reflect"
	"testing"
)

func TestUninstallCommands(t *testing.T) {
	cases := []struct {
		name       string
		specs      []string
		keepConfig bool
		local      bool
		want       [][]string
	}{
		{
			name:  "global removes config and prunes unused install",
			specs: []string{"ripgrep"},
			want:  [][]string{{"unuse", "-g", "ripgrep"}, {"prune", "--yes", "ripgrep"}},
		},
		{
			name:  "local edits project config",
			specs: []string{"ripgrep"},
			local: true,
			want:  [][]string{{"unuse", "ripgrep"}, {"prune", "--yes", "ripgrep"}},
		},
		{
			name:       "keep config only uninstalls",
			specs:      []string{"ripgrep"},
			keepConfig: true,
			want:       [][]string{{"uninstall", "ripgrep"}},
		},
	}
	for _, c := range cases {
		if got := UninstallCommands(c.specs, c.keepConfig, c.local); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
