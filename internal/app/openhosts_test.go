package app

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/app/config"
	"github.com/prusa3d/prusa-connect/internal/app/resource"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpfault"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// allowedOrigins is an allow-list that holds exactly the origins it names.
type allowedOrigins map[string]bool

func (a allowedOrigins) Allows(origin string) bool { return a[origin] }

// sentTo is a request addressed by host, as a browser addresses one.
func sentTo(host string) *http.Request {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/principal", nil)
	request.Host = host

	return request
}

// requireHostRefused holds err to the refusal a rebindable name gets.
func requireHostRefused(t *testing.T, err error) {
	t.Helper()

	refusal, ok := errors.AsType[*fault.Fault](err)
	require.True(t, ok, "want a fault, got %v", err)
	require.Equal(t, httpfault.CodeHostRefused(), refusal.Code())
}

// TestOnlyANameNoAttackerCanOwnIsUnrebindable is the line the guard draws. An
// address, a name of one label and the names kept for a home network cannot
// be pointed at this server from outside it. A public name can.
func TestOnlyANameNoAttackerCanOwnIsUnrebindable(t *testing.T) {
	t.Parallel()

	for _, host := range []string{
		"", "192.168.1.20", "192.168.1.20:8080", "[::1]:8080", "[fe80::1%25en0]:80", "localhost:8080",
		"prusa-connect", "prusa-connect:8080", "printers.local", "PRINTERS.LOCAL.", "farm.lan:8080",
		"connect.home.arpa", "connect.internal", "connect.fritz.box",
	} {
		require.True(t, unrebindable(host), "%q is a name no attacker owns", host)
	}

	for _, host := range []string{
		"rebind.attacker.example", "rebind.attacker.example:8080", "192.168.1.20.nip.io",
		"connect.example.com", "evilfritz.box", "local.attacker.example",
	} {
		require.False(t, unrebindable(host), "%q is a name an attacker can own", host)
	}
}

// TestOpenModeRefusesARebindableName is the attack: a page whose own name
// resolves to this server is same-origin with it, and open mode asks for no
// credential. The name it sent is the one thing that gives it away.
func TestOpenModeRefusesARebindableName(t *testing.T) {
	t.Parallel()

	who, err := buildIdentity(t.Context(), config.Default(), testHost(t), identityPlane{},
		newSetupMode(resource.SetupOpen), discard())
	require.NoError(t, err)

	principals := who.servedPrincipals(allowedOrigins{"https://printers.example.com": true})

	_, err = principals.Principal(sentTo("rebind.attacker.example:8080"))
	requireHostRefused(t, err)

	_, err = principals.Caller(sentTo("rebind.attacker.example:8080"))
	requireHostRefused(t, err)

	for _, host := range []string{"192.168.1.20:8080", "printers.local", "printers.example.com"} {
		resolved, resolveErr := principals.Principal(sentTo(host))
		require.NoError(t, resolveErr, "%q", host)
		require.Equal(t, "user:operator", resolved)
	}
}

// TestTheGuardFollowsTheFirstRunDecision is the install that records open
// while it runs. The guard reads the decision on every request, so it starts
// with the decision and needs no restart.
func TestTheGuardFollowsTheFirstRunDecision(t *testing.T) {
	t.Parallel()

	mode := newSetupMode("")

	who, err := buildIdentity(t.Context(), config.Default(), testHost(t), identityPlane{}, mode, discard())
	require.NoError(t, err)

	principals := who.servedPrincipals(allowedOrigins{})

	_, err = principals.Principal(sentTo("rebind.attacker.example"))
	refusal, ok := errors.AsType[*fault.Fault](err)
	require.False(t, ok && refusal.Code() == httpfault.CodeHostRefused(),
		"before a decision the credential store answers, and it refuses everybody")

	mode.set(resource.SetupOpen)

	_, err = principals.Principal(sentTo("rebind.attacker.example"))
	requireHostRefused(t, err)
}

// TestADeploymentWithAccountsNeverChecksTheName is why the guard is only on
// open mode: a session cookie belongs to the real name, so a rebound name
// carries none, and a name a person reaches the server by keeps working.
func TestADeploymentWithAccountsNeverChecksTheName(t *testing.T) {
	t.Parallel()

	who, err := buildIdentity(t.Context(), config.Default(), testHost(t), identityPlane{},
		newSetupMode(resource.SetupRequired), discard())
	require.NoError(t, err)
	require.Nil(t, who.open)
}
