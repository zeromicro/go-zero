//go:build linux || darwin || freebsd

package executors

import (
	"os"
	"os/exec"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/core/proc"
)

func TestPeriodicalExecutor_ShutdownWaitsForRunningBatch(t *testing.T) {
	// The shutdown listener registry is process-wide and cannot be shared
	// between tests inside and outside a synctest bubble.
	const childEnv = "GO_ZERO_TEST_EXECUTOR_SHUTDOWN"
	if os.Getenv(childEnv) != "1" {
		cmd := exec.CommandContext(t.Context(), os.Args[0],
			"-test.run=^TestPeriodicalExecutor_ShutdownWaitsForRunningBatch$", "-test.timeout=10s")
		cmd.Env = append(os.Environ(), childEnv+"=1")
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", output)
		return
	}

	synctest.Test(t, func(t *testing.T) {
		started := make(chan struct{})
		release := make(chan struct{})
		queued := make(chan struct{})
		pending := make(chan struct{})
		var executor *BulkExecutor
		executor = NewBulkExecutor(func(tasks []any) {
			switch tasks[0] {
			case 0:
				close(started)
				<-release
				executor.Flush()
			case 2:
				close(queued)
			case 4:
				close(pending)
			}
		}, WithBulkTasks(2), WithBulkInterval(time.Hour))
		for i := range 2 {
			assert.NoError(t, executor.Add(i))
		}
		<-started
		go func() {
			assert.NoError(t, executor.Add(2))
			assert.NoError(t, executor.Add(3))
		}()
		synctest.Wait()
		assert.NoError(t, executor.Add(4))

		shutdown := make(chan struct{})
		go func() {
			proc.Shutdown()
			close(shutdown)
		}()
		synctest.Wait()
		select {
		case <-pending:
		default:
			t.Error("shutdown did not flush the pending batch")
		}
		select {
		case <-shutdown:
			t.Error("shutdown returned before the running batch finished")
		default:
		}

		close(release)
		<-shutdown
		select {
		case <-queued:
		default:
			t.Error("shutdown returned before the queued batch finished")
		}

		// Let the background worker finish before leaving the synctest bubble.
		time.Sleep(time.Hour * (idleRound + 2))
	})
}
