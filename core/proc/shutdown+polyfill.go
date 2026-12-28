//go:build windows

package proc

import "time"

// ShutdownConf is empty on windows.
type ShutdownConf struct{}

// AddShutdownListener returns fn itself on windows, lets callers call fn on their own.
func AddShutdownListener(fn func()) func() {
	return fn
}

// RegisterShutdownListener returns fn and a no-op unregister function on Windows.
func RegisterShutdownListener(fn func()) (wait, unregister func()) {
	return fn, func() {}
}

// AddWrapUpListener returns fn itself on windows, lets callers call fn on their own.
func AddWrapUpListener(fn func()) func() {
	return fn
}

// SetTimeToForceQuit does nothing on windows.
func SetTimeToForceQuit(duration time.Duration) {
}

// Setup does nothing on windows.
func Setup(conf ShutdownConf) {
}

// Shutdown does nothing on windows.
func Shutdown() {
}

// WrapUp does nothing on windows.
func WrapUp() {
}
