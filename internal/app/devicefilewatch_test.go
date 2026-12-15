package app

import (
	"errors"
	"fmt"
	"path"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/transport/http/httpapi"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
)

// holdSummerPrints holds a root with one long-named folder, and that folder
// with one file, as a Buddy printer lists them: the short name in Name.
func holdSummerPrints(plane *devices, id string) {
	holdListing(plane, id, "usb",
		httpapi.DeviceFile{Path: "usb/Summer prints", Name: "SUMMER~1", DisplayName: "Summer prints", Folder: true})
	holdListing(
		plane,
		id,
		"usb/Summer prints",
		httpapi.DeviceFile{
			Path:        "usb/Summer prints/old part.gcode",
			Name:        "OLDPAR~1.GCO",
			DisplayName: "old part.gcode",
		},
	)
}

// The printer names a file it reports by its short path. The row is kept
// under the long names this server lists, and the change is published.
func TestAFileThePrinterReportsIsHeldUnderItsLongName(t *testing.T) {
	t.Parallel()

	session := newListingSession("SIM-WATCH-ADD")
	plane, id, owner := arriveListing(t, session, session.patches)
	entry, ok := plane.entry(id)
	require.True(t, ok)

	holdSummerPrints(plane, id)
	seen := watchFolders(t, plane, owner)

	plane.printerChangedFile(entry, connectorapi.FileChange{File: connectorapi.File{
		Path: "usb/SUMMER~1/NEWPAR~1.BGC", Name: "NEWPAR~1.BGC", DisplayName: "new part.bgcode", Size: 7,
	}})

	listing, held := plane.listings.get(id, "usb/Summer prints")
	require.True(t, held)
	require.Equal(t,
		[]string{"usb/Summer prints/old part.gcode", "usb/Summer prints/new part.bgcode"}, itemPaths(listing))
	require.Equal(t, int64(7), listing.Items[1].Size)

	seen.requireLanded(t, "usb/Summer prints")
	require.Zero(t, session.lists.Load(), "a reported file made the printer list its folder")
}

// A removal named by the short path takes the row it names, and the listings
// held under it.
func TestARemovalThePrinterReportsTakesItsRow(t *testing.T) {
	t.Parallel()

	session := newListingSession("SIM-WATCH-REMOVE")
	plane, id, _ := arriveListing(t, session, session.patches)
	entry, ok := plane.entry(id)
	require.True(t, ok)

	holdSummerPrints(plane, id)

	plane.printerChangedFile(entry, connectorapi.FileChange{
		File: connectorapi.File{Path: "usb/SUMMER~1/OLDPAR~1.GCO"}, Removed: true,
	})

	listing, _ := plane.listings.get(id, "usb/Summer prints")
	require.Empty(t, listing.Items)

	plane.printerChangedFile(entry, connectorapi.FileChange{
		File: connectorapi.File{Path: "usb/SUMMER~1", Folder: true}, Removed: true,
	})

	root, _ := plane.listings.get(id, "usb")
	require.Empty(t, root.Items)

	_, held := plane.listings.get(id, "usb/Summer prints")
	require.False(t, held, "a removed folder's listing was kept")
}

// A thumbnail read answers with a FILE_INFO of a file already held, by its short
// file name path (for example usb/PART~1.GCO) and with the time a second off.
// It must change nothing, or every thumbnail read would publish files.changed.
func TestAFileReportedAsHeldChangesNothing(t *testing.T) {
	t.Parallel()

	session := newListingSession("SIM-WATCH-SAME")
	plane, id, _ := arriveListing(t, session, session.patches)
	entry, ok := plane.entry(id)
	require.True(t, ok)

	listed := time.Unix(1_700_000_000, 0).UTC()
	row := httpapi.DeviceFile{
		Path: "usb/Long name.gcode", Name: "LONGNA~1.GCO", DisplayName: "Long name.gcode", Size: 5, Modified: &listed,
	}
	holdListing(plane, id, "usb", row)

	plane.printerChangedFile(entry, connectorapi.FileChange{File: connectorapi.File{
		Path: "usb/LONGNA~1.GCO", Name: "LONGNA~1.GCO", DisplayName: "Long name.gcode",
		Size: 5, Modified: listed.Unix() + 1,
	}})

	held, ok := plane.listings.get(id, "usb")
	require.True(t, ok)
	require.Equal(t, []httpapi.DeviceFile{row}, held.Items)
}

// A transfer the printer finishes moves its file into place with the length and
// the time it already reported, and the FILE_INFO it sends then differs only in
// read_only. The held row must follow, or the file stays undeletable here.
func TestAFileThePrinterFinishedIsNoLongerReadOnly(t *testing.T) {
	t.Parallel()

	session := newListingSession("SIM-WATCH-FINALIZED")
	plane, id, owner := arriveListing(t, session, session.patches)
	entry, ok := plane.entry(id)
	require.True(t, ok)

	listed := time.Unix(1_700_000_000, 0).UTC()
	holdListing(plane, id, "usb", httpapi.DeviceFile{
		Path: "usb/Tangle cube.bgcode", Name: "TANGLE~1.BGC", DisplayName: "Tangle cube.bgcode",
		Size: 2_500_000, Modified: &listed, ReadOnly: true,
	})
	seen := watchFolders(t, plane, owner)

	plane.printerChangedFile(entry, connectorapi.FileChange{File: connectorapi.File{
		Path: "usb/TANGLE~1.BGC", Name: "TANGLE~1.BGC", DisplayName: "Tangle cube.bgcode",
		Size: 2_500_000, Modified: listed.Unix(),
	}})

	held, ok := plane.listings.get(id, "usb")
	require.True(t, ok)
	require.Len(t, held.Items, 1)
	require.False(t, held.Items[0].ReadOnly, "the finished file is still held as read-only")
	seen.requireLanded(t, "usb")
}

// A change in a folder nobody holds is not kept: the folder is read when it
// is opened.
func TestAChangeInAFolderNotHeldIsNotKept(t *testing.T) {
	t.Parallel()

	session := newListingSession("SIM-WATCH-COLD")
	plane, id, _ := arriveListing(t, session, session.patches)
	entry, ok := plane.entry(id)
	require.True(t, ok)

	holdListing(plane, id, "usb")

	plane.printerChangedFile(entry, connectorapi.FileChange{
		File: connectorapi.File{Path: "usb/COLD/A.GCO", Name: "A.GCO"},
	})

	_, held := plane.listings.get(id, "usb/COLD")
	require.False(t, held)
	require.Zero(t, session.lists.Load())
}

// Several changes the firmware merged into one rescan read the held folder
// again, in the background, so a person's command goes first.
func TestARescanReadsTheHeldFolderInTheBackground(t *testing.T) {
	t.Parallel()

	session := newListingSession("SIM-WATCH-RESCAN")
	plane, id, _ := arriveListing(t, session, session.patches)
	entry, ok := plane.entry(id)
	require.True(t, ok)

	holdSummerPrints(plane, id)

	plane.printerChangedFile(entry, connectorapi.FileChange{
		File: connectorapi.File{Path: "usb/SUMMER~1", Folder: true}, Rescan: true,
	})

	require.Eventually(t, func() bool { return session.lists.Load() == 1 }, settle, time.Millisecond)
	require.Equal(t, []bool{true}, session.lanes())
}

// A refused delete_file leaves one row of one folder in doubt. Only that folder
// is forgotten, not every folder on the stick.
func TestAFailedFileVerbForgetsOnlyItsFolder(t *testing.T) {
	t.Parallel()

	session := newListingSession("SIM-FILE-VERB-FAILED")
	plane, id, _ := arriveListing(t, session, session.patches)
	entry, ok := plane.entry(id)
	require.True(t, ok)

	holdListing(plane, id, "usb", httpapi.DeviceFile{Path: "usb/x.gcode", Name: "x.gcode"})
	holdListing(plane, id, "usb/sub", httpapi.DeviceFile{Path: "usb/sub/y.gcode", Name: "y.gcode"})

	plane.fileChanged(entry, connectorapi.VerbDeleteFile, "usb/x.gcode", nil, errors.New("refused"))

	_, held := plane.listings.get(id, "usb/sub")
	require.True(t, held, "a failed delete of usb/x.gcode forgot usb/sub")

	_, held = plane.listings.get(id, "usb")
	require.False(t, held, "the folder of the failed delete was kept")
}

// A folder this server makes, or a file it sends without the read-back
// answering, is reported by the printer as well: a FILE_CHANGED that names it by
// its short file name path (for example usb/NEWFOL~1). That report and the
// server's own patch land in either order. Whichever lands last, the row keeps
// the short name, which is the only name a delete on the printer carries.
func TestAWrittenEntryKeepsTheShortNameThePrinterReported(t *testing.T) {
	t.Parallel()

	for _, write := range []struct {
		name   string
		verb   connectorapi.Capability
		at     string
		short  string
		folder bool
		landed *connectorapi.File
	}{
		{
			name: "folder", verb: connectorapi.VerbCreateFolder,
			at: "usb/New folder", short: "NEWFOL~1", folder: true,
		},
		{
			name: "send with no read-back", verb: verbSend,
			at: "usb/new part.gcode", short: "NEWPAR~1.GCO", landed: &connectorapi.File{Size: 7},
		},
	} {
		for _, reportFirst := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, report first %v", write.name, reportFirst), func(t *testing.T) {
				t.Parallel()

				session := newListingSession("SIM-WATCH-WRITTEN")
				plane, id, _ := arriveListing(t, session, session.patches)
				entry, ok := plane.entry(id)
				require.True(t, ok)

				holdListing(plane, id, "usb")
				holdListing(plane, id, write.at)

				// No timestamp, as from a board without a clock, and the size the
				// server's own row holds: only the name tells the two rows apart.
				reported := connectorapi.File{
					Path: "usb/" + write.short, Name: write.short,
					DisplayName: path.Base(write.at), Folder: write.folder,
				}
				if write.landed != nil {
					reported.Size = write.landed.Size
				}

				report := func() { plane.printerChangedFile(entry, connectorapi.FileChange{File: reported}) }

				if reportFirst {
					report()
				}

				plane.fileChanged(entry, write.verb, write.at, write.landed, nil)

				if !reportFirst {
					report()
				}

				listing, held := plane.listings.get(id, "usb")
				require.True(t, held)
				require.Equal(t, []string{write.at}, itemPaths(listing))
				require.Equal(t, write.short, listing.Items[0].Name)

				require.Equal(t, path.Base(write.at), listing.Items[0].DisplayName,
					"the row lost the long name it is shown by")

				plane.printerChangedFile(entry, connectorapi.FileChange{
					File: connectorapi.File{
						Path:        "usb/" + write.short,
						DisplayName: write.short,
						Folder:      write.folder,
					},
					Removed: true,
				})

				listing, _ = plane.listings.get(id, "usb")
				require.Empty(t, listing.Items, "a delete on the printer left the row")

				_, held = plane.listings.get(id, write.at)
				require.False(t, held, "a deleted folder's listing was kept")
			})
		}
	}
}

// A send whose read-back went unanswered knows the file by its long path and
// size alone. When the printer's report landed first, the row keeps the time
// it carried as well as both names.
func TestASendWithNoReadBackKeepsTheTimeThePrinterReported(t *testing.T) {
	t.Parallel()

	session := newListingSession("SIM-WATCH-SEND-TIME")
	plane, id, _ := arriveListing(t, session, session.patches)
	entry, ok := plane.entry(id)
	require.True(t, ok)

	holdListing(plane, id, "usb")

	reported := time.Unix(1_767_225_600, 0).UTC()
	plane.printerChangedFile(entry, connectorapi.FileChange{File: connectorapi.File{
		Path: "usb/NEWPAR~1.GCO", Name: "NEWPAR~1.GCO", DisplayName: "new part.gcode",
		Size: 7, Modified: reported.Unix(),
	}})
	plane.fileChanged(entry, verbSend, "usb/new part.gcode", &connectorapi.File{Size: 7}, nil)

	listing, held := plane.listings.get(id, "usb")
	require.True(t, held)
	require.Len(t, listing.Items, 1)
	require.Equal(t, "NEWPAR~1.GCO", listing.Items[0].Name)
	require.Equal(t, "new part.gcode", listing.Items[0].DisplayName)
	require.NotNil(t, listing.Items[0].Modified)
	require.True(t, reported.Equal(*listing.Items[0].Modified))
}

// A held file row of a name the printer no longer has does not stand in for a
// folder made under that name: the row becomes the folder.
func TestAFolderMadeOverAStaleFileRowIsAFolder(t *testing.T) {
	t.Parallel()

	session := newListingSession("SIM-WATCH-STALE-ROW")
	plane, id, _ := arriveListing(t, session, session.patches)
	entry, ok := plane.entry(id)
	require.True(t, ok)

	holdListing(plane, id, "usb", httpapi.DeviceFile{Path: "usb/New folder", Name: "NEWFOL~1", Size: 5})

	plane.fileChanged(entry, connectorapi.VerbCreateFolder, "usb/New folder", nil, nil)

	listing, held := plane.listings.get(id, "usb")
	require.True(t, held)
	require.Len(t, listing.Items, 1)
	require.True(t, listing.Items[0].Folder, "the stale file row stood in for the new folder")
}
