// Package system searches the OS's native package manager (apt, dnf, pacman, zypper, apk, winget)
// for discovery only. Installing system packages usually needs root, so omm never runs the install;
// it prints the exact command instead.
package system

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type Package struct {
	Manager string
	Name    string
	Version string // when the manager's search output includes it (pacman, apk, winget)
	Desc    string
}

type Manager struct {
	Name    string
	Bin     string
	search  func(q string) []string // command argv
	parse   func(out string) []Package
	install func(name string) string // human-readable install command
}

// All known managers in detection priority order.
func All() []Manager {
	return []Manager{
		{"apt", "apt-cache", func(q string) []string {
			fields := strings.Fields(q)
			if len(fields) > 1 {
				// `--names-only` takes a single name pattern; multi-word queries search names and descriptions.
				return append([]string{"apt-cache", "search"}, fields...)
			}
			return []string{"apt-cache", "search", "--names-only", q}
		}, parseApt,
			func(n string) string { return "sudo apt install " + n }},
		{"dnf", "dnf", func(q string) []string { return []string{"dnf", "-q", "search", q} }, parseDnf,
			func(n string) string { return "sudo dnf install " + n }},
		{"pacman", "pacman", func(q string) []string { return []string{"pacman", "-Ss", q} }, parsePacman,
			func(n string) string { return "sudo pacman -S " + n }},
		{"zypper", "zypper", func(q string) []string { return []string{"zypper", "--non-interactive", "search", q} }, parseZypper,
			func(n string) string { return "sudo zypper install " + n }},
		{"apk", "apk", func(q string) []string { return []string{"apk", "search", "-v", q} }, parseApk,
			func(n string) string { return "sudo apk add " + n }},
		{"winget", "winget", func(q string) []string { return []string{"winget", "search", q, "--accept-source-agreements"} }, parseWinget,
			func(n string) string { return "winget install --id " + n }},
	}
}

// Detect returns the managers present on PATH. If want is non-empty, only those (in that order).
func Detect(want []string) []Manager {
	var out []Manager
	all := All()
	pick := func(m Manager) {
		if _, err := exec.LookPath(m.Bin); err == nil {
			out = append(out, m)
		}
	}
	if len(want) == 0 {
		for _, m := range all {
			pick(m)
		}
		return out
	}
	for _, w := range want {
		for _, m := range all {
			if m.Name == w {
				pick(m)
			}
		}
	}
	return out
}

func (m Manager) InstallCommand(name string) string { return m.install(name) }

// Search runs the manager's search command (read-only, 15s cap).
func (m Manager) Search(ctx context.Context, q string, limit int) ([]Package, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	argv := m.search(q)
	out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).Output()
	if err != nil && len(out) == 0 {
		return nil, err
	}
	pk := m.parse(string(out))
	for i := range pk {
		pk[i].Manager = m.Name
	}
	pk = rank(pk, q)
	if limit > 0 && len(pk) > limit {
		pk = pk[:limit]
	}
	return pk, nil
}

// rank: exact name, prefix, then names containing all query tokens, then description matches (stable).
func rank(p []Package, q string) []Package {
	q = strings.ToLower(strings.TrimSpace(q))
	tokens := strings.Fields(q)
	if len(tokens) == 0 {
		return p
	}
	var a, b, c, d []Package
	for _, x := range p {
		n := strings.ToLower(x.Name)
		hay := n + " " + strings.ToLower(x.Desc)
		switch {
		case n == q:
			a = append(a, x)
		case strings.HasPrefix(n, q):
			b = append(b, x)
		case matchAll(n, tokens), matchAll(hay, tokens):
			c = append(c, x)
		default:
			d = append(d, x)
		}
	}
	return append(append(append(a, b...), c...), d...)
}

func matchAll(text string, tokens []string) bool {
	for _, t := range tokens {
		if !strings.Contains(text, t) {
			return false
		}
	}
	return len(tokens) > 0
}

// Exact returns packages whose name equals q exactly (used to offer install hints).
func Exact(p []Package, q string) []Package {
	var out []Package
	for _, x := range p {
		if strings.EqualFold(x.Name, q) {
			out = append(out, x)
		}
	}
	return out
}

// ---- parsers (pure, unit-tested) ----

func parseApt(out string) []Package { // "name - description"
	var r []Package
	for _, l := range lines(out) {
		if n, d, ok := strings.Cut(l, " - "); ok {
			r = append(r, Package{Name: strings.TrimSpace(n), Desc: strings.TrimSpace(d)})
		}
	}
	return r
}

var archSuffix = regexp.MustCompile(`\.(x86_64|noarch|aarch64|i686|armv7hl|ppc64le|s390x)$`)

func parseDnf(out string) []Package { // "name.arch : summary"; skips "=== Name Matched ===" headers
	var r []Package
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "=") {
			continue
		}
		if n, d, ok := strings.Cut(l, " : "); ok {
			r = append(r, Package{Name: archSuffix.ReplaceAllString(strings.TrimSpace(n), ""), Desc: strings.TrimSpace(d)})
		}
	}
	return r
}

func parsePacman(out string) []Package { // "repo/name version [flags]" then "    description"
	var r []Package
	for _, l := range strings.Split(out, "\n") {
		if l == "" {
			continue
		}
		if l[0] == ' ' || l[0] == '\t' {
			if len(r) > 0 && r[len(r)-1].Desc == "" {
				r[len(r)-1].Desc = strings.TrimSpace(l)
			}
			continue
		}
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		name := f[0]
		if i := strings.Index(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		ver := ""
		if len(f) > 1 {
			ver = f[1]
		}
		r = append(r, Package{Name: name, Version: ver})
	}
	return r
}

func parseZypper(out string) []Package { // "S  | Name | Summary | Type"
	var r []Package
	for _, l := range lines(out) {
		cols := strings.Split(l, "|")
		if len(cols) < 3 {
			continue
		}
		n := strings.TrimSpace(cols[1])
		if n == "" || n == "Name" || strings.HasPrefix(n, "-") {
			continue
		}
		r = append(r, Package{Name: n, Desc: strings.TrimSpace(cols[2])})
	}
	return r
}

var apkVer = regexp.MustCompile(`-[0-9][^-]*(-r[0-9]+)?$`)

func parseApk(out string) []Package { // "name-1.2.3-r0 - description"
	var r []Package
	for _, l := range lines(out) {
		n, d, ok := strings.Cut(l, " - ")
		if !ok {
			n = l
		}
		n = strings.TrimSpace(n)
		name := apkVer.ReplaceAllString(n, "")
		r = append(r, Package{Name: name, Version: strings.TrimPrefix(strings.TrimPrefix(n, name), "-"), Desc: strings.TrimSpace(d)})
	}
	return r
}

var cols2 = regexp.MustCompile(`\s{2,}`)

func parseWinget(out string) []Package { // table: Name  Id  Version  Source, after a "----" rule; Id is the install key
	var r []Package
	seen := false
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "---") {
			seen = true
			continue
		}
		if !seen {
			continue
		}
		c := cols2.Split(l, -1)
		if len(c) >= 2 {
			ver := ""
			if len(c) >= 3 {
				ver = strings.TrimSpace(c[2])
			}
			r = append(r, Package{Name: strings.TrimSpace(c[1]), Version: ver, Desc: strings.TrimSpace(c[0])})
		}
	}
	return r
}

func lines(s string) []string {
	var r []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if t := strings.TrimSpace(l); t != "" {
			r = append(r, t)
		}
	}
	return r
}
