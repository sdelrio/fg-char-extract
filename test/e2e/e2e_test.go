//go:build e2e

// Package e2e_test builds the real binary the way release builds do and walks
// the journeys that unit tests cover only in process: the project layout,
// --version injection, CLI extraction, --serve startup, the loader POST, and
// the non-loopback token URL.
//
// It is gated behind the e2e build tag so `go test ./...` stays fast. Run it
// with `task test-e2e`.
package e2e_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// injectedVersion is the release tag shape passed with -X main.version, exactly
// as the release workflow does. The CLI and footer must show displayVersion.
const (
	injectedVersion = "fg-char-extract-v9.9.9-e2e"
	displayVersion  = "v9.9.9-e2e"
)

var (
	// repoRoot is the module root; go test starts this package in test/e2e.
	repoRoot string
	// binary is the binary built once for every test.
	binary string
)

func TestMain(m *testing.M) {
	code, err := buildAndRun(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e:", err)
		code = 1
	}
	os.Exit(code)
}

func buildAndRun(m *testing.M) (int, error) {
	dir, err := os.Getwd()
	if err != nil {
		return 0, err
	}
	repoRoot = filepath.Dir(filepath.Dir(dir))

	binDir, err := os.MkdirTemp("", "fgce-e2e-*")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(binDir)

	binary = filepath.Join(binDir, "fg-char-extract")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := build(binary); err != nil {
		return 0, err
	}

	return m.Run(), nil
}

// releaseBudget is the ceiling for the stripped release binary. The artifact
// is around 7 MB today; the budget leaves room for dependency updates while
// catching an accidental debug build or a dependency that drags in reflection
// or JSON machinery.
const releaseBudget = 8 << 20

// build compiles the entry point with the release flags, proving that
// -X main.version still targets the main package under cmd/ and that stripping
// DWARF and the symbol table does not break the binary.
func build(bin string) error {
	cmd := exec.Command("go", "build",
		"-trimpath", "-buildvcs=false",
		"-ldflags", "-X main.version="+injectedVersion+" -s -w",
		"-o", bin, "./cmd/fg-char-extract")
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("go build ./cmd/fg-char-extract: %v\n%s", err, out)
	}
	return nil
}

// skipOnWindows skips tests that stop the server with a POSIX signal.
func skipOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("graceful shutdown is driven by SIGINT/SIGTERM, which Windows cannot deliver")
	}
}

func TestLayout(t *testing.T) {
	t.Run("entry point lives in cmd/fg-char-extract", func(t *testing.T) {
		src, err := os.ReadFile(filepath.Join(repoRoot, "cmd", "fg-char-extract", "main.go"))
		if err != nil {
			t.Fatalf("reading entry point: %v", err)
		}
		for _, want := range []string{"package main", `var version = "dev"`} {
			if !strings.Contains(string(src), want) {
				t.Errorf("cmd/fg-char-extract/main.go missing %q", want)
			}
		}
	})

	t.Run("module root has no Go files", func(t *testing.T) {
		entries, err := os.ReadDir(repoRoot)
		if err != nil {
			t.Fatalf("reading module root: %v", err)
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
				t.Errorf("found %s at the module root; library code belongs under internal/", entry.Name())
			}
		}
	})

	t.Run("library code lives under internal/ with no pkg/", func(t *testing.T) {
		for _, pkg := range []string{"character", "extract", "auth", "server", "views", "cli"} {
			if _, err := os.Stat(filepath.Join(repoRoot, "internal", pkg)); err != nil {
				t.Errorf("internal/%s is missing: %v", pkg, err)
			}
		}
		if _, err := os.Stat(filepath.Join(repoRoot, "pkg")); !os.IsNotExist(err) {
			t.Error("pkg/ must not exist; nothing is imported by external modules")
		}
	})

	t.Run("fixtures live in testdata/", func(t *testing.T) {
		for _, name := range []string{"db.xml", "expected_character_id-00001_4.xml"} {
			if _, err := os.Stat(filepath.Join(repoRoot, "testdata", name)); err != nil {
				t.Errorf("testdata/%s is missing: %v", name, err)
			}
		}
		if _, err := os.Stat(filepath.Join(repoRoot, "tests")); !os.IsNotExist(err) {
			t.Error("tests/ still exists; fixtures belong in testdata/")
		}
	})
}

func TestVersionReportsInjectedVersion(t *testing.T) {
	stdout, stderr, code := runBinary(t, repoRoot, "--version")

	if code != 0 {
		t.Fatalf("--version exited %d, want 0; stderr: %s", code, stderr)
	}
	if want := "fg-char-extract version " + displayVersion + "\n"; stdout != want {
		t.Errorf("--version stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("--version stderr = %q, want empty", stderr)
	}
}

// TestReleaseBinaryFitsBudget guards NFR-25: the stripped release artifact
// stays under the documented ceiling so a new dependency cannot silently
// double the download.
func TestReleaseBinaryFitsBudget(t *testing.T) {
	info, err := os.Stat(binary)
	if err != nil {
		t.Fatalf("stat binary: %v", err)
	}
	if info.Size() > releaseBudget {
		t.Errorf("release binary is %d bytes, want <= %d; check new dependencies",
			info.Size(), releaseBudget)
	}
}

// TestCLIExtract is the CLI regression (A-1): the compiled binary writes the
// golden bytes into the working directory.
func TestCLIExtract(t *testing.T) {
	golden, err := os.ReadFile(filepath.Join(repoRoot, "testdata", "expected_character_id-00001_4.xml"))
	if err != nil {
		t.Fatalf("reading golden file: %v", err)
	}

	t.Run("explicit path", func(t *testing.T) {
		workDir := t.TempDir()

		stdout, stderr, code := runBinary(t, workDir, filepath.Join(repoRoot, "testdata", "db.xml"))

		if code != 0 {
			t.Fatalf("extraction exited %d, want 0; stderr: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Character extracted successfully") {
			t.Errorf("stdout missing the extraction log: %q", stdout)
		}
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		assertGoldenOutput(t, workDir, golden)
	})

	t.Run("no argument reads db.xml in the working directory", func(t *testing.T) {
		workDir := t.TempDir()
		fixture, err := os.ReadFile(filepath.Join(repoRoot, "testdata", "db.xml"))
		if err != nil {
			t.Fatalf("reading fixture: %v", err)
		}
		if err := os.WriteFile(filepath.Join(workDir, "db.xml"), fixture, 0o644); err != nil {
			t.Fatalf("copying fixture: %v", err)
		}

		_, stderr, code := runBinary(t, workDir)

		if code != 0 {
			t.Fatalf("extraction exited %d, want 0; stderr: %s", code, stderr)
		}
		assertGoldenOutput(t, workDir, golden)
	})
}

// TestCLIExtractTwoCharacters is A-43: the modern two-character fixture writes
// exactly the two default campaign-stem files, byte-identical to their goldens,
// and logs both extractions without stderr.
func TestCLIExtractTwoCharacters(t *testing.T) {
	// Generated name -> committed golden, both derived from the campaign stem.
	wantFiles := map[string]string{
		"db-2-chars_id-00001_4.xml": "expected_character_fistson_4.xml",
		"db-2-chars_id-00002_4.xml": "expected_character_healman_4.xml",
	}
	workDir := t.TempDir()

	stdout, stderr, code := runBinary(t, workDir, filepath.Join(repoRoot, "testdata", "db-2-chars.xml"))
	if code != 0 {
		t.Fatalf("extraction exited %d, want 0; stderr: %s", code, stderr)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	if got := strings.Count(stdout, "Character extracted successfully"); got != len(wantFiles) {
		t.Errorf("stdout has %d success records, want %d: %q", got, len(wantFiles), stdout)
	}
	for name := range wantFiles {
		if !strings.Contains(stdout, "filename="+name) {
			t.Errorf("stdout does not log filename=%s: %q", name, stdout)
		}
	}

	entries, err := os.ReadDir(workDir)
	if err != nil {
		t.Fatalf("reading output directory: %v", err)
	}
	if len(entries) != len(wantFiles) {
		t.Fatalf("wrote %d files, want %d: %v", len(entries), len(wantFiles), entryNames(entries))
	}
	for _, entry := range entries {
		goldenName, ok := wantFiles[entry.Name()]
		if !ok {
			t.Errorf("unexpected output file %q", entry.Name())
			continue
		}
		got, err := os.ReadFile(filepath.Join(workDir, entry.Name()))
		if err != nil {
			t.Fatalf("reading generated file: %v", err)
		}
		golden, err := os.ReadFile(filepath.Join(repoRoot, "testdata", goldenName))
		if err != nil {
			t.Fatalf("reading golden file %s: %v", goldenName, err)
		}
		if !bytes.Equal(golden, got) {
			t.Errorf("%s does not match %s (want %d bytes, got %d)",
				entry.Name(), goldenName, len(golden), len(got))
		}
	}
}

// TestCLIRejectsNonCampaignFile covers A-46 on the compiled binary: wrong-root,
// missing-section, and empty-campaign files exit 1 with the reason on stderr and
// write no files.
func TestCLIRejectsNonCampaignFile(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "html document",
			body: `<!DOCTYPE html><html><body>not a campaign</body></html>`,
			want: "not a Fantasy Grounds campaign database",
		},
		{
			name: "missing character section",
			body: `<root><character><id-1/></character></root>`,
			want: "no <charsheet> or <charsheets> section",
		},
		{
			name: "empty campaign",
			body: `<root><charsheet><public><id-1/></public></charsheet></root>`,
			want: "campaign has no characters",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := filepath.Join(t.TempDir(), "input.xml")
			if err := os.WriteFile(input, []byte(tt.body), 0o600); err != nil {
				t.Fatalf("writing invalid campaign: %v", err)
			}
			workDir := t.TempDir()

			stdout, stderr, code := runBinary(t, workDir, input)

			if code != 1 {
				t.Fatalf("exit code = %d, want 1; stderr: %s", code, stderr)
			}
			if !strings.Contains(stderr, "Execution failed") {
				t.Errorf("stderr missing the failure log: %s", stderr)
			}
			if !strings.Contains(stderr, tt.want) {
				t.Errorf("stderr missing %q: %s", tt.want, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			entries, err := os.ReadDir(workDir)
			if err != nil {
				t.Fatalf("reading working directory: %v", err)
			}
			if len(entries) != 0 {
				t.Errorf("wrote %d files for an invalid campaign", len(entries))
			}
		})
	}

	t.Run("single-character export", func(t *testing.T) {
		workDir := t.TempDir()

		_, stderr, code := runBinary(t, workDir,
			filepath.Join(repoRoot, "testdata", "reference", "db-2-chars-fistson-raw.xml"))

		if code != 1 {
			t.Fatalf("exit code = %d, want 1; stderr: %s", code, stderr)
		}
		if !strings.Contains(stderr, "not a Fantasy Grounds campaign database") {
			t.Errorf("stderr missing the campaign identity reason: %s", stderr)
		}
		entries, err := os.ReadDir(workDir)
		if err != nil {
			t.Fatalf("reading working directory: %v", err)
		}
		if len(entries) != 0 {
			t.Errorf("wrote %d files for a character export", len(entries))
		}
	})
}

func entryNames(entries []os.DirEntry) []string {
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	return names
}

func assertGoldenOutput(t *testing.T, workDir string, golden []byte) {
	t.Helper()

	got, err := os.ReadFile(filepath.Join(workDir, "db_id-00001_4.xml"))
	if err != nil {
		t.Fatalf("reading generated file: %v", err)
	}
	if !bytes.Equal(golden, got) {
		t.Errorf("generated content does not match the golden file (want %d bytes, got %d)",
			len(golden), len(got))
	}
}

func TestCLIUsageErrors(t *testing.T) {
	t.Run("--addr without --serve exits 2", func(t *testing.T) {
		_, stderr, code := runBinary(t, t.TempDir(), "--addr", "127.0.0.1:9090")

		if code != 2 {
			t.Fatalf("exit code = %d, want 2", code)
		}
		for _, want := range []string{"--addr requires --serve", "Usage:"} {
			if !strings.Contains(stderr, want) {
				t.Errorf("stderr missing %q: %s", want, stderr)
			}
		}
	})

	t.Run("--help exits 0", func(t *testing.T) {
		stdout, _, code := runBinary(t, t.TempDir(), "--help")

		if code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		if !strings.Contains(stdout, "Usage:") {
			t.Errorf("stdout missing usage text: %q", stdout)
		}
	})
}

// TestServeWithCampaign covers A-2 and A-25: the page lists the character, the
// footer and the startup log carry the build version and absolute path, and a
// signal stops the server within 5 seconds (FR-19).
func TestServeWithCampaign(t *testing.T) {
	skipOnWindows(t)

	campaignFile := filepath.Join(repoRoot, "testdata", "db.xml")
	app := startApp(t, "127.0.0.1", campaignFile)

	body, code := app.get(t, "/")
	if code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", code)
	}
	for _, want := range []string{
		"Jugador Uno",
		"id-00001",
		"Version " + displayVersion,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("library page missing %q", want)
		}
	}
	if strings.Contains(body, injectedVersion) {
		t.Errorf("library page leaks the full release tag %q", injectedVersion)
	}

	detail, code := app.get(t, "/characters/id-00001")
	if code != http.StatusOK {
		t.Fatalf("GET /characters/id-00001 = %d, want 200", code)
	}
	for _, want := range []string{
		`<h3 class="fgce-subheading">Skills</h3>`,
		`<span class="fgce-skill-total">+2</span>`,
		`<span class="fgce-skill-name">Perception</span>`,
	} {
		if !strings.Contains(detail, want) {
			t.Errorf("character preview missing %q", want)
		}
	}

	logs := app.logString()
	for _, want := range []string{"Campaign loaded", campaignFile, "Server listening", app.url} {
		if !strings.Contains(logs, want) {
			t.Errorf("startup log missing %q", want)
		}
	}
	if strings.Contains(logs, "token=") {
		t.Error("loopback bind logged a token; loopback stays token-free")
	}

	if code := app.stop(t); code != 0 {
		t.Errorf("server exited %d after SIGINT, want 0", code)
	}
}

// TestServeLoaderThenLoad covers A-3, A-4, A-13, and A-37: the empty server
// shows the loader, a bad path keeps it alive, a good path redirects to the
// library, and a loaded campaign can be switched through /load with replace=1.
func TestServeLoaderThenLoad(t *testing.T) {
	skipOnWindows(t)

	app := startApp(t, "127.0.0.1")

	body, code := app.get(t, "/campaign")
	if code != http.StatusOK {
		t.Fatalf("GET /campaign = %d, want 200", code)
	}
	for _, want := range []string{"Load a Campaign", `name="path"`, `action="/campaign"`, "Browse…"} {
		if !strings.Contains(body, want) {
			t.Errorf("loader page missing %q", want)
		}
	}
	if linkBody, code := app.get(t, "/"); code != http.StatusOK || !strings.Contains(linkBody, "Load a Campaign") {
		t.Fatalf("GET / without a campaign = %d, want the loader; body: %s", code, linkBody)
	}

	missing := filepath.Join(t.TempDir(), "missing.xml")
	body, code = app.post(t, url.Values{"path": {missing}})
	if code != http.StatusBadRequest {
		t.Fatalf("POST /campaign (bad path) = %d, want 400", code)
	}
	if !strings.Contains(body, "Could not load") {
		t.Errorf("bad load response missing friendly error")
	}
	if _, code := app.get(t, "/campaign"); code != http.StatusOK {
		t.Fatalf("GET /campaign after a bad load = %d, want 200; the server must stay up", code)
	}

	_, code = app.post(t, url.Values{"path": {filepath.Join(repoRoot, "testdata", "db.xml")}})
	if code != http.StatusSeeOther {
		t.Fatalf("POST /campaign = %d, want 303", code)
	}

	// Characters page: roster only, no campaign chrome.
	body, code = app.get(t, "/")
	if code != http.StatusOK {
		t.Fatalf("GET / after load = %d, want 200", code)
	}
	for _, want := range []string{"Jugador Uno", "id-00001", "Characters"} {
		if !strings.Contains(body, want) {
			t.Errorf("characters page missing %q after loading from the UI", want)
		}
	}
	for _, unwanted := range []string{`href="/load"`, "testdata/db.xml"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("characters page still contains campaign chrome %q", unwanted)
		}
	}

	// Campaign page: path, count, and the switch action.
	body, code = app.get(t, "/campaign")
	if code != http.StatusOK {
		t.Fatalf("GET /campaign after load = %d, want 200", code)
	}
	for _, want := range []string{"testdata/db.xml", "1 character", `href="/load"`, "Load another…"} {
		if !strings.Contains(body, want) {
			t.Errorf("campaign page missing %q after loading from the UI", want)
		}
	}

	// A-37: switch campaigns without restarting the server.
	body, code = app.get(t, "/load")
	if code != http.StatusOK {
		t.Fatalf("GET /load = %d, want 200", code)
	}
	for _, want := range []string{"replaces the current campaign", `name="replace"`, `value="1"`} {
		if !strings.Contains(body, want) {
			t.Errorf("switch loader missing %q", want)
		}
	}

	second := filepath.Join(t.TempDir(), "second.xml")
	if err := os.WriteFile(second, []byte(`<?xml version="1.0"?><root><charsheet>
		<id-90001><name>Brin</name><level>5</level></id-90001>
	</charsheet></root>`), 0o644); err != nil {
		t.Fatalf("writing second campaign: %v", err)
	}
	_, code = app.post(t, url.Values{"path": {second}, "replace": {"1"}})
	if code != http.StatusSeeOther {
		t.Fatalf("POST /campaign (replace) = %d, want 303", code)
	}

	body, code = app.get(t, "/")
	if code != http.StatusOK {
		t.Fatalf("GET / after replacement = %d, want 200", code)
	}
	for _, want := range []string{"Brin", "id-90001"} {
		if !strings.Contains(body, want) {
			t.Errorf("library page missing %q after switching campaigns", want)
		}
	}
	if strings.Contains(body, "Jugador Uno") {
		t.Error("library page still shows the replaced campaign")
	}

	// Without replace=1 a stale tab cannot clobber the loaded campaign.
	_, code = app.post(t, url.Values{"path": {filepath.Join(repoRoot, "testdata", "db.xml")}})
	if code != http.StatusConflict {
		t.Fatalf("POST /campaign without replace = %d, want 409", code)
	}
	if body, _ := app.get(t, "/"); !strings.Contains(body, "Brin") {
		t.Error("a rejected load changed the current campaign")
	}
}

// TestServeBadFileExitsBeforeListen covers A-12: a missing startup file exits 1
// and leaves no listener.
func TestServeBadFileExitsBeforeListen(t *testing.T) {
	port := freePort(t)

	_, stderr, code := runBinary(t, repoRoot,
		"--serve", "--addr", fmt.Sprintf("127.0.0.1:%d", port),
		filepath.Join(t.TempDir(), "missing.xml"))

	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stderr: %s", code, stderr)
	}
	if !strings.Contains(stderr, "opening") {
		t.Errorf("stderr missing the parse error: %s", stderr)
	}
	if conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second); err == nil {
		conn.Close()
		t.Errorf("a listener is still bound on port %d", port)
	}
}

// TestServeRejectsNonCampaignBeforeListen covers FR-42: --serve validates the
// campaign file before binding a listener.
func TestServeRejectsNonCampaignBeforeListen(t *testing.T) {
	port := freePort(t)
	input := filepath.Join(t.TempDir(), "notes.xml")
	if err := os.WriteFile(input, []byte(`<note><body/></note>`), 0o600); err != nil {
		t.Fatalf("writing invalid campaign: %v", err)
	}

	_, stderr, code := runBinary(t, repoRoot,
		"--serve", "--addr", fmt.Sprintf("127.0.0.1:%d", port), input)

	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stderr: %s", code, stderr)
	}
	if !strings.Contains(stderr, "not a Fantasy Grounds campaign database") {
		t.Errorf("stderr missing the campaign identity reason: %s", stderr)
	}
	if conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second); err == nil {
		conn.Close()
		t.Errorf("a listener is still bound on port %d", port)
	}
}

// TestServeNonLoopbackRequiresToken covers A-14 on a real listener: startup
// logs one authenticated URL, requests without the token get 401, and the
// token trades for a cookie that authorizes later requests. It binds all
// interfaces for the duration of the test, which is the condition that
// requires the token.
func TestServeNonLoopbackRequiresToken(t *testing.T) {
	app := startApp(t, "0.0.0.0")

	tokenURL := app.authenticatedURL(t)
	if !strings.Contains(tokenURL, "?token=") {
		t.Fatalf("startup URL %q has no token", tokenURL)
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Timeout: 5 * time.Second,
	}

	resp, err := client.Get(app.url)
	if err != nil {
		t.Fatalf("GET without token: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET without token = %d, want 401", resp.StatusCode)
	}

	resp, err = client.Get(tokenURL)
	if err != nil {
		t.Fatalf("GET with token: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("GET with token = %d, want 303", resp.StatusCode)
	}
	if got := resp.Header.Get("Location"); got != "/" {
		t.Errorf("Location = %q, want the clean path /", got)
	}

	resp, err = client.Get(app.url + "campaign")
	if err != nil {
		t.Fatalf("GET with cookie: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET with cookie = %d, want 200", resp.StatusCode)
	}
}

// app is a running --serve process.
type app struct {
	cmd  *exec.Cmd
	logs *syncBuffer
	url  string
	done chan error
}

// startApp boots the binary on a free port of host and optionally loads a
// campaign. The process is stopped when the test ends.
func startApp(t *testing.T, host string, args ...string) *app {
	t.Helper()

	port := freePort(t)
	argv := append([]string{"--serve", "--addr", fmt.Sprintf("%s:%d", host, port)}, args...)
	cmd := exec.Command(binary, argv...)
	cmd.Dir = repoRoot
	logs := &syncBuffer{}
	cmd.Stdout = logs
	cmd.Stderr = logs
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting %v: %v", argv, err)
	}

	a := &app{
		cmd:  cmd,
		logs: logs,
		url:  fmt.Sprintf("http://127.0.0.1:%d/", port),
		done: make(chan error, 1),
	}
	go func() { a.done <- cmd.Wait() }()
	t.Cleanup(func() { a.stop(t) })

	a.waitReady(t)
	return a
}

// waitReady blocks until the server answers any request, including a 401.
func (a *app) waitReady(t *testing.T) {
	t.Helper()

	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(10 * time.Second)
	for {
		resp, err := client.Get(a.url)
		if err == nil {
			// Drain before closing: an unread body leaves the connection
			// active and can delay http.Server.Shutdown past the test timeout.
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			return
		}
		select {
		case err := <-a.done:
			t.Fatalf("server exited before listening: %v\n%s", err, a.logString())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not start listening: %v\n%s", err, a.logString())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// get performs a plain GET and returns the body and status code.
func (a *app) get(t *testing.T, path string) (string, int) {
	t.Helper()

	req, err := http.NewRequest(http.MethodGet, a.url+path[1:], nil)
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	return a.do(t, client.Do, req)
}

// post submits a form the way the loader does and returns the body and status.
func (a *app) post(t *testing.T, form url.Values) (string, int) {
	t.Helper()

	req, err := http.NewRequest(http.MethodPost, a.url+"campaign", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return a.do(t, client.Do, req)
}

func (a *app) do(t *testing.T, send func(*http.Request) (*http.Response, error), req *http.Request) (string, int) {
	t.Helper()

	resp, err := send(req)
	if err != nil {
		t.Fatalf("%s %s: %v", req.Method, req.URL, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading response: %v", err)
	}
	return string(body), resp.StatusCode
}

// authenticatedURL returns the one-time URL from the startup log; ConsoleWriter
// may quote values that contain spaces, so any quotes are stripped.
func (a *app) authenticatedURL(t *testing.T) string {
	t.Helper()

	match := regexp.MustCompile(`url="?([^"\s]*token=[^"\s]+)"?`).FindStringSubmatch(a.logString())
	if match == nil {
		t.Fatalf("startup log has no authenticated URL:\n%s", a.logString())
	}
	return match[1]
}

func (a *app) logString() string {
	return a.logs.String()
}

// stop sends SIGINT and waits for the graceful shutdown. It returns the exit
// code and is safe to call more than once.
func (a *app) stop(t *testing.T) int {
	t.Helper()

	if a.cmd.ProcessState != nil {
		return a.cmd.ProcessState.ExitCode()
	}
	if err := a.cmd.Process.Signal(os.Interrupt); err != nil {
		t.Errorf("sending SIGINT: %v", err)
	}

	select {
	case <-a.done:
	case <-time.After(5 * time.Second):
		t.Error("server did not stop within 5 seconds of SIGINT")
		a.cmd.Process.Kill()
		<-a.done
	}
	return a.cmd.ProcessState.ExitCode()
}

func freePort(t *testing.T) int {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserving a port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

// runBinary runs the binary in dir and returns stdout, stderr, and the exit code.
func runBinary(t *testing.T, dir string, args ...string) (string, string, int) {
	t.Helper()

	cmd := exec.Command(binary, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// Read the buffers only after Run returns; output captured earlier is empty.
	err := cmd.Run()
	return stdout.String(), stderr.String(), exitCode(t, err)
}

func exitCode(t *testing.T, err error) int {
	t.Helper()

	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	t.Fatalf("running binary: %v", err)
	return -1
}

// syncBuffer collects a process's output while tests read it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
