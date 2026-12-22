package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pihme/git-warden/internal/testutil"
)

// #85: repo or global git config that changes "git log" output must not
// hide commits from gitleaks or shorten the commit IDs it reports.
func TestScannerPinsGitLogConfig(t *testing.T) {
	needGitleaks(t)
	for _, where := range []string{"repo", "global"} {
		t.Run(where, func(t *testing.T) {
			f := newReqFixture(t, "")
			settings := [][2]string{{"format.pretty", "oneline"}, {"log.abbrevCommit", "true"},
				{"log.showSignature", "true"}, {"color.ui", "always"}, {"log.decorate", "full"}, {"diff.noprefix", "true"}}
			if where == "repo" {
				for _, s := range settings {
					f.repo.Git("config", s[0], s[1])
				}
			} else {
				var b strings.Builder
				b.WriteString("[format]\n\tpretty = oneline\n[log]\n\tabbrevCommit = true\n\tshowSignature = true\n\tdecorate = full\n[color]\n\tui = always\n[diff]\n\tnoprefix = true\n")
				g := filepath.Join(t.TempDir(), "gitconfig")
				if err := os.WriteFile(g, []byte(b.String()), 0o644); err != nil {
					t.Fatal(err)
				}
				t.Setenv("GIT_CONFIG_GLOBAL", g)
			}
			base := f.repo.Commit("base", nil)
			f.repo.Git("checkout", "--quiet", "-b", "feature")
			leak := f.repo.Commit("leak", map[string]string{"cfg.ini": "aws_access_key_id = " + testutil.FakeAWSKey() + "\n"})
			fs := f.scan(map[string]string{main: base}, push(main, base), push("refs/heads/feature", leak))
			s := expect(t, fs, "CONTENT-SECRET", "cfg.ini")
			if s.Commit != leak || s.Ref != "refs/heads/feature" || s.Line != 1 {
				t.Fatalf("finding %+v, want full commit %s on refs/heads/feature", s, leak)
			}
			rule := strings.TrimSuffix(strings.TrimPrefix(s.Message, "secret scanner hit ("), ")")
			testutil.WriteFiles(t, f.cfg.RepoDir(), map[string]string{"gitleaksignore": fmt.Sprintf("%s:%s:%s:%d\n", leak, s.Path, rule, s.Line)})
			expectNone(t, f.scan(map[string]string{main: base}, push(main, base), push("refs/heads/feature", leak)), "CONTENT-SECRET")
		})
	}
}

func TestPinGitLogConfigKeepsExistingEntries(t *testing.T) {
	env := pinGitLogConfig([]string{"A=1", "GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=credential.helper", "GIT_CONFIG_VALUE_0=", "GIT_CONFIG_KEY_1=credential.helper", "GIT_CONFIG_VALUE_1=x"})
	got := map[string]string{}
	counts := 0
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
		if k == "GIT_CONFIG_COUNT" {
			counts++
		}
	}
	if counts != 1 || got["GIT_CONFIG_COUNT"] != fmt.Sprint(2+len(gitLogConfig)) {
		t.Fatalf("count %q (%d entries)", got["GIT_CONFIG_COUNT"], counts)
	}
	if got["GIT_CONFIG_VALUE_1"] != "x" || got["GIT_CONFIG_KEY_2"] != "format.pretty" || got["GIT_CONFIG_VALUE_2"] != "medium" || got["A"] != "1" {
		t.Fatalf("env %v", env)
	}
	if env := pinGitLogConfig([]string{"B=2"}); env[len(env)-1] != fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(gitLogConfig)) {
		t.Fatalf("env %v", env)
	}
}

// #85: content read but 0 commits recognised fails closed; a push of only
// empty commits ("scanned ~0 bytes") does not.
func TestScannerZeroCommitsWithContentFailsClosed(t *testing.T) {
	cases := map[string]bool{
		"1:00PM INF 0 commits scanned.\n1:00PM INF scanned ~2 bytes (2 bytes) in 1ms\n": true,
		"1:00PM INF 0 commits scanned.\n1:00PM INF scanned ~0 bytes (0) in 1ms\n":       false,
		"1:00PM INF 3 commits scanned.\n1:00PM INF scanned ~2 bytes (2 bytes) in 1ms\n": false,
	}
	for out, bad := range cases {
		m := commitsScanned.FindStringSubmatch(out)
		got := m != nil && m[1] == "0" && !zeroBytes.MatchString(out)
		if got != bad {
			t.Errorf("%q: fail=%v, want %v", out, got, bad)
		}
	}
	for oid, ok := range map[string]bool{"": false, "4d13a3b": false, strings.Repeat("a", 40): true, strings.Repeat("b", 64): true} {
		if fullOID.MatchString(oid) != ok {
			t.Errorf("fullOID(%q) != %v", oid, ok)
		}
	}
}
