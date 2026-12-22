package rules

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pihme/git-warden/internal/config"
	"github.com/pihme/git-warden/internal/gitx"
)

// Scanner runs gitleaks with configuration from the wall only.
type Scanner struct {
	Bin        string   // gitleaks binary
	ConfigFile string   // gitleaks.toml from the wall (or a generated one)
	IgnoreFile string   // gitleaksignore from the wall (or an empty file)
	RepoDir    string   // repository to scan
	Env        []string // environment for the scanner; nil inherits the process environment
	cleanup    []string
}

// NewScanner picks the scanner files for cfg's repo: the repo folder's
// gitleaks.toml / gitleaksignore, else the wall's, else a generated config
// that extends the gitleaks defaults and an empty ignore file.
func NewScanner(cfg *config.Config, repoDir string) (*Scanner, error) {
	s := &Scanner{Bin: cfg.Gitleaks, RepoDir: repoDir}
	if s.Bin == "" {
		s.Bin = "gitleaks"
	}
	pick := func(name string) string {
		for _, dir := range []string{cfg.RepoDir(), cfg.Dir} {
			if cfg.RepoName == "" && dir == cfg.RepoDir() {
				continue
			}
			p := filepath.Join(dir, name)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		return ""
	}
	s.ConfigFile = pick("gitleaks.toml")
	s.IgnoreFile = pick("gitleaksignore")
	if s.ConfigFile == "" {
		p, err := s.temp("gitleaks-*.toml", "[extend]\nuseDefault = true\n")
		if err != nil {
			return nil, err
		}
		s.ConfigFile = p
	}
	if s.IgnoreFile == "" {
		p, err := s.temp("gitleaksignore-*", "")
		if err != nil {
			return nil, err
		}
		s.IgnoreFile = p
	}
	return s, nil
}

func (s *Scanner) temp(pattern, content string) (string, error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	defer f.Close()
	s.cleanup = append(s.cleanup, f.Name())
	_, err = f.WriteString(content)
	return f.Name(), err
}

// Close removes generated files.
func (s *Scanner) Close() {
	for _, p := range s.cleanup {
		os.Remove(p)
	}
}

type leak struct {
	RuleID    string `json:"RuleID"`
	File      string `json:"File"`
	StartLine int    `json:"StartLine"`
	Commit    string `json:"Commit"`
}

const leakExit = 99

var (
	commitsScanned = regexp.MustCompile("\\b(\\d+) commits scanned")
	fullOID        = regexp.MustCompile("^([0-9a-f]{40}|[0-9a-f]{64})$")
	zeroBytes      = regexp.MustCompile("\\bscanned ~0 bytes\\b")
)

// gitLogConfig pins the git settings that change the "git log -p" output
// gitleaks parses, so repo, global or system config cannot hide commits or
// shorten their IDs (#85).
var gitLogConfig = [][2]string{
	{"format.pretty", "medium"},
	{"log.abbrevCommit", "false"},
	{"log.showSignature", "false"},
	{"log.decorate", "false"},
	{"color.ui", "false"},
	{"color.diff", "false"},
	{"diff.noprefix", "false"},
	{"diff.mnemonicPrefix", "false"},
	{"diff.relative", "false"},
}

// pinGitLogConfig returns env (nil: the process environment) with
// gitLogConfig appended as GIT_CONFIG_KEY_n/VALUE_n after the entries env
// already carries, so those are kept.
func pinGitLogConfig(env []string) []string {
	if env == nil {
		env = os.Environ()
	}
	out := make([]string, 0, len(env)+2*len(gitLogConfig)+1)
	n := 0
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "GIT_CONFIG_COUNT="); ok {
			n = 0
			if c, err := strconv.Atoi(v); err == nil && c > 0 {
				n = c
			}
			continue
		}
		out = append(out, kv)
	}
	for i, kv := range gitLogConfig {
		out = append(out, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", n+i, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", n+i, kv[1]))
	}
	return append(out, fmt.Sprintf("GIT_CONFIG_COUNT=%d", n+len(gitLogConfig)))
}

var gitleaksError = regexp.MustCompile(`(?m)^\S*\s*(ERR|FTL|FATAL|ERROR)\b`)

func (e *eval) secretRule(s *Scanner) error {
	r := e.cfg.Rule("CONTENT-SECRET")
	if !r.Enabled || len(e.d.Commits) == 0 {
		return nil
	}
	var include []string
	for _, rd := range e.d.Refs {
		if len(rd.Commits) > 0 {
			include = append(include, rd.NewCommit)
		}
	}
	logOpts := strings.Join(include, " ")
	if len(e.d.RemoteOIDs) > 0 {
		logOpts += " --not " + strings.Join(e.d.RemoteOIDs, " ")
	}
	report, err := os.CreateTemp("", "gitleaks-report-*.json")
	if err != nil {
		return err
	}
	report.Close()
	defer os.Remove(report.Name())

	// gitleaks always also loads <source>/.gitleaksignore next to
	// --gitleaks-ignore-path (REQ-PG-020). A file of that name in the scanned
	// directory must not exist (it is not a wall config path). Fail closed
	// rather than renaming it aside, which races under concurrent scans.
	if err := rejectDotGitleaksIgnore(s.RepoDir); err != nil {
		return err
	}

	ctx := e.ctx
	cmd := exec.CommandContext(ctx, s.Bin, "git", "--log-opts="+logOpts,
		"--config", s.ConfigFile, "--gitleaks-ignore-path", s.IgnoreFile,
		"--ignore-gitleaks-allow", "--no-banner", "--no-color", "--redact",
		"--log-level", "info", "-f", "json", "-r", report.Name(),
		"--exit-code", fmt.Sprint(leakExit), s.RepoDir)
	cmd.Dir = s.RepoDir
	cmd.Env = pinGitLogConfig(s.Env)
	// Its output is evaluated, so above 1 MiB per stream it fails closed
	// rather than being read cut short (REQ-PG-050).
	stdout, stderr, runErr := gitx.RunBounded(cmd, "secret scanner")
	if errors.Is(runErr, gitx.ErrOutputTooLarge) {
		return runErr
	}
	var out bytes.Buffer
	out.Write(stdout)
	out.Write(stderr)
	code := 0
	if runErr != nil {
		var ee *exec.ExitError
		if !errors.As(runErr, &ee) {
			return fmt.Errorf("secret scanner: %w", runErr)
		}
		code = ee.ExitCode()
	}
	if code != 0 && code != leakExit {
		return fmt.Errorf("secret scanner failed (exit %d): %s", code, firstLine(out.String()))
	}
	// gitleaks logs git errors but still exits 0, so its log is checked too.
	if m := gitleaksError.FindString(out.String()); m != "" {
		return fmt.Errorf("secret scanner reported an error: %s", firstLine(out.String()[strings.Index(out.String(), m):]))
	}
	if !strings.Contains(out.String(), "commits scanned") {
		return fmt.Errorf("secret scanner did not report a scan: %s", firstLine(out.String()))
	}
	// Content was read but no commit was recognised: gitleaks did not
	// understand the git log output (#85). Pushes of only empty commits scan
	// "~0 bytes" and stay allowed.
	if m := commitsScanned.FindStringSubmatch(out.String()); m != nil && m[1] == "0" && !zeroBytes.MatchString(out.String()) {
		return fmt.Errorf("secret scanner read content but scanned 0 commits: %s", firstLine(out.String()))
	}
	data, err := readBounded(report.Name())
	if err != nil {
		return fmt.Errorf("secret scanner report: %w", err)
	}
	var leaks []leak
	if len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &leaks); err != nil {
			return fmt.Errorf("secret scanner report: %w", err)
		}
	}
	if code == leakExit && len(leaks) == 0 {
		return errors.New("secret scanner reported leaks but the report is empty")
	}
	for _, l := range leaks {
		// A short or missing commit ID breaks ref attribution and
		// gitleaksignore fingerprints silently (#85).
		if !fullOID.MatchString(l.Commit) {
			return fmt.Errorf("secret scanner reported a leak without a full commit ID: %q", l.Commit)
		}
	}
	for _, l := range leaks {
		e.check("CONTENT-SECRET", l.File, true, Finding{Ref: e.refOf(l.Commit), Path: l.File, Line: l.StartLine,
			Commit: l.Commit, Message: "secret scanner hit (" + l.RuleID + ")"})
	}
	return nil
}

// refOf returns the first ref whose new commits contain oid.
func (e *eval) refOf(oid string) string {
	for _, rd := range e.d.Refs {
		for _, c := range rd.Commits {
			if c.OID == oid {
				return rd.Ref
			}
		}
	}
	if len(e.d.Refs) > 0 {
		return e.d.Refs[0].Ref
	}
	return ""
}

func rejectDotGitleaksIgnore(repoDir string) error {
	p := filepath.Join(repoDir, ".gitleaksignore")
	st, err := os.Lstat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if st.IsDir() {
		return fmt.Errorf("secret scanner: %s is a directory; refuse to scan", p)
	}
	return fmt.Errorf("secret scanner: %s must not exist in the scanned directory (wall ignore path only)", p)
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// readBounded reads a file the guard evaluates, failing above
// gitx.OutputLimit (REQ-PG-050).
func readBounded(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, gitx.OutputLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > gitx.OutputLimit {
		return nil, gitx.ErrOutputTooLarge
	}
	return data, nil
}
