package db

import (
	"net"
	"testing"
)

func TestScopeBaselineS0OnlyOperatorDomains(t *testing.T) {
	if (scopeBaseline{hasCompany: true}).allowsDomain("cdn.thirdparty.net") {
		t.Fatal("company-only baseline must not allow arbitrary domains")
	}
	if (scopeBaseline{}).allowsDomain("example.com") {
		t.Fatal("empty baseline must deny auto domains")
	}
	b := scopeBaseline{domains: []string{"example.com"}}
	if !b.allowsDomain("api.example.com") || !b.allowsDomain("example.com") {
		t.Fatal("approved root must allow itself and subdomains")
	}
	if b.allowsDomain("other.com") {
		t.Fatal("unrelated domain must be denied")
	}
}

func TestScopeBaselineS0NoNetsDeniesIP(t *testing.T) {
	if (scopeBaseline{}).allowsIP("198.51.100.9") {
		t.Fatal("no CIDR baseline must deny auto IP")
	}
	_, n, _ := net.ParseCIDR("198.51.100.0/24")
	b := scopeBaseline{nets: []*net.IPNet{n}}
	if !b.allowsIP("198.51.100.9") {
		t.Fatal("approved CIDR must allow contained IP")
	}
	if b.allowsIP("203.0.113.9") {
		t.Fatal("IP outside CIDR must be denied")
	}
}

func TestAddAgentScopeRejectsDangerousScope(t *testing.T) {
	s := &AssetStore{}
	cases := []struct{ kind, value string }{
		{"root_domain", "com"},
		{"root_domain", "co.uk"},
		{"subdomain", "github.io"},
		{"cidr", "0.0.0.0/0"},
		{"cidr", "203.0.113.0/8"},
		{"cidr", "10.0.0.0/7"},
		{"cidr", "2001:db8::/16"},
	}
	for _, c := range cases {
		if _, err := s.AddAgentScope(1, c.kind, c.value, "test", "agent"); err == nil {
			t.Fatalf("%s %q should be rejected", c.kind, c.value)
		}
	}
}
