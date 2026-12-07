package connect

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestNormalizeBaseURL(t *testing.T) {
	cases := map[string]string{
		"192.168.1.2:17878":      "http://192.168.1.2:17878",
		"http://host:17878/":     "http://host:17878",
		"https://host/base/":     "https://host/base",
		"http://100.80.20.10":    "http://100.80.20.10",
		" http://host:17878/\n ": "http://host:17878",
	}
	for in, want := range cases {
		got, err := NormalizeBaseURL(in)
		if err != nil {
			t.Fatalf("NormalizeBaseURL(%q): %v", in, err)
		}
		if got != want {
			t.Errorf("NormalizeBaseURL(%q) = %q, want %q", in, got, want)
		}
	}
	for _, bad := range []string{"", "ftp://host", "http://"} {
		if _, err := NormalizeBaseURL(bad); err == nil {
			t.Errorf("NormalizeBaseURL(%q) should fail", bad)
		}
	}
}

func TestStatusPairAndErrors(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/status":
			_ = json.NewEncoder(w).Encode(Status{
				Name:            "Lib",
				Version:         "1.2.0",
				PairingRequired: true,
				Capabilities:    []string{"query"},
				DeviceID:        "dev-1",
				Platform:        "darwin",
			})
		case "/api/v1/pair":
			var req PairRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Code != "123456" {
				w.WriteHeader(401)
				_ = json.NewEncoder(w).Encode(map[string]string{"code": "invalid_code", "message": "expired"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "tok", "name": "Bowerbird", "deviceId": "dev-1"})
		case "/api/v1/items/x":
			if r.Header.Get("Authorization") != "Bearer tok" {
				w.WriteHeader(401)
				return
			}
			gotAuth = r.Header.Get("Authorization")
			_ = json.NewEncoder(w).Encode(ItemDetail{ID: "x", Name: "Cat"})
		}
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, DeviceName: "Phone", Platform: "android"})
	st, err := c.Status(context.Background())
	if err != nil || st.Name != "Lib" || !st.HasCapability("query") || st.Platform != "darwin" {
		t.Fatalf("Status = %+v, %v", st, err)
	}
	if _, err := c.Pair(context.Background(), "000000"); KindOf(err) != KindUnauthorized {
		t.Fatalf("bad pair kind = %v, err = %v", KindOf(err), err)
	}
	pr, err := c.Pair(context.Background(), "123456")
	if err != nil || pr.Token != "tok" {
		t.Fatalf("Pair = %+v, %v", pr, err)
	}
	c.SetSession(srv.URL, pr.Token)
	item, err := c.Item(context.Background(), "x")
	if err != nil || item.Name != "Cat" || gotAuth != "Bearer tok" {
		t.Fatalf("Item = %+v, %v, auth=%q", item, err, gotAuth)
	}
}

func TestPairAcceptsSuccessEnvelope(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "success",
			"code":   "OK",
			"data":   map[string]any{"token": "enveloped-token", "name": "Lib"},
		})
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL})
	pr, err := c.Pair(context.Background(), "123456")
	if err != nil || pr.Token != "enveloped-token" {
		t.Fatalf("Pair = %+v, %v", pr, err)
	}
}

func TestListPrefersQueryAndFallsBackToLegacy(t *testing.T) {
	queryCalls := 0
	legacyCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/query":
			queryCalls++
			w.WriteHeader(http.StatusNotFound)
		case "/api/v1/items":
			legacyCalls++
			_ = json.NewEncoder(w).Encode(ItemsPage{
				Total: 1,
				Items: []ItemSummary{{ID: "a", Name: "Alpha"}},
			})
		}
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Token: "t"})
	page, err := c.List(context.Background(), QuerySpec{Tag: "art"}, SortDesc, 0, 20)
	if err != nil {
		t.Fatalf("List fallback failed: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "a" {
		t.Fatalf("unexpected page: %+v", page)
	}
	if queryCalls != 1 || legacyCalls != 1 {
		t.Fatalf("expected 1 query + 1 legacy call, got %d/%d", queryCalls, legacyCalls)
	}
	if _, err := c.List(context.Background(), QuerySpec{Type: "image"}, SortDesc, 0, 20); !IsUnsupported(err) {
		t.Fatalf("expected unsupported error for type filter on legacy server, got %v", err)
	}
}

func TestDownloadAndUpload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/originals/item-1":
			w.Header().Set("Content-Length", "11")
			_, _ = w.Write([]byte("hello world"))
		case "/api/v1/upload":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				w.WriteHeader(400)
				return
			}
			_ = json.NewEncoder(w).Encode(UploadResult{Status: "success", Count: 1, Items: []ItemDetail{{ID: "up-1", Name: "up.png"}}})
		}
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Token: "tok"})
	dir := t.TempDir()
	dest := filepath.Join(dir, "out.txt")
	n, err := c.Download(context.Background(), "item-1", dest, nil)
	if err != nil || n != 11 {
		t.Fatalf("Download = %d, %v", n, err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != "hello world" {
		t.Fatalf("downloaded content = %q", string(got))
	}

	up, err := c.UploadToFolder(context.Background(), "up.png", strings.NewReader("png"), 3, "f-1")
	if err != nil || up.Count != 1 || up.Items[0].ID != "up-1" {
		t.Fatalf("UploadToFolder = %+v, %v", up, err)
	}
}

func TestDialWSAndEvents(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/ws" || r.URL.Query().Get("token") != "tok" {
			w.WriteHeader(401)
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"event":"library_changed","data":{"name":"Work"}}`))
		_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"event":"pairing_revoked"}`))
		time.Sleep(50 * time.Millisecond)
	}))
	defer srv.Close()

	c := New(Config{BaseURL: srv.URL, Token: "tok"})
	ws, err := c.DialWS(context.Background())
	if err != nil {
		t.Fatalf("DialWS: %v", err)
	}
	defer ws.Close()

	ev1, err := ws.Read(context.Background())
	if err != nil {
		t.Fatalf("Read 1: %v", err)
	}
	if name, ok := LibraryChanged(ev1); !ok || name != "Work" {
		t.Fatalf("LibraryChanged = %q, %v", name, ok)
	}
	ev2, err := ws.Read(context.Background())
	if err != nil {
		t.Fatalf("Read 2: %v", err)
	}
	if !Revoked(ev2) {
		t.Fatalf("expected Revoked=true, got %+v", ev2)
	}
}

func TestParsePairingPayload(t *testing.T) {
	rawJSON, _ := json.Marshal(PairingPayload{
		Type:  "bowerbird-pair",
		Hosts: []string{"192.168.1.10", "100.64.0.5"},
		Port:  17878,
		Code:  "654321",
		Name:  "Studio Mac",
	})
	uri := "bowerbird://pair?data=" + base64.URLEncoding.EncodeToString(rawJSON)
	p, err := ParsePairingPayload(uri)
	if err != nil {
		t.Fatalf("ParsePairingPayload(uri): %v", err)
	}
	if p.Code != "654321" || p.Port != 17878 || len(p.Hosts) != 2 {
		t.Fatalf("unexpected payload: %+v", p)
	}
	urls := p.CandidateURLs()
	if len(urls) != 2 || urls[0] != "http://192.168.1.10:17878" || urls[1] != "http://100.64.0.5:17878" {
		t.Fatalf("CandidateURLs = %v", urls)
	}

	direct, err := ParsePairingPayload("192.168.1.50:17878")
	if err != nil || len(direct.CandidateURLs()) != 1 || direct.CandidateURLs()[0] != "http://192.168.1.50:17878" {
		t.Fatalf("direct parse = %+v, %v", direct, err)
	}
	if _, err := ParsePairingPayload("bowerbird://other?data=abc"); err == nil {
		t.Fatal("expected error for unsupported scheme host")
	}
}

func TestProbePairingCandidates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Status{Name: "Reachable", Version: "1.2.0"})
	}))
	defer srv.Close()

	c := New(Config{})
	res, err := ProbePairingCandidates(context.Background(), c, []string{"http://127.0.0.1:1", srv.URL})
	if err != nil {
		t.Fatalf("ProbePairingCandidates: %v", err)
	}
	if res.BaseURL != srv.URL || res.Status.Name != "Reachable" {
		t.Fatalf("unexpected probe result: %+v", res)
	}
}

func TestPeerStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "peers.json")
	store, err := NewPeerStore(path)
	if err != nil {
		t.Fatalf("NewPeerStore: %v", err)
	}
	if err := store.Upsert(PeerRecord{ID: "p1", BaseURL: "http://10.0.0.1:17878", Name: "Mac", Token: "t1", LastUsedAt: 100}); err != nil {
		t.Fatalf("Upsert p1: %v", err)
	}
	if err := store.Upsert(PeerRecord{ID: "p2", BaseURL: "http://10.0.0.2:17878", Name: "Phone", Token: "t2", LastUsedAt: 200}); err != nil {
		t.Fatalf("Upsert p2: %v", err)
	}
	if err := store.SetActive("p2"); err != nil {
		t.Fatalf("SetActive: %v", err)
	}

	reloaded, err := NewPeerStore(path)
	if err != nil {
		t.Fatalf("reload NewPeerStore: %v", err)
	}
	list := reloaded.List()
	if len(list) != 2 || list[0].ID != "p2" || reloaded.ActiveID() != "p2" {
		t.Fatalf("reloaded = %+v, active=%q", list, reloaded.ActiveID())
	}
	if err := reloaded.Remove("p2"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if reloaded.ActiveID() != "" || len(reloaded.List()) != 1 {
		t.Fatalf("after remove: active=%q len=%d", reloaded.ActiveID(), len(reloaded.List()))
	}
}

func TestMemorySecureStoreAndDecodeServices(t *testing.T) {
	mem := NewMemorySecureStore()
	mem.Set("k", "v", func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	})
	mem.Get("k", func(v string, err error) {
		if err != nil || v != "v" {
			t.Fatalf("got %q, %v", v, err)
		}
	})
	mem.Delete("k", func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	})

	svcs := DecodeServices([]any{
		map[string]any{"name": "Zebra", "port": 17878, "hosts": []any{"192.168.1.2"}, "platform": "darwin"},
		map[string]any{"name": "Alpha", "port": 17878, "hosts": []any{"192.168.1.3"}, "platform": "android"},
	})
	if len(svcs) != 2 || svcs[0].Name != "Alpha" || svcs[1].Platform != "darwin" {
		t.Fatalf("DecodeServices = %+v", svcs)
	}
}
