package proc

import (
	"errors"
	"fmt"
	"os"
	"runtime/trace"
	"sync"

	"github.com/zeromicro/go-zero/core/logx"
)

var (
	flightMu       sync.Mutex
	activeRecorder *FlightRecorder
)

// FlightRecorder keeps a rolling window of execution trace data.
// Use StartFlightRecorder to start recording and Stop to release the recorder.
type FlightRecorder struct {
	recorder *trace.FlightRecorder
}

// StartFlightRecorder starts the process's only flight recorder. On platforms
// supporting StartProfile, starting a profile also saves the preceding trace.
// Recording is disabled until this function is called.
func StartFlightRecorder(cfg trace.FlightRecorderConfig) (*FlightRecorder, error) {
	flightMu.Lock()
	defer flightMu.Unlock()

	r := &FlightRecorder{recorder: trace.NewFlightRecorder(cfg)}
	if err := r.recorder.Start(); err != nil {
		return nil, err
	}
	activeRecorder = r
	return r, nil
}

// Stop ends recording and discards the buffered trace. Repeated calls are safe.
func (r *FlightRecorder) Stop() {
	flightMu.Lock()
	defer flightMu.Unlock()

	if activeRecorder == r {
		r.recorder.Stop()
		activeRecorder = nil
	}
}

// Snapshot writes the recent trace to a private file in os.TempDir and returns
// its path. The caller is responsible for removing the file.
func (r *FlightRecorder) Snapshot() (string, error) {
	flightMu.Lock()
	defer flightMu.Unlock()

	if activeRecorder != r {
		return "", errors.New("flight recorder is not active")
	}

	f, err := os.CreateTemp("", fmt.Sprintf("go-zero-%d-flight-*.trace", os.Getpid()))
	if err != nil {
		return "", err
	}

	_, writeErr := r.recorder.WriteTo(f)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func snapshotFlightRecorder() {
	flightMu.Lock()
	r := activeRecorder
	flightMu.Unlock()

	if r != nil {
		if name, err := r.Snapshot(); err != nil {
			logx.Errorf("profile: could not snapshot flight recorder: %v", err)
		} else {
			logx.Infof("profile: flight recorder snapshot saved to %s", name)
		}
	}
}
