package contextx

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestContextCancel(t *testing.T) {
	type key string
	var nameKey key = "name"
	c := context.WithValue(context.Background(), nameKey, "value")
	c1, cancel := context.WithCancel(c)
	o := ValueOnlyFrom(c1)
	c2, cancel2 := context.WithCancel(o)
	defer cancel2()
	contexts := []context.Context{c1, c2}

	for _, c := range contexts {
		assert.NotNil(t, c.Done())
		assert.Nil(t, c.Err())

		select {
		case x := <-c.Done():
			t.Errorf("<-c.Done() == %v want nothing (it should block)", x)
		default:
		}
	}

	cancel()
	<-c1.Done()

	assert.Nil(t, o.Err())
	assert.Equal(t, context.Canceled, c1.Err())
	assert.NotEqual(t, context.Canceled, c2.Err())
}

func TestContextDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		parent, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		values := ValueOnlyFrom(parent)
		_, ok := values.Deadline()
		assert.False(t, ok)
		assert.Nil(t, values.Done())

		child, cancelChild := context.WithTimeout(values, 2*time.Second)
		defer cancelChild()
		<-parent.Done()
		assert.ErrorIs(t, parent.Err(), context.DeadlineExceeded)
		assert.NoError(t, values.Err())
		assert.NoError(t, child.Err())

		<-child.Done()
		assert.ErrorIs(t, child.Err(), context.DeadlineExceeded)
	})
}
