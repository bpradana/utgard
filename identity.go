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
		return fmt.Errorf("OnHit requires WithClientID or WithTrustedProxies")
	}

	if e.ipv4 < 1 || e.ipv4 > 32 || e.ipv6 < 1 || e.ipv6 > 128 {
		return fmt.Errorf("invalid IP prefixes")
	}

	for _, s := range e.proxies {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			addr, err := netip.ParseAddr(s)
			if err != nil {
				return err
			}

			addr = addr.Unmap()
			p = netip.PrefixFrom(addr, addr.BitLen())
		}

		if !p.IsValid() || p.Bits() == 0 || p.Addr().Is4In6() {
			return fmt.Errorf("invalid trusted proxy %q", s)
		}

		e.trusted = append(e.trusted, p.Masked())
	}

	return nil
}

func (e *Engine) proxy(ip netip.Addr) bool {
	return slices.ContainsFunc(e.trusted, func(p netip.Prefix) bool { return p.Contains(ip) })
}

func (e *Engine) identity(ctx context.Context, m Metadata) (id string) {
	defer func() {
		if recover() != nil {
			id = ""
		}
	}()

	id = m.ClientID
	if e.resolve != nil {
		id = e.resolve(ctx, m)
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

	if e.hit != nil && len(e.trusted) == 0 {
		return ""
	}

	ip, err := netip.ParseAddr(m.PeerIP)
	if err != nil {
		return ""
	}

	ip = ip.Unmap()
	if e.hit != nil && !e.proxy(ip) {
		return ""
	}

	if e.proxy(ip) {
		if m.Header == nil {
			return ""
		}

		chain := m.Header("X-Forwarded-For")
		if len(chain) > 2048 || strings.Count(chain, ",") >= 32 {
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
	}

	return e.network(ip)
}

func (e *Engine) network(ip netip.Addr) string {
	ip = ip.Unmap()

	bits := e.ipv6
	if ip.Is4() {
		bits = e.ipv4
	}

	return enc.EncodeToString(sign(e.secret, "peer/"+netip.PrefixFrom(ip, bits).Masked().String()))
}
