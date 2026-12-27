package stat

import (
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/logx/logtest"
)

func TestMetrics(t *testing.T) {
	DisableLog()
	defer logEnabled.Set(true)

	counts := []int{1, 5, 10, 100, 1000, 1000}
	for _, count := range counts {
		m := NewMetrics("foo")
		m.SetName("bar")
		for i := 0; i < count; i++ {
			m.Add(Task{
				Duration:    time.Millisecond * time.Duration(i),
				Description: strconv.Itoa(i),
			})
		}
		m.AddDrop()
		var writer mockedWriter
		SetReportWriter(&writer)
		m.executor.Flush()
		assert.Equal(t, "bar", writer.report.Name)
	}
}

func TestTopDurationWithEmpty(t *testing.T) {
	assert.Equal(t, float32(0), getTopDuration(nil))
	assert.Equal(t, float32(0), getTopDuration([]Task{}))
}

func TestLogAndReport(t *testing.T) {
	buf := logtest.NewCollector(t)
	old := logEnabled.True()
	logEnabled.Set(true)
	t.Cleanup(func() {
		logEnabled.Set(old)
	})

	log(&StatReport{})
	assert.NotEmpty(t, buf.String())

	writer := getReportWriter()
	buf = logtest.NewCollector(t)
	t.Cleanup(func() {
		SetReportWriter(writer)
	})
	SetReportWriter(&badWriter{})
	writeReport(&StatReport{})
	assert.NotEmpty(t, buf.String())
}

type mockedWriter struct {
	report *StatReport
}

func (m *mockedWriter) Write(report *StatReport) error {
	m.report = report
	return nil
}

type badWriter struct{}

func (b *badWriter) Write(_ *StatReport) error {
	return errors.New("bad")
}

func TestSetReportWriterDuringWrite(t *testing.T) {
	old := getReportWriter()
	defer SetReportWriter(old)

	started := make(chan struct{})
	release := make(chan struct{})
	SetReportWriter(reportWriterFunc(func(*StatReport) error {
		close(started)
		<-release
		return nil
	}))
	var wg sync.WaitGroup
	wg.Go(func() { writeReport(&StatReport{}) })
	<-started

	var next mockedWriter
	replaced := make(chan struct{})
	wg.Go(func() {
		SetReportWriter(&next)
		close(replaced)
	})
	select {
	case <-replaced:
	case <-time.After(time.Second):
		t.Error("SetReportWriter blocked on the previous Write")
	}
	close(release)
	wg.Wait()

	report := &StatReport{Name: "next"}
	writeReport(report)
	SetReportWriter(nil)
	writeReport(&StatReport{})
	assert.Same(t, report, next.report)
}

func TestWriteReportSerialized(t *testing.T) {
	old := getReportWriter()
	defer SetReportWriter(old)

	var count int
	writer := reportWriterFunc(func(*StatReport) error {
		count++
		return nil
	})
	SetReportWriter(writer)
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			SetReportWriter(writer)
			writeReport(&StatReport{})
		})
	}
	wg.Wait()
	assert.Equal(t, 100, count)
}

type reportWriterFunc func(*StatReport) error

func (f reportWriterFunc) Write(report *StatReport) error {
	return f(report)
}
