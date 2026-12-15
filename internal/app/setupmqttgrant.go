package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/prusa3d/prusa-connect/internal/app/resource"
	"github.com/prusa3d/prusa-connect/internal/authz"
	"github.com/prusa3d/prusa-connect/internal/kernel/ref"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpapi"
)

// grantMQTTRead lets the sink the wizard declared read every printer, as the
// organization's viewer. It writes what an administrator's call to
// POST /api/v1/grants/org/local writes, and no more: the same relation a sink
// is accepted at on the organization.
//
// A sink holds nothing until it is granted, so without this it connects and
// sends only that the server is online. It runs only after the sink was newly
// declared, and only when the person said yes in the wizard.
//
// A grant that is not written does not stop the start, as a broker that is down
// does not. The server works, and the sink sends nothing. That is said in the
// log, with the call that gives it.
func (f *firstRun) grantMQTTRead(ctx context.Context, instance ref.Ref, broker *pendingMQTT) {
	if !broker.ReadPrinters {
		return
	}

	if err := f.writeSinkViewer(ctx, instance); err != nil {
		f.logMQTTNotGranted(ctx, instance, "the grant could not be written", err.Error())

		return
	}

	f.logger.InfoContext(ctx, "the MQTT sink may read every printer, because you allowed it in the wizard",
		"grant", "org:"+bootstrapOrg+"#viewer@"+sinkPrincipal(instance))
}

// settleKeptSink is what the wizard does about a sink that was declared before
// this run, which it leaves as it is.
//
// The start goes round twice when a step after the sink fails: the rollback
// keeps the sink and its grant, and the wizard asks again. So the answer of the
// retry may differ from the first. If the person now leaves the box clear, or
// switches MQTT off, or names another broker than the one the kept sink points
// at, and the sink is one the wizard's own earlier try wrote (it is in the
// overlay, and the first run is still pending, so nobody else has had the
// time), the grant it wrote goes too. Otherwise the summary says "No printer"
// or shows the new broker, and the sink goes on reading every printer for the
// old one.
//
// A sink from the operator's file is never touched. If the box is ticked and it
// holds no grant, the log says so, because the wizard grants only a sink it
// declares: one declared before may point at another broker, or have been left
// ungranted on purpose.
func (f *firstRun) settleKeptSink(
	ctx context.Context, instance ref.Ref, existing httpapi.ResourceInstance, broker *pendingMQTT,
) {
	held := f.sinkHoldsViewer(ctx, instance)
	allowed := broker != nil && broker.ReadPrinters
	own := resource.Source(existing.Source) == resource.SourceOverlay
	keptURL := keptSinkURL(existing)
	moved := allowed && keptURL != broker.URL

	switch {
	case allowed && !held:
		f.logMQTTNotGranted(ctx, instance,
			"the sink was already declared, and the wizard grants only one it declares", "")
	case held && own && moved:
		f.logger.WarnContext(ctx, "the retry names another broker, and the MQTT sink the first try declared keeps "+
			"pointing at the first one, so the wizard takes back its grant to read the printers. "+
			"Kept: "+keptURL+". Named now: "+broker.URL+". If the grant stays, withdraw it with "+
			deleteSinkViewer(instance))
		f.withdrawSinkViewer(ctx, instance, "the retry names another broker")
	case held && own && !allowed:
		f.withdrawSinkViewer(ctx, instance, "you did not allow it this time")
	}
}

// keptSinkURL is the broker a declared sink points at, or "" when its settings
// name none.
func keptSinkURL(existing httpapi.ResourceInstance) string {
	var settings struct {
		URL string `json:"url"`
	}

	if err := json.Unmarshal(existing.Config, &settings); err != nil {
		return ""
	}

	return settings.URL
}

// withdrawSinkViewer takes back the grant an earlier try of the wizard wrote
// for a sink that must not go on reading the printers. why says what changed
// in the retry.
func (f *firstRun) withdrawSinkViewer(ctx context.Context, instance ref.Ref, why string) {
	who, grant, err := f.sinkViewer(instance)
	if err == nil {
		err = f.grants.WithdrawGrant(ctx, who, grant)
	}

	if err != nil {
		f.logger.WarnContext(ctx, "the MQTT sink still reads the printers: an earlier try of the wizard granted it, "+
			why+", and the grant could not be withdrawn. To withdraw it: "+
			deleteSinkViewer(instance), "error", err.Error())

		return
	}

	f.logger.InfoContext(ctx, "the MQTT sink no longer reads the printers: an earlier try of the wizard granted it, "+
		why, "grant", grant.String())
}

// deleteSinkViewer is the call that takes the sink's grant back.
func deleteSinkViewer(instance ref.Ref) string {
	return "DELETE /api/v1/grants/org/" + bootstrapOrg + "?relation=viewer&subject=" + sinkPrincipal(instance)
}

// sinkHoldsViewer reports whether the grant is written. A graph that cannot be
// read says no, so the person is told rather than left to find out.
func (f *firstRun) sinkHoldsViewer(ctx context.Context, instance ref.Ref) bool {
	who, grant, err := f.sinkViewer(instance)
	if err != nil || f.grants == nil {
		return false
	}

	held, err := f.grants.Grants(ctx, who, grant.Object())
	if err != nil {
		return false
	}

	return slices.ContainsFunc(held, func(have authz.Tuple) bool { return have == grant })
}

// logMQTTNotGranted says the person allowed the sink to read the printers and
// it holds no grant, with why, and the call that gives it. A sink that sends
// nothing and says nothing leaves the person no way to find out why.
func (f *firstRun) logMQTTNotGranted(ctx context.Context, instance ref.Ref, why, cause string) {
	args := []any{"why", why}
	if cause != "" {
		args = append(args, "error", cause)
	}

	f.logger.WarnContext(ctx, "you allowed the MQTT sink to read the printers, and it holds no grant, so it sends "+
		"nothing about them until an administrator grants it: POST /api/v1/grants/org/"+bootstrapOrg+
		` with {"relation":"viewer","subject":"`+sinkPrincipal(instance)+`"}`, args...)
}

// sinkViewer names the principal the wizard writes as and the one grant.
func (f *firstRun) sinkViewer(instance ref.Ref) (authz.Subject, authz.Tuple, error) {
	var none authz.Tuple

	who, err := authz.ParseSubject(f.principal)
	if err != nil {
		return authz.Subject{}, none, fmt.Errorf("name the principal the wizard writes as: %w", err)
	}

	sink, err := authz.ParseSubject(sinkPrincipal(instance))
	if err != nil {
		return authz.Subject{}, none, fmt.Errorf("name the sink in the authorization graph: %w", err)
	}

	org, err := authz.NewObject(authz.TypeOrg, bootstrapOrg)
	if err != nil {
		return authz.Subject{}, none, fmt.Errorf("name the organization in the authorization graph: %w", err)
	}

	grant, err := authz.NewTuple(org, authz.RelViewer, sink)
	if err != nil {
		return authz.Subject{}, none, fmt.Errorf("build the grant: %w", err)
	}

	return who, grant, nil
}

// writeSinkViewer writes the one grant, as the principal the wizard's writes are
// made as.
func (f *firstRun) writeSinkViewer(ctx context.Context, instance ref.Ref) error {
	if f.grants == nil {
		return errors.New("this process holds no authorization graph to write it in")
	}

	who, grant, err := f.sinkViewer(instance)
	if err != nil {
		return err
	}

	if _, err = f.grants.WriteGrant(ctx, who, grant); err != nil {
		return fmt.Errorf("write the grant %s: %w", grant, err)
	}

	return nil
}
