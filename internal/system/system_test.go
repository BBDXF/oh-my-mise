package system

import (
	"strings"
	"testing"
)

func TestParsers(t *testing.T) {
	apt := parseApt("ripgrep - Recursively searches directories for a regex pattern\nripgrep-all - wrapper\n")
	if len(apt) != 2 || apt[0].Name != "ripgrep" || apt[0].Desc == "" {
		t.Errorf("apt: %+v", apt)
	}
	dnf := parseDnf("========== Name Matched: ripgrep ==========\nripgrep.x86_64 : Line oriented search tool\nripgrep-bash-completion.noarch : completion\n")
	if len(dnf) != 2 || dnf[0].Name != "ripgrep" || dnf[1].Name != "ripgrep-bash-completion" {
		t.Errorf("dnf: %+v", dnf)
	}
	pac := parsePacman("extra/ripgrep 14.1.1-1 [installed]\n    A search tool that combines grep\nextra/ripgrep-all 0.10-1\n    wrapper\n")
	if len(pac) != 2 || pac[0].Name != "ripgrep" || pac[0].Version != "14.1.1-1" || pac[0].Desc != "A search tool that combines grep" {
		t.Errorf("pacman: %+v", pac)
	}
	zyp := parseZypper("S | Name | Summary | Type\n--+------+---------+-----\n  | ripgrep | Fast grep | package\n")
	if len(zyp) != 1 || zyp[0].Name != "ripgrep" {
		t.Errorf("zypper: %+v", zyp)
	}
	apk := parseApk("ripgrep-14.1.0-r0 - A search tool\nripgrep-doc-14.1.0-r0 - docs\n")
	if len(apk) != 2 || apk[0].Name != "ripgrep" || apk[0].Version != "14.1.0-r0" || apk[1].Name != "ripgrep-doc" {
		t.Errorf("apk: %+v", apk)
	}
	wg := parseWinget("Name      Id                      Version Source\n---------------------------------------------\nRipgrep   BurntSushi.ripgrep.MSVC  14.1.1  winget\n")
	if len(wg) != 1 || wg[0].Name != "BurntSushi.ripgrep.MSVC" || wg[0].Version != "14.1.1" {
		t.Errorf("winget: %+v", wg)
	}
}

func TestRankExact(t *testing.T) {
	p := rank([]Package{{Name: "ripgrep-all"}, {Name: "x-ripgrep"}, {Name: "ripgrep"}}, "ripgrep")
	if p[0].Name != "ripgrep" || p[1].Name != "ripgrep-all" {
		t.Errorf("rank: %+v", p)
	}
	if len(Exact(p, "RipGrep")) != 1 {
		t.Error("exact")
	}
}

func TestAptMultiWordSearchArgs(t *testing.T) {
	apt := All()[0]
	if got := strings.Join(apt.search("fonts"), " "); got != "apt-cache search --names-only fonts" {
		t.Errorf("single word: %q", got)
	}
	if got := strings.Join(apt.search("noto sans"), " "); got != "apt-cache search noto sans" {
		t.Errorf("multi word: %q", got)
	}
}

func TestRankMultiWord(t *testing.T) {
	p := rank([]Package{
		{Name: "fonts-cascadia-code", Desc: "monospaced font"},
		{Name: "fonts-firacode", Desc: "ligatures"},
		{Name: "ripgrep", Desc: "fast grep"},
		{Name: "some-font", Desc: "fira code support"},
	}, "fira code")
	if p[0].Name != "fonts-firacode" {
		t.Errorf("rank: %+v", p)
	}
	if p[1].Name != "some-font" {
		t.Errorf("description match should come before unmatched: %+v", p)
	}
}
