package internal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRefreshCpu(t *testing.T) {
	assert.NotPanics(t, func() {
		RefreshCpu()
	})
}

func BenchmarkRefreshCpu(b *testing.B) {
	for b.Loop() {
		RefreshCpu()
	}
}
