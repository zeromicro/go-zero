package utils

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

const sleepInterval = time.Millisecond * 10

func TestElapsedTimer_Duration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		timer := NewElapsedTimer()
		time.Sleep(sleepInterval)
		assert.Equal(t, sleepInterval, timer.Duration())
	})
}

func TestElapsedTimer_Elapsed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		timer := NewElapsedTimer()
		time.Sleep(sleepInterval)
		duration, err := time.ParseDuration(timer.Elapsed())
		assert.Nil(t, err)
		assert.Equal(t, sleepInterval, duration)
	})
}

func TestElapsedTimer_ElapsedMs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		timer := NewElapsedTimer()
		time.Sleep(sleepInterval)
		duration, err := time.ParseDuration(timer.ElapsedMs())
		assert.Nil(t, err)
		assert.Equal(t, sleepInterval, duration)
	})
}

func TestCurrent(t *testing.T) {
	currentMillis := CurrentMillis()
	currentMicros := CurrentMicros()
	assert.True(t, currentMillis > 0)
	assert.True(t, currentMicros > 0)
	assert.True(t, currentMillis*1000 <= currentMicros)
}
