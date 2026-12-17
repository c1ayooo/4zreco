package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizeFOFABase(t *testing.T) {
	cases := map[string]string{
		"":                                            "https://fofa.info/api/v1/search/all",
		"https://fofa.info":                           "https://fofa.info/api/v1/search/all",
		"https://fofa.info/":                          "https://fofa.info/api/v1/search/all",
		"https://fofa.info/api/v1":                    "https://fofa.info/api/v1/search/all",
		"https://fofa.info/api/v1/":                   "https://fofa.info/api/v1/search/all",
		"https://fofa.info/api/v1/search/all":         "https://fofa.info/api/v1/search/all",
		"relay.example.com":                           "https://relay.example.com/api/v1/search/all",
		"https://relay.example.com/ds":                "https://relay.example.com/ds/api/v1/search/all",
		"https://relay.example.com/ds/api/v1/":        "https://relay.example.com/ds/api/v1/search/all",
		"https://relay.example.com/api/v1/search/all": "https://relay.example.com/api/v1/search/all",
	}
	for in, want := range cases {
		got, err := normalizeFOFABase(in)
		if err != nil || got != want {
			t.Errorf("normalizeFOFABase(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := normalizeFOFABase("ftp://bad.example"); err == nil {
		t.Fatal("non-http scheme should be rejected")
	}
}

func TestSplitFOFAKeysDedupes(t *testing.T) {
	got := splitFOFAKeys("k1\nk2, k1; k3")
	if len(got) != 3 || got[0] != "k1" || got[1] != "k2" || got[2] != "k3" {
		t.Fatalf("unexpected keys: %#v", got)
	}
}

func TestTestFOFAConfigProbe(t *testing.T) {
	var gotPath, gotKey, gotEmail, gotQuery string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.URL.Query().Get("key")
		gotEmail = r.URL.Query().Get("email")
		gotQuery = r.URL.Query().Get("qbase64")
		_, _ = w.Write([]byte(`{"error":false,"results":[["example.com","93.184.216.34","80"]],"size":1}`))
	}))
	defer fake.Close()

	s := &Server{}
	body := fmt.Sprintf(`{"base_url":%q,"email":"ops@example.com","key":"k1","keys":"k1\nk2"}`, fake.URL)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/fofa/test", strings.NewReader(body))
	s.testFOFAConfig(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true {
		t.Fatalf("expected ok=true, got %#v", out)
	}
	if gotPath != "/api/v1/search/all" || gotKey != "k1" || gotEmail != "ops@example.com" || gotQuery == "" {
		t.Fatalf("unexpected probe request path=%q key=%q email=%q query=%q", gotPath, gotKey, gotEmail, gotQuery)
	}
}

func TestTestFOFAConfigFallsBackToKeyOnlyAccount(t *testing.T) {
	var calls []string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Query().Get("key")
		email := r.URL.Query().Get("email")
		calls = append(calls, key+"|"+email)
		if key == "bad" {
			_, _ = w.Write([]byte(`{"error":true,"message":"[-1] key invalid"}`))
			return
		}
		if email != "" {
			t.Errorf("key-only account must not send email, got %q", email)
		}
		_, _ = w.Write([]byte(`{"error":false,"results":[["example.com"]],"size":1}`))
	}))
	defer fake.Close()

	s := &Server{}
	body := fmt.Sprintf(`{"base_url":%q,"email":"ops@example.com","key":"bad","keys":"good1,good2"}`, fake.URL)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/fofa/test", strings.NewReader(body))
	s.testFOFAConfig(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true || out["account"] != "key1" || out["accounts_tried"] != float64(2) {
		t.Fatalf("unexpected response: %#v", out)
	}
	if len(calls) != 2 || calls[0] != "bad|ops@example.com" || calls[1] != "good1|" {
		t.Fatalf("unexpected calls: %#v", calls)
	}
}

func TestNormalizeFOFATestKeysPrimaryFromKeys(t *testing.T) {
	base, accounts, err := normalizeFOFATestKeys(&fofaTestReq{BaseURL: "https://fofa.info", Email: "a@example.com", Keys: "k1\nk2"})
	if err != nil || base == "" {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(accounts) != 2 || accounts[0].Key != "k1" || accounts[0].Email != "a@example.com" || accounts[1].Key != "k2" || accounts[1].Email != "" {
		t.Fatalf("unexpected accounts: %#v", accounts)
	}
}
