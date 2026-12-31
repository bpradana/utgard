package utgard

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

// WithTrustedProxies accepts literal proxy addresses and CIDRs.
func WithTrustedProxies(peers ...string) Option {
	return func(e *Engine) { e.proxies = slices.Clone(peers) }
}

// WithIPPrefixes controls network grouping for IP identities.
func WithIPPrefixes(v4, v6 int) Option { return func(e *Engine) { e.ipv4 = v4; e.ipv6 = v6 } }

func (e *Engine) configureIdentity() error {
	if e.hit != nil && e.resolve == nil && len(e.proxies) == 0 {
		return configError("OnHit requires WithClientID or WithTrustedProxies")
	}

	if e.ipv4 < 1 || e.ipv4 > 32 || e.ipv6 < 1 || e.ipv6 > 128 {
		return configError("invalid IP prefixes")
	}

	return e.trustProxies()
}

func (e *Engine) proxy(ip netip.Addr) bool {
	return slices.ContainsFunc(e.trusted, func(p netip.Prefix) bool { return p.Contains(ip) })
}

func (e *Engine) identity(ctx context.Context, metadata Metadata) string {
	var id string

	defer recoverCallback()

	id = metadata.ClientID
	if e.resolve != nil {
		id = e.resolve(ctx, metadata)
	}

	if len(id) > 128 || strings.ContainsAny(id, "\r\n") {
		return ""
	}

	if id != "" {
		ip, err := netip.ParseAddr(id)
		if err != nil {
			return strings.Clone(id)
		}

		return e.network(ip)
	}

	return e.peer(metadata)
}

func (e *Engine) network(ip netip.Addr) string {
	ip = ip.Unmap()

	bits := e.ipv6
	if ip.Is4() {
		bits = e.ipv4
	}

	return enc().EncodeToString(sign(e.secret, "peer/"+netip.PrefixFrom(ip, bits).Masked().String()))
}

func (e *Engine) trustProxies() error {
	for _, address := range e.proxies {
		prefix, err := netip.ParsePrefix(address)
		if err != nil {
			addr, err := netip.ParseAddr(address)
			if err != nil {
				return fmt.Errorf("trusted proxy: %w", err)
			}

			addr = addr.Unmap()
			prefix = netip.PrefixFrom(addr, addr.BitLen())
		}

		if !validProxy(prefix) {
			return fmt.Errorf("%w %q", configError("invalid trusted proxy"), address)
		}

		e.trusted = append(e.trusted, prefix.Masked())
	}

	return nil
}

func (e *Engine) peer(metadata Metadata) string {
	if e.hit != nil && len(e.trusted) == 0 {
		return ""
	}

	ip, err := netip.ParseAddr(metadata.PeerIP)
	if err != nil {
		return ""
	}

	ip = ip.Unmap()
	if e.hit != nil && !e.proxy(ip) {
		return ""
	}

	if e.proxy(ip) {
		return e.forwardedPeer(ip, metadata)
	}

	return e.network(ip)
}

func (e *Engine) forwardedPeer(ip netip.Addr, metadata Metadata) string {
	var err error

	if metadata.Header == nil {
		return ""
	}

	chain := metadata.Header("X-Forwarded-For")
	if !validChain(chain) {
		return ""
	}

	hops := strings.Split(chain, ",")
	for i := len(hops) - 1; i >= 0 && e.proxy(ip); i-- {
		ip, err = netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil || ip.Zone() != "" {
			return ""
		}

		ip = ip.Unmap()
	}

	if e.proxy(ip) {
		return ""
	}

	return e.network(ip)
}

func validProxy(prefix netip.Prefix) bool {
	return prefix.IsValid() && prefix.Bits() != 0 && !prefix.Addr().Is4In6()
}

func validChain(chain string) bool { return len(chain) <= 2048 && strings.Count(chain, ",") < 32 }
