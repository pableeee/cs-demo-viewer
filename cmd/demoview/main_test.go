package main

import (
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const testdata = "../../internal/demo/testdata/"

// With DEMOVIEW_TEST_MAIN set, the test binary is demoview itself.
func TestMain(m *testing.M) {
	if os.Getenv("DEMOVIEW_TEST_MAIN") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

func demoview(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), "DEMOVIEW_TEST_MAIN=1")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// demos makes a directory with the test round as match.dem and match.csraw2.tar.
func demos(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	in, err := os.Open(testdata + "nuke-round.dem.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	gz, err := gzip.NewReader(in)
	if err != nil {
		t.Fatal(err)
	}
	dem, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	raw2, err := os.ReadFile(testdata + "nuke-round.csraw2.tar")
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"match.dem": dem, "match.csraw2.tar": raw2} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func wantPage(t *testing.T, path string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Error(err)
	} else if s := string(b); !strings.HasPrefix(s, "<!DOCTYPE html>") || !strings.HasSuffix(strings.TrimSpace(s), "</html>") {
		t.Errorf("%s is not a whole page (%d bytes)", path, len(b))
	}
}

func TestSingleFile(t *testing.T) {
	dir := demos(t)
	if out, err := demoview(t, filepath.Join(dir, "match.dem")); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	wantPage(t, filepath.Join(dir, "match.html"))

	page := filepath.Join(dir, "round1.html")
	if out, err := demoview(t, "-round", "1", "-o", page, filepath.Join(dir, "match.csraw2.tar")); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	wantPage(t, page)

	if out, err := demoview(t, "-round", "2", "-o", page, filepath.Join(dir, "match.csraw2.tar")); err == nil || !strings.Contains(out, "no round 2") {
		t.Errorf("-round 2: %v\n%s", err, out)
	}
	if out, err := demoview(t, filepath.Join(dir, "missing.dem")); err == nil {
		t.Errorf("missing file: no error\n%s", out)
	}
}

func TestDirectory(t *testing.T) {
	dir, outDir := demos(t), filepath.Join(t.TempDir(), "pages")
	// The names put the bad files before the good ones: the run must go on after them.
	for name, text := range map[string]string{"a.dem": "this is just some text, not a demo", "empty.dem": "",
		"empty.csraw2.tar": "", "empty.csdem.gz": "", "notes.txt": "not a demo"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := demoview(t, "-dir", dir, "-o", outDir)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "done: 2 succeeded, 4 failed/skipped") {
		t.Errorf("output:\n%s", out)
	}
	pages, _ := filepath.Glob(filepath.Join(outDir, "*_de_nuke*.html"))
	if len(pages) != 2 {
		t.Errorf("pages = %v, want 2", pages)
	}
	for _, p := range pages {
		wantPage(t, p)
	}
}
