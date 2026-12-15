package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/authz"
	"github.com/prusa3d/prusa-connect/internal/printer/profile"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpapi"
)

// TestTheSearchFindsAMachineByTheModelNameAPageShows is a machine found by the
// name on its card, such as "Core One" for a CORE One L, and not only by the
// spelling its firmware or driver reports. A reported spelling is compared
// folded, the way the card finds its row.
func TestTheSearchFindsAMachineByTheModelNameAPageShows(t *testing.T) {
	t.Parallel()

	catalogue, err := profile.Place(profile.ModelDoc{
		Model: "Voron24", DisplayName: "Voron 2.4", Vendor: "Voron Design",
	})
	require.NoError(t, err)

	for _, tc := range []struct {
		name, model, typed string
		want               bool
	}{
		{name: "the reported spelling", model: "COREONEL", typed: "coreonel", want: true},
		{name: "a part of the card's name", model: "COREONEL", typed: "Core One", want: true},
		{name: "the card's name", model: "COREONEL", typed: "Prusa CORE One L", want: true},
		{name: "a spaced spelling", model: "Core One L", typed: "Prusa CORE One L", want: true},
		{name: "a hyphenated spelling", model: "core-one-l", typed: "Prusa CORE One L", want: true},
		{name: "a trailing space", model: "CoreOneL ", typed: "Prusa CORE One L", want: true},
		{name: "another model's name", model: "COREONEL", typed: "CORE One L INDX", want: false},
		{name: "an unrelated model", model: "COREONEL", typed: "Prusa MK4", want: false},
		{name: "the serial", model: "COREONEL", typed: "3742441632002", want: true},
		{name: "a driver-declared model", model: "voron-2.4", typed: "Voron 2.4", want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			filter, filterErr := newDeviceFilter(httpapi.DeviceQuery{Search: tc.typed}, catalogue)
			require.NoError(t, filterErr)

			facts := deviceFacts{name: "Bench", model: tc.model, serial: "10589-3742441632002"}
			require.Equal(t, tc.want, filter.matchesSearch(facts), "search %q for %q", tc.typed, tc.model)
		})
	}
}

// TestTheCameraOrderGroupsByCameraAndReadsEachGroupByName holds both
// directions. desc turns the groups around and leaves the names in the order
// a person reads them, and two printers with one name stay in id order.
func TestTheCameraOrderGroupsByCameraAndReadsEachGroupByName(t *testing.T) {
	t.Parallel()

	fleet := []candidate{
		{row: authz.DeviceRow{ID: "p1"}, facts: deviceFacts{name: "Zebra"}, camera: true},
		{row: authz.DeviceRow{ID: "p2"}, facts: deviceFacts{name: "alpha"}},
		{row: authz.DeviceRow{ID: "p3"}, facts: deviceFacts{name: "Beta"}, camera: true},
		{row: authz.DeviceRow{ID: "p4"}, facts: deviceFacts{name: "beta"}},
		{row: authz.DeviceRow{ID: "p5"}, facts: deviceFacts{name: "Alpha"}},
		{row: authz.DeviceRow{ID: "p6"}, facts: deviceFacts{name: "Beta"}, camera: true},
	}

	for _, tc := range []struct {
		order string
		want  []string
	}{
		{order: orderAscending, want: []string{"p3", "p6", "p1", "p5", "p2", "p4"}},
		{order: orderDescending, want: []string{"p5", "p2", "p4", "p3", "p6", "p1"}},
	} {
		t.Run(tc.order, func(t *testing.T) {
			t.Parallel()

			filter, err := newDeviceFilter(
				httpapi.DeviceQuery{Sort: sortByCamera, Order: tc.order}, profile.Catalogue{})
			require.NoError(t, err)

			items := slices.Clone(fleet)
			filter.orderDevices(items)

			got := make([]string, 0, len(items))
			for _, item := range items {
				got = append(got, item.row.ID)
			}

			require.Equal(t, tc.want, got)
		})
	}
}

// TestACameraBoundToNoPrinterMovesNoPrinter is the one camera the listing of
// cameras answers with and the camera order skips.
func TestACameraBoundToNoPrinterMovesNoPrinter(t *testing.T) {
	t.Parallel()

	plane := &devices{cameras: func(context.Context, string) ([]httpapi.Camera, error) {
		return []httpapi.Camera{{Name: "bench", DeviceID: "p1"}, {Name: "loose"}}, nil
	}}

	watched, err := plane.watchedPrinters(t.Context(), manager, deviceFilter{sort: sortByCamera})
	require.NoError(t, err)
	require.Equal(t, map[string]bool{"p1": true}, watched)

	// Under any other order the cameras are not read at all.
	watched, err = plane.watchedPrinters(t.Context(), manager, deviceFilter{sort: sortByName})
	require.NoError(t, err)
	require.Empty(t, watched)
}

// TestACameraTheCallerIsBlockedOnDoesNotMoveItsPrinter reads the order through
// the real graph and the real supervision plane. A blocked camera that still
// moved its printer up would tell the caller that the camera exists.
func TestACameraTheCallerIsBlockedOnDoesNotMoveItsPrinter(t *testing.T) {
	t.Parallel()

	graph := newGraph(t)
	plane := planeOn(t, graph)

	watched := arrive(t, plane, "SIM-CAMERA-1")
	hidden := arrive(t, plane, "SIM-CAMERA-2")
	bare := arrive(t, plane, "SIM-CAMERA-3")

	for id, name := range map[string]string{watched: "Charlie", hidden: "Alpha", bare: "Bravo"} {
		require.NoError(t, graph.Write(t.Context(),
			tuple(t, authz.TypeDevice, id, authz.RelManager, manager)))

		_, err := plane.SetName(t.Context(), manager, id, name)
		require.NoError(t, err)
	}

	media := pushPlaneOn(t, graph,
		pushedCameraConfig("watched-camera", watched), pushedCameraConfig("hidden-camera", hidden))
	plane.cameras = media.Cameras

	// A camera names its printer once its driver has started, so until then
	// the order below would be a camera that is not up and not a block.
	require.Eventually(t, func() bool {
		listed, err := media.Cameras(t.Context(), manager)
		if err != nil || len(listed) != 2 {
			return false
		}

		return listed[0].DeviceID != "" && listed[1].DeviceID != ""
	}, settle, 20*time.Millisecond, "the two cameras never reached the caller's camera listing with their printers")

	names := func(t *testing.T, order string) []string {
		t.Helper()

		page, err := plane.List(t.Context(), manager, httpapi.DeviceQuery{Sort: sortByCamera, Order: order})
		require.NoError(t, err)

		out := make([]string, 0, len(page.Items))
		for _, item := range page.Items {
			out = append(out, item.Name)
		}

		return out
	}

	require.Equal(t, []string{"Alpha", "Charlie", "Bravo"}, names(t, orderAscending))

	require.NoError(t, graph.Write(t.Context(),
		tuple(t, authz.TypeDevice, "hidden-camera", authz.RelBlocked, manager)))

	require.Equal(t, []string{"Charlie", "Alpha", "Bravo"}, names(t, orderAscending))
	require.Equal(t, []string{"Alpha", "Bravo", "Charlie"}, names(t, orderDescending))
}
