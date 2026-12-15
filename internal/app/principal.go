package app

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/prusa3d/prusa-connect/internal/transport/http/httpapi"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpfault"
)

// unauthenticated resolves every request to one subject.
//
// httpapi has no default for this: an unauthenticated server has to be chosen
// explicitly, in one place. This is that place, chosen when core.auth.issuer
// is empty. The subject is a configuration key, so an operator sets it and
// does not have to find it in the source. It is not a bypass. No credential
// check is skipped, because on this wiring there is no credential to check.
//
// It never reads a client-set header, so a caller cannot choose who they are.
// Any replacement must keep that property.
type unauthenticated struct {
	subject string
}

var _ httpapi.Principals = unauthenticated{}

// Principal returns the configured subject.
func (u unauthenticated) Principal(*http.Request) (string, error) { return u.subject, nil }

// Caller returns the configured subject, with no scope: there is no
// credential to carry one.
func (u unauthenticated) Caller(r *http.Request) (httpapi.Caller, error) {
	return httpapi.Unscoped(u.Principal(r))
}

// openHosts refuses a request served with no credential when the name it was
// sent to could be a DNS rebinding.
//
// A page on any web site can point a name it owns at this server's address.
// The browser then takes the page and this server for one origin, so no CORS
// or origin check stops the page, and in open mode it would read and write as
// the administrator. The rebound name is the attacker's, and the Host header
// carries it. A name no attacker can own passes: an address, a name of one
// label, and the names kept for a home or local network. Any other name passes
// once an allowed origin names it.
//
// It acts only while a request is served with no credential. A session cookie
// belongs to the real name, so a rebound name holds none.
type openHosts struct {
	httpapi.Principals

	open    func() bool
	origins interface{ Allows(origin string) bool }
}

// servedPrincipals is the resolver the API takes: the identity's own, behind
// openHosts on a deployment that can serve a request with no credential.
func (w identity) servedPrincipals(origins interface{ Allows(origin string) bool }) httpapi.Principals {
	if w.open == nil {
		return w.principals
	}

	return openHosts{Principals: w.principals, open: w.open, origins: origins}
}

// Principal refuses a rebindable name before it resolves the caller.
func (o openHosts) Principal(r *http.Request) (string, error) {
	if err := o.check(r); err != nil {
		return "", err
	}

	return o.Principals.Principal(r)
}

// Caller refuses a rebindable name before it resolves the caller.
func (o openHosts) Caller(r *http.Request) (httpapi.Caller, error) {
	if err := o.check(r); err != nil {
		return httpapi.Caller{}, err
	}

	return o.Principals.Caller(r)
}

func (o openHosts) check(r *http.Request) error {
	if !o.open() || unrebindable(r.Host) ||
		o.origins.Allows("http://"+r.Host) || o.origins.Allows("https://"+r.Host) {
		return nil
	}

	return httpfault.HostRefused(r.Host)
}

// localSuffixes are the names kept for a home or local network, which no
// registry hands out, so no attacker holds one. fritz.box is a router maker's
// own domain, which its routers answer on the home network.
var localSuffixes = []string{".local", ".localhost", ".internal", ".home.arpa", ".lan", ".home", ".fritz.box"}

// unrebindable reports whether a Host header names something no attacker's
// DNS answers for. An empty one is a client that is not a browser.
func unrebindable(hostport string) bool {
	host := hostport
	if name, _, err := net.SplitHostPort(hostport); err == nil {
		host = name
	}

	host = strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	if !strings.Contains(host, ".") {
		return true
	}

	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}

	for _, suffix := range localSuffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}

	return false
}
