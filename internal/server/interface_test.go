package server

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestWebTranslations(t *testing.T) {
	a := testCatalog(t)
	w := httptest.NewRecorder()
	a.static(w, httptest.NewRequest("GET", "/i18n.js", nil))
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "javascript") || !strings.Contains(w.Body.String(), "applyPreferences") {
		t.Fatal("translation script not served as JavaScript")
	}
	w = httptest.NewRecorder()
	a.api(w, httptest.NewRequest("GET", "/api/state", nil))
	var response map[string]string
	if json.Unmarshal(w.Body.Bytes(), &response) != nil || response["error"] != "Connexion requise" || response["errorEn"] != "Sign-in required" {
		t.Fatalf("missing bilingual error: %s", w.Body)
	}
	a.jobs["test"] = &Job{ID: "test", Host: "node1", Expires: time.Now().Add(time.Hour)}
	a.report(httptest.NewRecorder(), httptest.NewRequest("GET", "/report/test/start", nil))
	if len(a.events) != 1 || !strings.Contains(a.events[0].Message, "démarrée") || !strings.Contains(a.events[0].MessageEN, "installation started") {
		t.Fatalf("missing localized event: %+v", a.events)
	}
}

func TestIPXELanguageAndKeys(t *testing.T) {
	a := testCatalog(t)
	r := Release{ID: "demo", Name: "Debian", Version: "1", OS: "debian", Arch: "arm64", SHA256: strings.Repeat("a", 64), URL: "https://example.test/test.iso"}
	a.catalog[r.ID] = r
	a.codes["CODE"] = codeEntry{Expires: time.Now().Add(time.Minute)}
	for _, tc := range []struct{ lang, other, heading, field string }{
		{"en", "fr", "Network installer", "Target disk"},
		{"fr", "en", "Installation reseau", "Disque cible"},
	} {
		q := "?arch=arm64&lang=" + tc.lang
		w := httptest.NewRecorder()
		a.boot(w, httptest.NewRequest("GET", "/boot/menu"+q, nil))
		for _, part := range []string{tc.heading, "item --key l language", "item --key i start", "/boot/menu?arch=arm64&lang=" + tc.other, "/boot/open" + q + "##params"} {
			if !strings.Contains(w.Body.String(), part) {
				t.Fatalf("missing %q in %s", part, w.Body)
			}
		}
		catalog := postBoot(a, "/boot/open"+q, url.Values{"code": {"CODE"}})
		for _, part := range []string{tc.field, "item --key 1 demo", "item --key r reload", "choose --default back", "present || goto systems", "clear pxeconfirm", "ERASE", "/boot/submit?code=CODE&arch=arm64&lang=" + tc.lang + "##params"} {
			if !strings.Contains(catalog, part) {
				t.Fatalf("missing %q in %s", part, catalog)
			}
		}
		if strings.Contains(catalog, "%!") || strings.Contains(w.Body.String(), "%!") {
			t.Fatal("broken format string")
		}
	}
	if len(a.jobs) != 0 || len(a.codes) != 1 {
		t.Fatal("browsing started an installation or consumed a code")
	}
}
