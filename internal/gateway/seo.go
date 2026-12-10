package gateway

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Search engines and the single-page app.
//
// The web app answers every address with the same page; left like that, a search engine sees thousands of identical
// "pages" (soft 404s) and every private screen as a candidate for its index. The static handler therefore knows which
// addresses the app really has (spaRoutes, kept in step with web/frontend/src/App.tsx by a test), answers 404 for the
// others, forbids indexing of the private ones with X-Robots-Tag (a header, so it holds even for a crawler that does not
// run the page's scripts), serves the pre-rendered public pages (fr/..., en/...) by their clean addresses, and gives
// each kind of file a sensible cache lifetime.

// spaRoutes are the first segments of the addresses the app handles itself ("" is the home page).
var spaRoutes = map[string]bool{
	"": true, "login": true, "suivi": true, "voice": true, "legal": true, "admin": true, "c": true, "operations": true,
	"purchases": true, "suppliers": true, "supplier": true, "business": true, "courier": true, "negotiations": true,
	"overview": true, "profile": true, "search": true, "notifications": true, "confirmed": true, "settings": true, "food": true, "automations": true, "procurement": true, "proforma": true,
}

// noindexRoutes are the app's private screens: accounts, conversations, orders, negotiations, the business space,
// live tracking links, administration. The legal pages are not here: they are indexed once the company has reviewed them
// (the page itself says so with a robots meta tag until then).
var noindexRoutes = map[string]bool{
	"login": true, "suivi": true, "voice": true, "admin": true, "c": true, "operations": true, "purchases": true,
	"suppliers": true, "supplier": true, "business": true, "courier": true, "negotiations": true, "overview": true,
	"profile": true, "search": true, "notifications": true, "confirmed": true, "settings": true, "food": true, "automations": true, "procurement": true, "proforma": true,
}

func firstSegment(urlPath string) string {
	p := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	if i := strings.IndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return p
}

// cacheControl is the cache lifetime of a static file: hashed build assets never change, the rest is revalidated or
// kept for a short while.
func cacheControl(urlPath string) string {
	switch {
	case strings.HasPrefix(urlPath, "/assets/"):
		return "public, max-age=31536000, immutable"
	case urlPath == "/robots.txt" || urlPath == "/sitemap.xml" || strings.HasPrefix(urlPath, "/sitemap-"):
		return "public, max-age=3600"
	case strings.HasPrefix(urlPath, "/fonts/"), strings.HasPrefix(urlPath, "/brand/"), strings.HasPrefix(urlPath, "/images/"),
		strings.HasPrefix(urlPath, "/hero/"), strings.HasPrefix(urlPath, "/og/"), strings.HasPrefix(urlPath, "/partners/"), strings.HasPrefix(urlPath, "/trezy/"):
		return "public, max-age=604800"
	}
	return "no-cache"
}

// serveShell answers with the app's page and the given status (404 for an address the app does not have: the page still
// loads so a person lands on the app, a crawler reads the status).
func serveShell(w http.ResponseWriter, root string, status int) {
	body, err := os.ReadFile(filepath.Join(root, "index.html"))
	if err != nil {
		http.Error(w, "web app not built", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// serveStatic is the static handler's decision, once the path is known to stay inside root.
func serveStatic(w http.ResponseWriter, r *http.Request, root string) {
	urlPath := path.Clean("/" + r.URL.Path)
	seg := firstSegment(urlPath)
	if noindexRoutes[seg] {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	}
	full := filepath.Join(root, filepath.FromSlash(urlPath))

	if info, err := os.Stat(full); err == nil {
		if !info.IsDir() {
			w.Header().Set("Cache-Control", cacheControl(urlPath))
			http.ServeFile(w, r, full)
			return
		}
		// A pre-rendered page: /fr/guides/x/ is fr/guides/x/index.html. Without the trailing slash, redirect to it so
		// every page has one address.
		if _, err := os.Stat(filepath.Join(full, "index.html")); err == nil && urlPath != "/" {
			if !strings.HasSuffix(r.URL.Path, "/") {
				target := urlPath + "/"
				if r.URL.RawQuery != "" {
					target += "?" + r.URL.RawQuery
				}
				http.Redirect(w, r, target, http.StatusMovedPermanently)
				return
			}
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, filepath.Join(full, "index.html"))
			return
		}
	}

	if spaRoutes[seg] {
		serveShell(w, root, http.StatusOK)
		return
	}
	// Outside the app's own addresses, a file that does not exist (a script, an image, robots.txt before it was built) is a plain 404.
	if strings.Contains(path.Base(urlPath), ".") {
		w.Header().Set("X-Robots-Tag", "noindex")
		http.NotFound(w, r)
		return
	}
	// Unknown address: a static 404 page when the build made one, else the app's page, with the 404 status.
	w.Header().Set("X-Robots-Tag", "noindex")
	if body, err := os.ReadFile(filepath.Join(root, "404.html")); err == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write(body)
		return
	}
	serveShell(w, root, http.StatusNotFound)
}
