package spacemap

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// FOFA 响应是 fields 顺序的二维数组：host,ip,port,domain,protocol,title,org,country,city,lastupdatetime
func TestFofaSearchNormalizesRows(t *testing.T) {
	var gotPath, gotAuth, gotQ string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotQ = r.URL.Query().Get("qbase64")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"error":false,"size":2,"results":[["example.com:443","1.2.3.4","443","example.com","https","Example","ACME","中国","杭州","2026-12-15"],["1.2.3.5:6379","1.2.3.5","6379","","redis","","RedisCorp","","",""]]}`))
	}))
	defer srv.Close()

	e := &Fofa{O: Options{Key: "k", Email: "e@example.com", BaseURL: srv.URL}}
	hosts, err := e.Search(context.Background(), `domain="example.com"`, 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if gotPath != "/api/v1/search/all" {
		t.Fatalf("path = %q", gotPath)
	}
	if !strings.HasPrefix(gotAuth, "Basic ") {
		t.Fatalf("basic auth missing")
	}
	dec, _ := base64.StdEncoding.DecodeString(gotQ)
	if string(dec) != `domain="example.com"` {
		t.Fatalf("query = %q", dec)
	}
	if len(hosts) != 2 || hosts[0].IP != "1.2.3.4" || hosts[1].Protocol != "redis" || hosts[0].Org != "ACME" {
		t.Fatalf("hosts = %+v", hosts)
	}
}

func TestFofaSearchErrorSurface(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"error":true,"errmsg":"F点不足"}`))
	}))
	defer srv.Close()
	e := &Fofa{O: Options{Key: "k", BaseURL: srv.URL}}
	_, err := e.Search(context.Background(), "x", 1)
	if err == nil || !strings.Contains(err.Error(), "F点不足") {
		t.Fatalf("err = %v", err)
	}
}

func TestEngineRequiresKey(t *testing.T) {
	e := &Shodan{O: Options{}}
	_, err := e.Search(context.Background(), "x", 1)
	if _, ok := err.(*ErrNotConfigured); !ok {
		t.Fatalf("want ErrNotConfigured, got %v", err)
	}
}

func TestQuakeSendsTokenHeader(t *testing.T) {
	var tok string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok = r.Header.Get("X-QuakeToken")
		_, _ = w.Write([]byte(`{"code":0,"data":[{"ip":"2.2.2.2","port":80,"service":{"name":"http","http":{"host":"a.com","title":"T"}},"location":{"country_cn":"中国","city_cn":"北京"},"organization":"O","time":"2026-12-15"}]}`))
	}))
	defer srv.Close()
	e := &Quake{O: Options{Key: "tok", BaseURL: srv.URL}}
	hosts, err := e.Search(context.Background(), `service:"redis"`, 5)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if tok != "tok" {
		t.Fatalf("token header = %q", tok)
	}
	if len(hosts) != 1 || hosts[0].IP != "2.2.2.2" || hosts[0].Title != "T" || hosts[0].Country != "中国" {
		t.Fatalf("hosts = %+v", hosts)
	}
}
