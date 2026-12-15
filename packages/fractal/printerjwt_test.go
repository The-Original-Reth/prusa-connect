package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/prusa3d/fractal-link/internal/testport"

	"github.com/prusa3d/prusa-connect/sdk/deviceapi"
	"github.com/prusa3d/prusa-connect/sdk/fractal/shadow"
)

// authority is the party that signs the join tokens of a network, with the
// address a server reads its public key at.
type authority struct {
	key *rsa.PrivateKey
	url string
}

const authorityKey = "authority-1"

// newAuthority makes a signing key and serves its public half as a key
// document, the way accept.jwks_url reads it.
func newAuthority(t *testing.T) authority {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("make the key of the authority: %v", err)
	}

	enc := base64.RawURLEncoding
	document, err := json.Marshal(map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "kid": authorityKey, "alg": "RS256", "use": "sig",
		"n": enc.EncodeToString(key.N.Bytes()),
		"e": enc.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
	}}})
	if err != nil {
		t.Fatalf("encode the key document: %v", err)
	}

	served := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(document)
	}))
	t.Cleanup(served.Close)

	return authority{key: key, url: served.URL}
}

// token signs a join token for one node under one parent, valid for an hour.
func (a authority) token(t *testing.T, node, parent string) string {
	t.Helper()

	enc := base64.RawURLEncoding

	header, err := json.Marshal(map[string]string{"alg": "RS256", "kid": authorityKey})
	if err != nil {
		t.Fatalf("encode the header of the token: %v", err)
	}

	claims, err := json.Marshal(map[string]any{
		"nodeId": node, "parentPath": parent, "exp": time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("encode the claims of the token: %v", err)
	}

	input := enc.EncodeToString(header) + "." + enc.EncodeToString(claims)
	digest := sha256.Sum256([]byte(input))

	signature, err := rsa.SignPKCS1v15(rand.Reader, a.key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("sign the token: %v", err)
	}

	return input + "." + enc.EncodeToString(signature)
}

// twoMachines is a host with two printers. It takes no command.
type twoMachines struct{ devices []deviceapi.Device }

func (m twoMachines) List(context.Context, deviceapi.ListParams) (deviceapi.Page, error) {
	return deviceapi.Page{Items: m.devices, Total: len(m.devices), Limit: len(m.devices)}, nil
}

func (m twoMachines) Get(_ context.Context, params deviceapi.GetParams) (deviceapi.Device, error) {
	for _, one := range m.devices {
		if one.ID == params.ID {
			return one, nil
		}
	}

	return deviceapi.Device{}, deviceapi.ErrNoDevice
}

func (twoMachines) Command(context.Context, deviceapi.CommandParams) (deviceapi.Result, error) {
	return deviceapi.Result{}, deviceapi.ErrNoDevice
}

func (twoMachines) Print(context.Context, deviceapi.PrintParams) (deviceapi.Started, error) {
	return deviceapi.Started{}, deviceapi.ErrNoDevice
}

// TestAServerThatChecksTokensTakesThePrinterWithOne: a server whose
// accept.verification is jwt checks a signed token for the node of its own
// printer too. Over the real transport, the printer whose token is in
// printers.join_credentials joins and is read at the server. The printer with
// no token has no node.
func TestAServerThatChecksTokensTakesThePrinterWithOne(t *testing.T) {
	if testing.Short() {
		t.Skip("this test starts two NATS servers and joins one to the other")
	}

	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	const withToken, without = "5f0c7a2e-6b1d-4c3a-9e8f-2a4b6c8d0e1f", "0a29c74c-4984-4515-8267-d12b993a5373"

	signs := newAuthority(t)
	client, leaf := testport.Free(t), testport.Free(t)

	record := fmt.Sprintf(`{
		"node_id": "hq",
		"data_dir": %q,
		"dedup_window": "1m",
		"heartbeat_interval": "100ms",
		"max_heartbeat_interval": "200ms",
		"poll_interval": "50ms",
		"accept": {
			"advertise": "nats://127.0.0.1:%d",
			"client_listen": "127.0.0.1:%d",
			"leaf_listen": "127.0.0.1:%d",
			"verification": "jwt",
			"jwks_url": %q
		},
		"printers": {"join_credentials": {%q: %q}},
		"shadow": {"patterns": ["*"]},
		"flush_interval": "50ms"
	}`, t.TempDir(), leaf, client, leaf, signs.url, withToken, signs.token(t, withToken, "hq"))

	first, second := newMachine().device, newMachine().device
	first.ID, second.ID = withToken, without

	hq := started(ctx, t, record, twoMachines{devices: []deviceapi.Device{first, second}})

	awaitShadow(t, hq, shadow.Key{Node: "hq/" + withToken, Interface: "Printer1", Instance: "1"})

	type outcome struct {
		WithToken string
		Without   string
		Admitted  []string
	}

	got := outcome{
		WithToken: string(connectedBelow(hq, withToken)),
		Without:   string(connectedBelow(hq, without)),
	}
	for _, one := range hq.binding.Status().Nodes {
		got.Admitted = append(got.Admitted, string(one.ID))
	}

	want := outcome{WithToken: "hq/" + withToken, Admitted: []string{withToken}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the printers of a server that checks tokens ended as %+v, want %+v", got, want)
	}
}
