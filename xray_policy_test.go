package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

func writeNBPolicy(t *testing.T, path string, p northbitRoutingPolicy) {
	t.Helper()
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
}

func validNBPolicy() northbitRoutingPolicy {
	return northbitRoutingPolicy{
		SchemaVersion: 1, DomainStrategy: "IPIfNonMatch",
		APIInboundTag: "api", APIOutboundTag: "api",
		DirectOutboundTag: "direct", ProxyOutboundTag: "fi-exit",
		BlockOutboundTag: "blocked", DefaultOutboundTag: "fi-exit",
		BlockProtocols: []string{"bittorrent"},
		BlockDomainCategories: []string{"private"}, BlockIPCategories: []string{"private"},
		RussiaDomainCategories: []string{"ru-services"},
		RussiaIPCategories: []string{"ru-country", "ru-services-v4", "ru-services-v6"},
	}
}

func testGeodata() (*routercommon.GeoSiteList, *routercommon.GeoIPList) {
	sites := &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
		{CountryCode: "ROUTING-DIRECT", Domain: []*routercommon.Domain{{Type: routercommon.Domain_RootDomain, Value: "direct.example"}}},
		{CountryCode: "ROUTING-PROXY", Domain: []*routercommon.Domain{{Type: routercommon.Domain_RootDomain, Value: "proxy.example"}}},
		{CountryCode: "PRIVATE", Domain: []*routercommon.Domain{{Type: routercommon.Domain_RootDomain, Value: "local"}}},
		{CountryCode: "RU-SERVICES", Domain: []*routercommon.Domain{{Type: routercommon.Domain_RootDomain, Value: "service.ru"}}},
	}}
	ips := &routercommon.GeoIPList{Entry: []*routercommon.GeoIP{
		{CountryCode: "ROUTING-DIRECT", Cidr: []*routercommon.CIDR{{Ip: []byte{192, 0, 2, 0}, Prefix: 24}}},
		{CountryCode: "ROUTING-PROXY", Cidr: []*routercommon.CIDR{{Ip: []byte{198, 51, 100, 0}, Prefix: 24}}},
		{CountryCode: "PRIVATE", Cidr: []*routercommon.CIDR{{Ip: []byte{10, 0, 0, 0}, Prefix: 8}}},
		{CountryCode: "RU-COUNTRY", Cidr: []*routercommon.CIDR{{Ip: []byte{203, 0, 113, 0}, Prefix: 24}}},
		{CountryCode: "RU-SERVICES-V4", Cidr: []*routercommon.CIDR{{Ip: []byte{203, 0, 114, 0}, Prefix: 24}}},
		{CountryCode: "RU-SERVICES-V6", Cidr: []*routercommon.CIDR{{Ip: []byte{0x20, 0x01, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, Prefix: 32}}},
	}}
	return sites, ips
}

func TestCompileXrayPolicyOrderAndFailClosed(t *testing.T) {
	sites, ips := testGeodata()
	path := filepath.Join(t.TempDir(), "northbit-routing.json")
	writeNBPolicy(t, path, validNBPolicy())
	data, err := compileXrayPolicy(path, sites, ips)
	if err != nil {
		t.Fatal(err)
	}
	var got xrayRoutingConfig
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.DomainStrategy != "IPIfNonMatch" {
		t.Fatalf("domainStrategy=%q", got.DomainStrategy)
	}
	if len(got.Rules) != 10 {
		t.Fatalf("expected 10 ordered rules, got %d", len(got.Rules))
	}
	want := []string{"api", "blocked", "blocked", "blocked", "direct", "fi-exit", "direct", "direct", "fi-exit", "direct"}
	for i, expected := range want {
		if got.Rules[i].OutboundTag != expected {
			t.Errorf("rule %d outbound=%q want %q", i, got.Rules[i].OutboundTag, expected)
		}
	}
	if got.Rules[0].InboundTag[0] != "api" {
		t.Fatal("3x-ui API route missing")
	}
	// Do not append a TCP/UDP catch-all: IPIfNonMatch needs the no-match
	// first pass in order to evaluate IP rules during its second pass.
	if got.Rules[len(got.Rules)-1].IP[0] != "ext:northbit-geoip.dat:ru-country" {
		t.Fatal("expected the final explicit rule to be the Russian IP list")
	}
	if got.Rules[4].Domain[0] != "ext:northbit-geosite.dat:routing-direct" ||
		got.Rules[5].Domain[0] != "ext:northbit-geosite.dat:routing-proxy" {
		t.Fatal("manual domain policy categories out of order")
	}
	if got.Rules[9].IP[0] != "ext:northbit-geoip.dat:ru-country" ||
		got.Rules[9].IP[2] != "ext:northbit-geoip.dat:ru-services-v6" {
		t.Fatal("Russian IP categories not exported")
	}
}

func TestCompileXrayPolicyRejectsUnsafeOrMissingInputs(t *testing.T) {
	sites, ips := testGeodata()
	tests := []struct {
		name string
		edit func(*northbitRoutingPolicy)
	}{
		{"default cannot be direct", func(p *northbitRoutingPolicy) { p.DefaultOutboundTag = "direct" }},
		{"missing RU domain", func(p *northbitRoutingPolicy) { p.RussiaDomainCategories = []string{"not-present"} }},
		{"missing private IP", func(p *northbitRoutingPolicy) { p.BlockIPCategories = []string{"not-present"} }},
		{"invalid protocol", func(p *northbitRoutingPolicy) { p.BlockProtocols = []string{"not a protocol"} }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			policy := validNBPolicy()
			test.edit(&policy)
			path := filepath.Join(t.TempDir(), "northbit-routing.json")
			writeNBPolicy(t, path, policy)
			if _, err := compileXrayPolicy(path, sites, ips); err == nil {
				t.Fatal("unsafe or incomplete policy accepted")
			}
		})
	}
}
