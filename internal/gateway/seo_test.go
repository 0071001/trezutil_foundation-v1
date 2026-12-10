package gateway

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func webRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"index.html":                   "<html>app</html>",
		"robots.txt":                   "User-agent: *\n",
		"sitemap.xml":                  "<urlset/>",
		"assets/index-abc.js":          "console.log(1)",
		"fr/index.html":                "<html>fr home</html>",
		"fr/guides/acheter/index.html": "<html>guide</html>",
	}
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func get(t *testing.T, root, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	serveStatic(rec, httptest.NewRequest(http.MethodGet, target, nil), root)
	return rec
}

func TestStaticAddressesAnswerWhatTheyAre(t *testing.T) {
	root := webRoot(t)
	cases := []struct {
		target, body string
		status       int
		robots       string
		cache        string
	}{
		{"/", "<html>app</html>", 200, "", ""},
		{"/robots.txt", "User-agent: *\n", 200, "", "public, max-age=3600"},
		{"/sitemap.xml", "<urlset/>", 200, "", "public, max-age=3600"},
		{"/assets/index-abc.js", "console.log(1)", 200, "", "public, max-age=31536000, immutable"},
		{"/fr/", "<html>fr home</html>", 200, "", "no-cache"},
		{"/fr/guides/acheter/", "<html>guide</html>", 200, "", "no-cache"},
		{"/legal/conditions", "<html>app</html>", 200, "", ""},
		{"/business/orders", "<html>app</html>", 200, "noindex, nofollow", ""},
		{"/c/123", "<html>app</html>", 200, "noindex, nofollow", ""},
		{"/purchases/o-1", "<html>app</html>", 200, "noindex, nofollow", ""},
		{"/admin/orders", "<html>app</html>", 200, "noindex, nofollow", ""},
		{"/suivi/abc.b.def", "<html>app</html>", 200, "noindex, nofollow", ""},
		{"/proforma/1b2c", "<html>app</html>", 200, "noindex, nofollow", ""},
		{"/procurement", "<html>app</html>", 200, "noindex, nofollow", ""},
		{"/nothing-here", "<html>app</html>", 404, "noindex", ""},
		{"/fr/guides/inconnu/", "<html>app</html>", 404, "noindex", ""},
		{"/missing.js", "404 page not found\n", 404, "noindex", ""},
		{"/robots.json", "404 page not found\n", 404, "noindex", ""},
	}
	for _, c := range cases {
		rec := get(t, root, c.target)
		if rec.Code != c.status || rec.Body.String() != c.body {
			t.Errorf("%s: %d %q, want %d %q", c.target, rec.Code, rec.Body.String(), c.status, c.body)
		}
		if got := rec.Header().Get("X-Robots-Tag"); got != c.robots {
			t.Errorf("%s: X-Robots-Tag %q, want %q", c.target, got, c.robots)
		}
		if c.cache != "" && rec.Header().Get("Cache-Control") != c.cache {
			t.Errorf("%s: Cache-Control %q, want %q", c.target, rec.Header().Get("Cache-Control"), c.cache)
		}
	}
}

func TestAPrerenderedPageHasOneAddress(t *testing.T) {
	rec := get(t, webRoot(t), "/fr/guides/acheter?utm=x")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/fr/guides/acheter/?utm=x" {
		t.Fatalf("%d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestAStatic404PageIsUsedWhenTheBuildMadeOne(t *testing.T) {
	root := webRoot(t)
	if err := os.WriteFile(filepath.Join(root, "404.html"), []byte("<html>not found</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rec := get(t, root, "/nope"); rec.Code != 404 || rec.Body.String() != "<html>not found</html>" {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}
}

func TestTheAPIIsNeverIndexed(t *testing.T) {
	rec := httptest.NewRecorder()
	securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/search", nil))
	if rec.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Errorf("X-Robots-Tag %q", rec.Header().Get("X-Robots-Tag"))
	}
	rec = httptest.NewRecorder()
	securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/fr/", nil))
	if rec.Header().Get("X-Robots-Tag") != "" {
		t.Errorf("a public page must not carry noindex: %q", rec.Header().Get("X-Robots-Tag"))
	}
}

// The list of addresses the app has lives in two places: the router of the web app and this package. They must not drift
// apart, or a real screen would answer 404 to a crawler (and a visitor reloading the page).
func TestKnownRoutesMatchTheWebAppRouter(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "web", "frontend", "src", "App.tsx"))
	if err != nil {
		t.Skip("web app sources not available")
	}
	found := map[string]bool{"": true}
	for _, m := range regexp.MustCompile(`<Route path="/?([a-z][a-z-]*)[/":*]`).FindAllStringSubmatch(string(src), -1) {
		found[m[1]] = true
	}
	for seg := range found {
		if !spaRoutes[seg] {
			t.Errorf("the app has /%s but the gateway would answer 404 (add it to spaRoutes)", seg)
		}
	}
	for seg := range spaRoutes {
		if !found[seg] {
			t.Errorf("the gateway lists /%s but the app has no such route", seg)
		}
	}
	for seg := range noindexRoutes {
		if !spaRoutes[seg] {
			t.Errorf("/%s is marked noindex but is not a known route", seg)
		}
	}
}
