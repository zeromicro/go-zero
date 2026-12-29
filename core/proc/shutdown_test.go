//go:build linux || darwin || freebsd

package proc

import (
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestShutdown(t *testing.T) {
	t.Cleanup(restoreSettings)

	SetTimeToForceQuit(time.Hour)
	shutdownLock.Lock()
	assert.Equal(t, time.Hour, waitTime)
	shutdownLock.Unlock()

	var val int
	called := AddWrapUpListener(func() {
		val++
	})
	WrapUp()
	called()
	assert.Equal(t, 1, val)

	called = AddShutdownListener(func() {
		val += 2
	})
	Shutdown()
	called()
	assert.Equal(t, 3, val)
}

func TestUnregisterShutdownListener(t *testing.T) {
	wait, unregister := RegisterShutdownListener(func() {
		t.Error("unregistered listener ran")
	})
	var called bool
	var removeSelf func()
	_, removeSelf = RegisterShutdownListener(func() {
		removeSelf()
		called = true
	})
	unregister()
	unregister()
	Shutdown()
	wait()
	assert.True(t, called)
}

func TestListenerRegisteredDuringNotification(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var lm listenerManager
		var called bool
		wait, _ := lm.addListener(func() {
			lm.addListener(func() {
				called = true
			})
		})

		lm.notifyListeners()
		assert.False(t, called)

		// The first batch's waiter must finish before the next notification.
		var done bool
		go func() {
			wait()
			done = true
		}()
		synctest.Wait()
		assert.True(t, done)

		lm.notifyListeners()
		assert.True(t, called)
	})
}

func TestShutdownWithMultipleServices(t *testing.T) {
	t.Cleanup(restoreSettings)

	SetTimeToForceQuit(time.Hour)
	shutdownLock.Lock()
	assert.Equal(t, time.Hour, waitTime)
	shutdownLock.Unlock()

	var val int32
	called1 := AddShutdownListener(func() {
		atomic.AddInt32(&val, 1)
	})
	called2 := AddShutdownListener(func() {
		atomic.AddInt32(&val, 2)
	})
	Shutdown()
	called1()
	called2()

	assert.Equal(t, int32(3), atomic.LoadInt32(&val))
}

func TestWrapUpWithMultipleServices(t *testing.T) {
	t.Cleanup(restoreSettings)

	SetTimeToForceQuit(time.Hour)
	shutdownLock.Lock()
	assert.Equal(t, time.Hour, waitTime)
	shutdownLock.Unlock()

	var val int32
	called1 := AddWrapUpListener(func() {
		atomic.AddInt32(&val, 1)
	})
	called2 := AddWrapUpListener(func() {
		atomic.AddInt32(&val, 2)
	})
	WrapUp()
	called1()
	called2()

	assert.Equal(t, int32(3), atomic.LoadInt32(&val))
}

func TestNotifyMoreThanOnce(t *testing.T) {
	t.Cleanup(restoreSettings)

	ch := make(chan struct{}, 1)

	go func() {
		var val int
		called := AddWrapUpListener(func() {
			val++
		})
		WrapUp()
		WrapUp()
		called()
		assert.Equal(t, 1, val)

		called = AddShutdownListener(func() {
			val += 2
		})
		Shutdown()
		Shutdown()
		called()
		assert.Equal(t, 3, val)
		ch <- struct{}{}
	}()

	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("timeout, check error logs")
	}
}

func TestSetup(t *testing.T) {
	t.Run("valid time", func(t *testing.T) {
		defer restoreSettings()

		Setup(ShutdownConf{
			WrapUpTime: time.Second * 2,
			WaitTime:   time.Second * 30,
		})

		shutdownLock.Lock()
		assert.Equal(t, time.Second*2, wrapUpTime)
		assert.Equal(t, time.Second*30, waitTime)
		shutdownLock.Unlock()
	})

	t.Run("valid time", func(t *testing.T) {
		defer restoreSettings()

		Setup(ShutdownConf{})

		shutdownLock.Lock()
		assert.Equal(t, defaultWrapUpTime, wrapUpTime)
		assert.Equal(t, defaultWaitTime, waitTime)
		shutdownLock.Unlock()
	})
}

func TestGracefulStopAfterSetup(t *testing.T) {
	if os.Getenv("GO_ZERO_GRACEFUL_STOP") == "1" {
		Setup(ShutdownConf{
			WrapUpTime: time.Millisecond,
			WaitTime:   time.Millisecond * 10,
		})
		// wait for the signal goroutine started in init to call signal.Notify
		time.Sleep(time.Millisecond * 100)
		_ = syscall.Kill(syscall.Getpid(), syscall.SIGTERM)
		time.Sleep(time.Minute)
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestGracefulStopAfterSetup$")
	cmd.Env = append(os.Environ(), "GO_ZERO_GRACEFUL_STOP=1", "GORACE=halt_on_error=1")
	out, err := cmd.CombinedOutput()

	// An unhandled SIGTERM would also terminate the child with the expected signal.
	assert.Contains(t, string(out), "going to force kill the process")
	var exitErr *exec.ExitError
	if assert.ErrorAs(t, err, &exitErr, string(out)) {
		status := exitErr.Sys().(syscall.WaitStatus)
		assert.True(t, status.Signaled(), string(out))
		assert.Equal(t, syscall.SIGTERM, status.Signal())
	}
}

func restoreSettings() {
	shutdownLock.Lock()
	defer shutdownLock.Unlock()

	wrapUpTime = defaultWrapUpTime
	waitTime = defaultWaitTime
}
