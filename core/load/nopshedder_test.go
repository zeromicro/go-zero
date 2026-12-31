package load

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNopShedder(t *testing.T) {
	Disable()
	defer enabled.Set(true)
	shedder := NewAdaptiveShedder(WithBuckets(0), WithWindow(0))
	for i := 0; i < 1000; i++ {
		p, err := shedder.Allow()
		assert.Nil(t, err)
		p.Fail()
	}

	p, err := shedder.Allow()
	assert.Nil(t, err)
	p.Pass()
}
