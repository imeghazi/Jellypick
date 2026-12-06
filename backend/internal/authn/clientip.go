package authn

import (
	"net"
	"net/http"
	"strings"

	"github.com/imeghazi/jellypick/backend/internal/config"
)

// forwardedFor is the header holding the original client address when the
// service runs behind a reverse proxy.
const forwardedFor = "X-Forwarded-For"

// ProxyPolicy decides when the forwarding headers describe the caller.
type ProxyPolicy struct {
	// Enabled turns on X-Forwarded-For handling at all.
	Enabled bool
	// Trusted lists the proxy networks. When it is set, the header is only read
	// from a peer inside it, and the proxies are skipped while walking the chain.
	// When it is empty the immediate peer is assumed to be the only proxy.
	Trusted []*net.IPNet
}

// ProxyPolicyFrom builds the policy from the configuration.
func ProxyPolicyFrom(cfg *config.Config) ProxyPolicy {
	return ProxyPolicy{Enabled: cfg.Server.TrustProxy, Trusted: cfg.Server.TrustedProxies}
}

// ClientIP resolves the address of the client behind a request.
//
// Without a trusted proxy the peer address of the connection is used, which is
// the only answer the client cannot forge. Behind a proxy the X-Forwarded-For
// chain is walked from the right: every proxy appends the address it received
// the request from, so the right-most entries are written by infrastructure
// while the left-most one is whatever the client chose to send. The first entry
// that is not itself a trusted proxy is the client.
func ClientIP(r *http.Request, policy ProxyPolicy) string {
	peer := peerAddress(r)
	if !policy.Enabled {
		return peer
	}
	if len(policy.Trusted) > 0 && !ipIn(peer, policy.Trusted) {
		// A peer that is not one of the proxies wrote the header itself.
		return peer
	}

	var entries []string
	for _, header := range r.Header.Values(forwardedFor) {
		for _, entry := range strings.Split(header, ",") {
			if trimmed := strings.TrimSpace(entry); trimmed != "" {
				entries = append(entries, trimmed)
			}
		}
	}
	if len(entries) == 0 {
		return peer
	}

	for index := len(entries) - 1; index >= 0; index-- {
		address := stripPort(entries[index])
		if net.ParseIP(address) == nil {
			// An unparseable hop cannot be trusted, nor can anything left of it.
			return peer
		}
		if len(policy.Trusted) > 0 && ipIn(address, policy.Trusted) {
			continue
		}
		return address
	}
	// Every hop is a proxy: the left-most one is the closest to the client.
	return stripPort(entries[0])
}

// peerAddress returns the host part of the connection peer.
func peerAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return host
}

// stripPort removes an optional port from a forwarded entry, including the
// bracketed IPv6 form.
func stripPort(entry string) string {
	if host, _, err := net.SplitHostPort(entry); err == nil {
		return host
	}
	return strings.Trim(entry, "[]")
}

// ipIn reports whether an address falls inside any of the networks. Unlike
// IPInNetworks, an empty list matches nothing.
func ipIn(address string, networks []*net.IPNet) bool {
	ip := net.ParseIP(address)
	if ip == nil {
		return false
	}
	for _, network := range networks {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

// IPInNetworks reports whether an address falls inside any of the given networks.
// An empty list means "no restriction".
func IPInNetworks(address string, networks []*net.IPNet) bool {
	if len(networks) == 0 {
		return true
	}
	return ipIn(address, networks)
}
