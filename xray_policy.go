package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

type northbitRoutingPolicy struct {
	SchemaVersion          int      `json:"schema_version"`
	DomainStrategy         string   `json:"domain_strategy"`
	APIInboundTag          string   `json:"api_inbound_tag"`
	APIOutboundTag         string   `json:"api_outbound_tag"`
	DirectOutboundTag      string   `json:"direct_outbound_tag"`
	ProxyOutboundTag       string   `json:"proxy_outbound_tag"`
	BlockOutboundTag       string   `json:"block_outbound_tag"`
	DefaultOutboundTag     string   `json:"default_outbound_tag"`
	BlockProtocols         []string `json:"block_protocols"`
	BlockDomainCategories  []string `json:"block_domain_categories"`
	BlockIPCategories      []string `json:"block_ip_categories"`
	RussiaDomainCategories []string `json:"russia_domain_categories"`
	RussiaIPCategories     []string `json:"russia_ip_categories"`
}

type xrayRoutingConfig struct {
	DomainStrategy string            `json:"domainStrategy"`
	Rules          []xrayRoutingRule `json:"rules"`
}

type xrayRoutingRule struct {
	Type        string   `json:"type"`
	InboundTag  []string `json:"inboundTag,omitempty"`
	Domain      []string `json:"domain,omitempty"`
	IP          []string `json:"ip,omitempty"`
	Protocol    []string `json:"protocol,omitempty"`
	Network     string   `json:"network,omitempty"`
	OutboundTag string   `json:"outboundTag"`
}

func compileXrayPolicy(path string, sites *routercommon.GeoSiteList, ips *routercommon.GeoIPList) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p northbitRoutingPolicy
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("Northbit routing policy: %w", err)
	}
	if p.SchemaVersion != 1 {
		return nil, fmt.Errorf("unsupported Northbit policy schema_version %d", p.SchemaVersion)
	}
	if p.DomainStrategy != "IPIfNonMatch" {
		return nil, fmt.Errorf("Northbit policy requires domain_strategy IPIfNonMatch")
	}

	for _, tag := range []string{
		p.APIOutboundTag, p.DirectOutboundTag, p.ProxyOutboundTag,
		p.BlockOutboundTag, p.DefaultOutboundTag,
	} {
		if !validTag(tag) {
			return nil, fmt.Errorf("invalid or empty Xray outbound tag %q", tag)
		}
	}
	if !validTag(p.APIInboundTag) {
		return nil, fmt.Errorf("invalid or empty Xray API inbound tag %q", p.APIInboundTag)
	}
	if p.DirectOutboundTag == p.ProxyOutboundTag ||
		p.DirectOutboundTag == p.BlockOutboundTag ||
		p.ProxyOutboundTag == p.BlockOutboundTag {
		return nil, fmt.Errorf("direct, proxy and block outbound tags must be different")
	}
	if p.DefaultOutboundTag != p.ProxyOutboundTag {
		return nil, fmt.Errorf("default_outbound_tag must equal proxy_outbound_tag to keep the RU-to-FI route fail-closed")
	}
	if len(p.BlockProtocols) == 0 || len(p.BlockDomainCategories) == 0 || len(p.BlockIPCategories) == 0 {
		return nil, fmt.Errorf("block_protocols, block_domain_categories and block_ip_categories must not be empty")
	}
	if len(p.RussiaDomainCategories) == 0 || len(p.RussiaIPCategories) == 0 {
		return nil, fmt.Errorf("Russian domain and IP category lists must not be empty")
	}

	domains := make(map[string]bool, len(sites.Entry))
	for _, entry := range sites.Entry {
		domains[strings.ToLower(entry.CountryCode)] = len(entry.Domain) > 0
	}
	networks := make(map[string]bool, len(ips.Entry))
	for _, entry := range ips.Entry {
		networks[strings.ToLower(entry.CountryCode)] = len(entry.Cidr) > 0
	}
	for _, tag := range []string{"routing-direct", "routing-proxy"} {
		if !domains[tag] {
			return nil, fmt.Errorf("missing or empty GeoSite category %q", tag)
		}
		if !networks[tag] {
			return nil, fmt.Errorf("missing or empty GeoIP category %q", tag)
		}
	}
	for _, tag := range p.BlockDomainCategories {
		if !validTag(tag) || !domains[strings.ToLower(tag)] {
			return nil, fmt.Errorf("missing or empty blocked GeoSite category %q", tag)
		}
	}
	for _, tag := range p.BlockIPCategories {
		if !validTag(tag) || !networks[strings.ToLower(tag)] {
			return nil, fmt.Errorf("missing or empty blocked GeoIP category %q", tag)
		}
	}
	for _, tag := range p.RussiaDomainCategories {
		if !validTag(tag) || !domains[strings.ToLower(tag)] {
			return nil, fmt.Errorf("missing or empty Russian GeoSite category %q", tag)
		}
	}
	for _, tag := range p.RussiaIPCategories {
		if !validTag(tag) || !networks[strings.ToLower(tag)] {
			return nil, fmt.Errorf("missing or empty Russian GeoIP category %q", tag)
		}
	}
	for _, protocol := range p.BlockProtocols {
		if !validTag(protocol) {
			return nil, fmt.Errorf("invalid blocked protocol %q", protocol)
		}
	}

	siteRefs := func(tags []string) []string {
		out := make([]string, 0, len(tags))
		for _, tag := range tags {
			out = append(out, "ext:northbit-geosite.dat:"+strings.ToLower(tag))
		}
		return out
	}
	ipRefs := func(tags []string) []string {
		out := make([]string, 0, len(tags))
		for _, tag := range tags {
			out = append(out, "ext:northbit-geoip.dat:"+strings.ToLower(tag))
		}
		return out
	}

	rules := []xrayRoutingRule{
		// Preserve the 3x-ui API route when this fragment replaces routing.
		{Type: "field", InboundTag: []string{p.APIInboundTag}, OutboundTag: p.APIOutboundTag},
		{Type: "field", Protocol: append([]string(nil), p.BlockProtocols...), OutboundTag: p.BlockOutboundTag},
		{Type: "field", Domain: siteRefs(p.BlockDomainCategories), OutboundTag: p.BlockOutboundTag},
		{Type: "field", IP: ipRefs(p.BlockIPCategories), OutboundTag: p.BlockOutboundTag},
		// Explicit direct domain exceptions precede proxy exceptions and IP lists.
		{Type: "field", Domain: []string{"ext:northbit-geosite.dat:routing-direct"}, OutboundTag: p.DirectOutboundTag},
		{Type: "field", Domain: []string{"ext:northbit-geosite.dat:routing-proxy"}, OutboundTag: p.ProxyOutboundTag},
		// Explicit proxy domains match before broad Russian service domains.
		{Type: "field", Domain: siteRefs(p.RussiaDomainCategories), OutboundTag: p.DirectOutboundTag},
		{Type: "field", IP: []string{"ext:northbit-geoip.dat:routing-direct"}, OutboundTag: p.DirectOutboundTag},
		{Type: "field", IP: []string{"ext:northbit-geoip.dat:routing-proxy"}, OutboundTag: p.ProxyOutboundTag},
		{Type: "field", IP: ipRefs(p.RussiaIPCategories), OutboundTag: p.DirectOutboundTag},
		// Explicit catch-all: unmatched TCP/UDP traffic always uses FI, never DIRECT.
		{Type: "field", Network: "tcp,udp", OutboundTag: p.DefaultOutboundTag},
	}
	out := xrayRoutingConfig{DomainStrategy: p.DomainStrategy, Rules: rules}
	encoded, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(encoded, '\n'), nil
}
