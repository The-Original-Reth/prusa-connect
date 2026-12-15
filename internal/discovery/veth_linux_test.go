//go:build linux

package discovery

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoopbackAndMissingInterfacesAreNotVeth(t *testing.T) {
	t.Parallel()

	require.False(t, isVeth("lo"))
	require.False(t, isVeth("no-such-interface"))
}
