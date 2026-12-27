package queue

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/zeromicro/go-zero/core/threading"
)

const (
	consumers = 4
	rounds    = 100
)

func TestQueue(t *testing.T) {
	producer := newMockedProducer(rounds)
	consumer := newMockedConsumer()
	consumer.wait.Add(consumers)
	q := NewQueue(func() (Producer, error) {
		return producer, nil
	}, func() (Consumer, error) {
		return consumer, nil
	})
	producer.quit = q.quit
	q.AddListener(new(mockedListener))
	q.SetName("mockqueue")
	q.SetNumConsumer(consumers)
	q.SetNumProducer(1)
	q.pause()
	q.resume()
	go func() {
		producer.wait.Wait()
		q.Stop()
	}()
	q.Start()
	assert.Equal(t, int32(rounds), atomic.LoadInt32(&consumer.count))
}

func TestQueue_Broadcast(t *testing.T) {
	producer := newMockedProducer(0)
	var ready sync.WaitGroup
	ready.Add(consumers)
	consumer := newMockedConsumer()
	consumer.wait.Add(consumers)
	q := NewQueue(func() (Producer, error) {
		return producer, nil
	}, func() (Consumer, error) {
		ready.Done()
		return consumer, nil
	})
	producer.quit = q.quit
	q.AddListener(new(mockedListener))
	q.SetName("mockqueue")
	q.SetNumConsumer(consumers)
	q.SetNumProducer(1)
	var wg sync.WaitGroup
	wg.Go(q.Start)
	ready.Wait()
	q.Broadcast("message")
	consumer.wait.Wait()
	q.Stop()
	wg.Wait()
	assert.Equal(t, int32(consumers), atomic.LoadInt32(&consumer.events))
}

func TestQueue_PauseResume(t *testing.T) {
	producer := newMockedProducer(rounds)
	consumer := newMockedConsumer()
	consumer.wait.Add(consumers)
	q := NewQueue(func() (Producer, error) {
		return producer, nil
	}, func() (Consumer, error) {
		return consumer, nil
	})
	producer.quit = q.quit
	q.AddListener(new(mockedListener))
	q.SetName("mockqueue")
	q.SetNumConsumer(consumers)
	q.SetNumProducer(1)
	go func() {
		producer.wait.Wait()
		q.Stop()
	}()
	q.Start()
	producer.listener.OnProducerPause()
	assert.Equal(t, int32(0), atomic.LoadInt32(&q.active))
	producer.listener.OnProducerResume()
	assert.Equal(t, int32(1), atomic.LoadInt32(&q.active))
	assert.Equal(t, int32(rounds), atomic.LoadInt32(&consumer.count))
}

func TestQueue_ConsumeError(t *testing.T) {
	producer := newMockedProducer(rounds)
	consumer := newMockedConsumer()
	consumer.consumeErr = errors.New("consume error")
	consumer.wait.Add(consumers)
	q := NewQueue(func() (Producer, error) {
		return producer, nil
	}, func() (Consumer, error) {
		return consumer, nil
	})
	producer.quit = q.quit
	q.AddListener(new(mockedListener))
	q.SetName("mockqueue")
	q.SetNumConsumer(consumers)
	q.SetNumProducer(1)
	go func() {
		producer.wait.Wait()
		q.Stop()
	}()
	q.Start()
	assert.Equal(t, int32(rounds), atomic.LoadInt32(&consumer.count))
}

type mockedConsumer struct {
	count      int32
	events     int32
	consumeErr error
	wait       sync.WaitGroup
}

func newMockedConsumer() *mockedConsumer {
	return new(mockedConsumer)
}

func (c *mockedConsumer) Consume(string) error {
	atomic.AddInt32(&c.count, 1)
	return c.consumeErr
}

func (c *mockedConsumer) OnEvent(any) {
	if atomic.AddInt32(&c.events, 1) <= consumers {
		c.wait.Done()
	}
}

type mockedProducer struct {
	quit     <-chan struct{}
	total    int32
	count    int32
	listener ProduceListener
	wait     sync.WaitGroup
}

func newMockedProducer(total int32) *mockedProducer {
	p := new(mockedProducer)
	p.total = total
	p.wait.Add(int(total))
	return p
}

func (p *mockedProducer) AddListener(listener ProduceListener) {
	p.listener = listener
}

func (p *mockedProducer) Produce() (string, bool) {
	if atomic.AddInt32(&p.count, 1) <= p.total {
		p.wait.Done()
		return "item", true
	}

	<-p.quit
	return "", false
}

type mockedListener struct{}

func (l *mockedListener) OnPause() {
}

func (l *mockedListener) OnResume() {
}

func TestQueue_BroadcastAfterExit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newTestQueue(nil, func() (Consumer, error) {
			return newMockedConsumer(), nil
		})
		q.SetNumProducer(0)
		q.SetNumConsumer(1)
		q.Start()
		q.Broadcast("late")
		synctest.Wait()
		if !q.eventLock.TryLock() {
			<-q.eventChannels[0]
			t.Fatal("broadcast held the lock after consumer exit")
		}
		q.eventLock.Unlock()
	})
}

func TestQueue_StopBlockedProducer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		producer := newMockedProducer(1)
		q := newTestQueue(func() (Producer, error) {
			return producer, nil
		}, func() (Consumer, error) {
			return nil, errors.New("unavailable")
		})
		producer.quit = q.quit
		q.SetNumProducer(1)
		q.SetNumConsumer(1)
		done := make(chan struct{})
		go func() {
			q.Start()
			close(done)
		}()
		synctest.Wait()
		assert.Equal(t, int32(1), atomic.LoadInt32(&producer.count))
		q.Stop()
		synctest.Wait()
		select {
		case <-done:
		default:
			<-q.channel
			t.Fatal("producer still blocked on send")
		}
	})
}

func TestQueue_StopFactoryRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var producers, consumers int
		err := errors.New("unavailable")
		q := newTestQueue(func() (Producer, error) {
			producers++
			return nil, err
		}, func() (Consumer, error) {
			consumers++
			return nil, err
		})
		q.SetNumProducer(1)
		q.SetNumConsumer(1)
		go q.Start()
		synctest.Wait()
		time.Sleep(time.Second) // Advance virtual time by one retry interval.
		synctest.Wait()
		q.Broadcast("pending")
		synctest.Wait()
		if q.eventLock.TryLock() {
			q.eventLock.Unlock()
		} else {
			t.Error("pending broadcast held the event lock")
		}
		q.Stop()
		q.Stop()
		synctest.Wait()
		assert.Equal(t, 2, producers)
		assert.Equal(t, 2, consumers)
	})
}

// Avoid registering global metrics shutdown listeners inside a synctest bubble.
func newTestQueue(p ProducerFactory, c ConsumerFactory) *Queue {
	return &Queue{
		producerFactory:      p,
		consumerFactory:      c,
		producerRoutineGroup: threading.NewRoutineGroup(),
		consumerRoutineGroup: threading.NewRoutineGroup(),
		channel:              make(chan string),
		quit:                 make(chan struct{}),
	}
}
