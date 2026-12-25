package viewer

import (
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/pable/cs-demo-viewer/internal/demo"
)

//go:embed testdata/driver.js
var driver string

// collector runs before the page's own script, so that it also sees a syntax error in it.
const collector = `<script>
window.testErrors = [];
{
  const add = (kind, what) => window.testErrors.push(
    (window.testStep ? window.testStep() + ': ' : '') + kind + ': ' + what);
  addEventListener('error', e => add('error', e.message + ' (line ' + e.lineno + ')'));
  addEventListener('unhandledrejection', e => add('unhandled rejection', e.reason && e.reason.stack || e.reason));
  addEventListener('securitypolicyviolation', e => add('external request', e.blockedURI));
  const log = console.error;
  console.error = (...a) => { add('console.error', a.join(' ')); log(...a); };
}
</script>`

// browser finds Chrome or Chromium. DEMOVIEW_CHROME names one; with it set, as in CI, the
// tests that need a browser fail instead of being skipped when it does not work.
func browser(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("DEMOVIEW_CHROME"); p != "" {
		p, err := exec.LookPath(p)
		if err != nil {
			t.Fatalf("DEMOVIEW_CHROME: %v", err)
		}
		return p
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	t.Skip("no Chrome or Chromium (set DEMOVIEW_CHROME to its path)")
	return ""
}

// runInBrowser opens a page, uses it as testdata/driver.js says and returns what went wrong.
func runInBrowser(t *testing.T, html string) []string {
	t.Helper()
	chrome := browser(t)

	head, rest, ok := strings.Cut(html, "<head>")
	if !ok {
		t.Fatal("no <head> in the page")
	}
	i := strings.LastIndex(rest, "</body>")
	if i < 0 {
		t.Fatal("no </body> in the page")
	}
	html = head + "<head>" + collector + rest[:i] + "<script>" + driver + "</script>" + rest[i:]

	result := make(chan []string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// The page must hold everything it needs; the driver's report is the one request allowed.
		w.Header().Set("Content-Security-Policy", "default-src 'unsafe-inline' data:; connect-src 'self'")
		io.WriteString(w, html)
	})
	mux.HandleFunc("POST /result", func(w http.ResponseWriter, r *http.Request) {
		var errs []string
		if err := json.NewDecoder(r.Body).Decode(&errs); err != nil {
			errs = []string{"bad report: " + err.Error()}
		}
		select {
		case result <- errs:
		default:
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	profile, err := os.MkdirTemp("", "demoview-chrome-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(profile) // not t.TempDir: Chrome can still be writing there
	cmd := exec.CommandContext(ctx, chrome, "--headless=new", "--no-sandbox", "--disable-gpu", "--no-first-run",
		"--disable-dev-shm-usage", "--no-proxy-server", "--window-size=1280,800", "--remote-debugging-port=0",
		"--user-data-dir="+profile, srv.URL)
	var log strings.Builder
	cmd.Stderr = &log
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	defer func() { cancel(); <-done }()

	select {
	case errs := <-result:
		return errs
	case <-done:
		t.Fatalf("the browser ended with no report:\n%s", log.String())
	}
	return nil
}

func TestPageInBrowser(t *testing.T) {
	for name, d := range map[string]func(*testing.T) *demo.DemoData{
		"real round":    nukeRound,
		"made-up match": func(*testing.T) *demo.DemoData { return madeUpMatch() },
	} {
		t.Run(name, func(t *testing.T) {
			for _, e := range runInBrowser(t, page(t, d(t))) {
				t.Error(e)
			}
		})
	}
}

// The check itself must notice a page that is broken.
func TestBrowserSeesErrors(t *testing.T) {
	html := page(t, nukeRound(t))
	for name, c := range map[string]struct{ old, new, want string }{
		"syntax":   {"let DEMO;", "let DEMO = ;", "SyntaxError"},
		"on use":   {"function utilGroups(hits) {", "function utilGroups(hits) { nope();", "nope is not defined"},
		"external": {"<body>", `<body><img src="http://127.0.0.1:1/x.png">`, "external request"},
	} {
		t.Run(name, func(t *testing.T) {
			if strings.Count(html, c.old) != 1 {
				t.Fatalf("%q is not once in the page", c.old)
			}
			errs := strings.Join(runInBrowser(t, strings.Replace(html, c.old, c.new, 1)), "\n")
			if !strings.Contains(errs, c.want) {
				t.Errorf("errors = %q, want %q", errs, c.want)
			}
		})
	}
}
