package xbuddy

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
)

// An operator who chose a mode that checks no token reads about it in the log.
func TestAModeThatChecksNoTokenIsReportedOnce(t *testing.T) {
	t.Parallel()

	for mode, warned := range map[Mode]bool{
		ModeNone: true, ModeFingerprint: true, ModeToken: false, ModeBoth: false,
	} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()

			var written bytes.Buffer

			NewDriver(mode, 4, 0, "", nil).UseLogger(slog.New(slog.NewTextHandler(&written, nil)))

			if !warned {
				require.Empty(t, written.String())

				return
			}

			require.Contains(t, written.String(), "level=WARN")
			require.Contains(t, written.String(), "mode="+string(mode))
		})
	}
}
