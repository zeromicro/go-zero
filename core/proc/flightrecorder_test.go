package proc

import (
	"os"
	"runtime/trace"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFlightRecorder(t *testing.T) {
	cfg := trace.FlightRecorderConfig{MaxBytes: 1 << 20}
	r, err := StartFlightRecorder(cfg)
	require.NoError(t, err)
	defer r.Stop()
	_, err = StartFlightRecorder(cfg)
	require.Error(t, err)

	name, err := r.Snapshot()
	require.NoError(t, err)
	defer os.Remove(name)
	data, err := os.ReadFile(name)
	require.NoError(t, err)
	require.Greater(t, len(data), 16)
	require.Equal(t, "go 1.", string(data[:5]))

	r.Stop()
	_, err = r.Snapshot()
	require.Error(t, err)

	next, err := StartFlightRecorder(cfg)
	require.NoError(t, err)
	defer next.Stop()
	r.Stop()
	name, err = next.Snapshot()
	require.NoError(t, err)
	defer os.Remove(name)
}
