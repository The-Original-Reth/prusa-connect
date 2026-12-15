package resource_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/app/resource"
	"github.com/prusa3d/prusa-connect/internal/authz"
	"github.com/prusa3d/prusa-connect/internal/kernel/ref"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpapi"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpfault"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// A module installed without approval that is switched off, and whether it
// was approved. An approved one records what its install granted.
func unapprovedOverlay(approved bool) string {
	asked := ""
	if approved {
		asked = `, "asked": {}`
	}

	return `{
  "version": 1,
  "instances": [
    {"kind": "asset", "name": "spools", "type": "com.github.aux.acme.spools/spools",
     "enabled": false, "required": false, "runtime": "asset",
     "asset": {"path": "/var/lib/prusa/modules/spools/ui", "checksum": "sha256:` + strings.Repeat("a", 64) + `"},
     "module": {"version": "1.4.0"` + asked + `}}
  ]
}
`
}

// grant writes one tuple into the harness's graph.
func grant(t *testing.T, h *harness, typ authz.Type, id string, relation authz.Relation, subject string) {
	t.Helper()

	object, err := authz.NewObject(typ, id)
	require.NoError(t, err)

	who, err := authz.ParseSubject(subject)
	require.NoError(t, err)

	tuple, err := authz.NewTuple(object, relation, who)
	require.NoError(t, err)
	require.NoError(t, h.graph.Write(t.Context(), tuple))
}

// switchOn writes the module's own spec back with enabled set, as the
// caller.
func switchOn(t *testing.T, h *harness, principal string) error {
	t.Helper()

	instance := mustRef(t, ref.KindAsset, "spools")

	read, err := h.get(instance)
	require.NoError(t, err)

	on := read.ResourceSpec
	on.Enabled = true

	_, err = h.store.Apply(t.Context(), principal, instance, on,
		httpapi.Precondition{IfMatch: []string{h.version()}})

	return err
}

// stillOff holds the stored declaration to off.
func stillOff(t *testing.T, h *harness) {
	t.Helper()

	doc, err := resource.Load(h.paths)
	require.NoError(t, err)

	declared, found := doc.Find(mustRef(t, ref.KindAsset, "spools"))
	require.True(t, found)
	require.False(t, declared.Spec.Enabled, "the refused switch was written")
}

// Switching on a module nobody approved runs code no administrator approved,
// so a manager of its kind who is no organization administrator is refused
// and nothing is written.
func TestAKindManagerCannotSwitchOnAModuleNobodyApproved(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.writeOverlayByHand(unapprovedOverlay(false))
	require.NoError(t, h.store.Reload(t.Context()))
	grant(t, h, authz.TypeResourceKind, "asset", authz.RelManager, "user:kind-manager")

	err := switchOn(t, h, "user:kind-manager")

	require.True(t, fault.HasCode(err, authz.CodeAccessDenied()), "want ACCESS_DENIED, got %v", err)
	require.Contains(t, err.Error(), "nobody approved")
	stillOff(t, h)
}

// The admin role reaches a person through a group as it does directly.
func TestAnOrganizationAdminThroughAGroupSwitchesOnAModuleNobodyApproved(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.writeOverlayByHand(unapprovedOverlay(false))
	require.NoError(t, h.store.Reload(t.Context()))
	grant(t, h, authz.TypeGroup, "admins", authz.RelMember, "user:grouped")
	grant(t, h, authz.TypeOrg, "local", authz.RelAdmin, "group:admins#member")

	require.NoError(t, switchOn(t, h, "user:grouped"))
}

// A module an administrator approved is switched on by the manager of its
// kind, as before.
func TestAKindManagerSwitchesOnAnApprovedModule(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.writeOverlayByHand(unapprovedOverlay(true))
	require.NoError(t, h.store.Reload(t.Context()))
	grant(t, h, authz.TypeResourceKind, "asset", authz.RelManager, "user:kind-manager")

	require.NoError(t, switchOn(t, h, "user:kind-manager"))
}

// A store that names no organization cannot say who administers it, so it
// lets nobody switch on a module nobody approved.
func TestAStoreWithNoOrganizationSwitchesOnNoModuleNobodyApproved(t *testing.T) {
	t.Parallel()

	h := newHarness(t, func(cfg *resource.Config) { cfg.Org = "" })
	h.writeOverlayByHand(unapprovedOverlay(false))
	require.NoError(t, h.store.Reload(t.Context()))

	err := switchOn(t, h, owner)

	require.True(t, fault.HasCode(err, httpfault.Unexpected("").Code()), "want UNEXPECTED, got %v", err)
	stillOff(t, h)
}

// failingAdmins is the graph failing the one read that says who administers
// the organization, which is what an unreachable database looks like.
type failingAdmins struct {
	resource.Graph
}

func (failingAdmins) Grants(context.Context, authz.Subject, authz.Object) ([]authz.Tuple, error) {
	return nil, errors.New("the grants could not be read")
}

// A graph that cannot say who administers the organization lets nobody
// switch on a module nobody approved.
func TestAGraphThatCannotAnswerSwitchesOnNoModuleNobodyApproved(t *testing.T) {
	t.Parallel()

	h := newHarness(t, func(cfg *resource.Config) {
		cfg.Graph = failingAdmins{Graph: cfg.Graph}
	})
	h.writeOverlayByHand(unapprovedOverlay(false))
	require.NoError(t, h.store.Reload(t.Context()))

	err := switchOn(t, h, owner)

	require.True(t, fault.HasCode(err, httpfault.Unexpected("").Code()), "want UNEXPECTED, got %v", err)
	stillOff(t, h)
}

// The rule guards the switch. A module nobody approved that is already on, as
// one switched on before the rule was, stays on, and the manager of its kind
// still saves its settings.
func TestAKindManagerKeepsAModuleAlreadySwitchedOn(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.writeOverlayByHand(strings.Replace(unapprovedOverlay(false), `"enabled": false`, `"enabled": true`, 1))
	require.NoError(t, h.store.Reload(t.Context()))
	grant(t, h, authz.TypeResourceKind, "asset", authz.RelManager, "user:kind-manager")

	require.NoError(t, switchOn(t, h, "user:kind-manager"))
}
