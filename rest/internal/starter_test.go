package internal

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/proc"
	"github.com/zeromicro/go-zero/internal/health"
)

func TestStartHttp(t *testing.T) {
	svr := httptest.NewUnstartedServer(http.NotFoundHandler())
	fields := strings.Split(svr.Listener.Addr().String(), ":")
	port, err := strconv.Atoi(fields[1])
	assert.Nil(t, err)
	err = StartHttp(fields[0], port, http.NotFoundHandler(), func(svr *http.Server) {
		svr.IdleTimeout = 0
	})
	assert.NotNil(t, err)
	proc.WrapUp()
}

func TestStartHttps(t *testing.T) {
	svr := httptest.NewTLSServer(http.NotFoundHandler())
	fields := strings.Split(svr.Listener.Addr().String(), ":")
	port, err := strconv.Atoi(fields[1])
	assert.Nil(t, err)
	err = StartHttps(fields[0], port, "", "", http.NotFoundHandler(), func(svr *http.Server) {
		svr.IdleTimeout = 0
	})
	assert.NotNil(t, err)
	proc.WrapUp()
}

func TestStartFailureRemovesRegistrations(t *testing.T) {
	var servers []*http.Server
	for range 2 {
		err := StartHttp("127.0.0.1", -1, http.NotFoundHandler(), func(svr *http.Server) {
			servers = append(servers, svr)
		})
		assert.Error(t, err)
	}

	// An empty health manager must stay unavailable after startup fails.
	w := httptest.NewRecorder()
	health.CreateHttpHandler("ok")(w, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)

	proc.Shutdown()
	for _, svr := range servers {
		// A stale listener would have shut down this server, masking the invalid port.
		err := svr.ListenAndServe()
		assert.Error(t, err)
		assert.NotErrorIs(t, err, http.ErrServerClosed)
	}
}
