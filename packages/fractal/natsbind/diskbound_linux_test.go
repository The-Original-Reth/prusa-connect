//go:build linux

package natsbind_test

import (
	"fmt"
	"syscall"
	"testing"

	"github.com/prusa3d/fractal-link/natsbind"

	"github.com/prusa3d/prusa-connect/sdk/fractal"
)

// TestTheFreeDiskBoundsHowManyNodesJoin: the NATS server sets the whole
// StreamMaxBytes aside from the free disk for the stream of each node below.
// Here one stream is a third of the free disk, so of four nodes that ask, one
// or two join and the others are denied.
func TestTheFreeDiskBoundsHowManyNodesJoin(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	aboveCfg, _ := baseConfig(t, nodeOptions{id: "hq", accepts: true})

	var disk syscall.Statfs_t
	if err := syscall.Statfs(aboveCfg.DataDir, &disk); err != nil {
		t.Fatalf("read the free disk: %v", err)
	}

	//nolint:unconvert // the block size is 32 bits wide on some platforms.
	aboveCfg.StreamMaxBytes = int64(disk.Bavail) * int64(disk.Bsize) / 3
	startNode(ctx, t, aboveCfg)

	joined, denied := 0, 0

	for number := 1; number <= 4; number++ {
		cfg, _ := baseConfig(t, nodeOptions{
			id: fractal.NodeID(fmt.Sprintf("printer-%d", number)), parent: aboveCfg.ClientListen,
		})
		below := buildNode(ctx, t, cfg)

		go func() { _ = below.binding.Join(ctx) }()

		waitUntil(t, "the answer to the join request", func() bool {
			return below.binding.Path() != "" || below.binding.Status().Uplink.State == natsbind.UplinkDenied
		})

		switch uplink := below.binding.Status().Uplink; {
		case below.binding.Path() != "":
			joined++
		case uplink.Code == fractal.CodeJoinUnavailable:
			denied++
		default:
			t.Fatalf("node %d was denied with %s, want ERR_JOIN_UNAVAILABLE", number, uplink.Code)
		}
	}

	// The node's own streams take a little of the disk too, so one or two
	// streams of a third of it fit, and never three.
	if joined < 1 || joined > 2 || joined+denied != 4 {
		t.Fatalf("%d nodes joined and %d were denied, want one or two joined and the rest denied", joined, denied)
	}
}
