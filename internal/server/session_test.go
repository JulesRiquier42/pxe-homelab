package server

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCredentialIterations(t *testing.T) {
	salt := []byte("0123456789abcdef")
	hash, err := derive("old-password", salt, legacyIterations)
	if err != nil {
		t.Fatal(err)
	}
	legacy := fmt.Sprintf(`{"salt":%q,"hash":%q`, hex.EncodeToString(salt), hex.EncodeToString(hash))
	a := &App{}
	if a.credential, err = parseCredential([]byte(legacy + "}")); err != nil || !a.validPassword("old-password") || a.validPassword("other-password") {
		t.Fatal("existing password no longer works", err)
	}
	b, _ := json.Marshal(makeCredential("new-password"))
	if a.credential, err = parseCredential(b); err != nil || a.credential.Iterations != defaultIterations || !a.validPassword("new-password") {
		t.Fatal("new password not stored with its count", err)
	}
	for _, n := range []string{"-1", "0", "1", "2000000000"} {
		if _, err = parseCredential([]byte(legacy + `,"iterations":` + n + "}")); err == nil {
			t.Errorf("accepted %s iterations", n)
		}
	}
}

func TestFailedLoginIsLogged(t *testing.T) {
	a := testCatalog(t)
	a.credential = credential{Salt: "00", Hash: "00", Iterations: 1}
	for i := 0; i < 25; i++ {
		testPost(t, a.api, "/api/login", map[string]string{"password": "wrong-secret"})
	}
	if len(a.events) != 20 {
		t.Fatalf("expected one event per allowed attempt, got %d", len(a.events))
	}
	e := a.events[0]
	if e.Level != "warning" || !strings.Contains(e.Message, "192.0.2.1") || !strings.Contains(e.MessageEN, "192.0.2.1") || strings.Contains(e.Message+e.MessageEN, "secret") {
		t.Fatalf("unexpected event %+v", e)
	}
}

func TestStreamEndsWithSession(t *testing.T) {
	original := streamCheck
	streamCheck = 20 * time.Millisecond
	t.Cleanup(func() { streamCheck = original })
	a := testCatalog(t)
	a.watchers = map[chan Event]bool{}
	a.sessions["session"] = time.Now().Add(time.Hour)
	server := httptest.NewServer(http.HandlerFunc(a.api))
	t.Cleanup(server.Close)
	req, _ := http.NewRequest("GET", server.URL+"/api/events", nil)
	req.AddCookie(&http.Cookie{Name: "pxe_session", Value: "session"})
	res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewReader(res.Body)
	for line := ""; line != ": keepalive\n"; {
		if line, err = lines.ReadString('\n'); err != nil {
			t.Fatal("stream closed during a valid session", err)
		}
	}
	a.mu.Lock()
	a.sessions = map[string]time.Time{}
	a.mu.Unlock()
	if _, err = io.Copy(io.Discard, lines); err != nil {
		t.Fatal("stream survived the session", err)
	}
}

func TestSlowBodies(t *testing.T) {
	original := bodyTimeout
	bodyTimeout = 150 * time.Millisecond
	t.Cleanup(func() { bodyTimeout = original })
	a := testCatalog(t)
	a.sessions["session"] = time.Now().Add(time.Hour)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", a.api)
	mux.HandleFunc("/work", func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(3 * bodyTimeout):
			io.WriteString(w, "done")
		}
	})
	server := httptest.NewServer(a.headers(mux))
	t.Cleanup(server.Close)
	// Send part of the body, then the rest after the limit. Nil means never.
	send := func(path, first string, length int, rest []byte) string {
		t.Helper()
		c, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		fmt.Fprintf(c, "POST %s HTTP/1.1\r\nHost: test\r\nX-PXE-Request: 1\r\nCookie: pxe_session=session\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", path, length, first)
		if rest != nil {
			time.Sleep(3 * bodyTimeout)
			c.Write(rest)
		}
		b, _ := io.ReadAll(c)
		return string(b)
	}
	if got := send("/api/fetch", `{"id":`, 20, nil); !strings.Contains(got, " 400 ") {
		t.Errorf("stalled request was not cut off: %q", got)
	}
	if got := send("/work", "{}", 2, nil); !strings.HasSuffix(got, "done") {
		t.Errorf("deadline interrupted a working handler: %q", got)
	}
	iso := make([]byte, 33000)
	copy(iso[32769:], "CD001")
	if got := send("/api/import?os=debian&arch=amd64&version=1", string(iso[:100]), len(iso), iso[100:]); !strings.Contains(got, " 200 ") {
		t.Errorf("slow import was cut off: %q", got)
	}
}
