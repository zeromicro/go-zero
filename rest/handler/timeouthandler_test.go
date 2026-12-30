package handler

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/logx/logtest"
	"github.com/zeromicro/go-zero/rest/internal/response"
)

func TestTimeoutWriteFlushOutput(t *testing.T) {
	t.Run("flusher", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			timeoutHandler := TimeoutHandler(1000 * time.Millisecond)
			handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
				flusher, ok := w.(http.Flusher)
				if !ok {
					http.Error(w, "Flushing not supported", http.StatusInternalServerError)
					return
				}

				for i := 1; i <= 5; i++ {
					fmt.Fprint(w, strconv.Itoa(i)+" cats\n\n")
					flusher.Flush()
					time.Sleep(time.Millisecond)
				}
			}))
			req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
			resp := httptest.NewRecorder()
			handler.ServeHTTP(resp, req)
			scanner := bufio.NewScanner(resp.Body)
			var cats int
			for scanner.Scan() {
				line := scanner.Text()
				if strings.Contains(line, "cats") {
					cats++
				}
			}
			if err := scanner.Err(); err != nil {
				cats = 0
			}
			assert.Equal(t, 5, cats)
		})
	})

	t.Run("writer", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			timeoutHandler := TimeoutHandler(1000 * time.Millisecond)
			handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
				flusher, ok := w.(http.Flusher)
				if !ok {
					http.Error(w, "Flushing not supported", http.StatusInternalServerError)
					return
				}

				for i := 1; i <= 5; i++ {
					fmt.Fprint(w, strconv.Itoa(i)+" cats\n\n")
					flusher.Flush()
					time.Sleep(time.Millisecond)
					assert.Empty(t, recorder.Body.String())
				}
			}))
			req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
			resp := mockedResponseWriter{recorder}
			handler.ServeHTTP(resp, req)
			assert.Equal(t, "1 cats\n\n2 cats\n\n3 cats\n\n4 cats\n\n5 cats\n\n",
				recorder.Body.String())
		})
	})
}

func TestTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		defer close(release)
		timeoutHandler := TimeoutHandler(time.Millisecond)
		handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-release
		}))

		req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		assert.Equal(t, http.StatusServiceUnavailable, resp.Code)
	})
}

func TestWithinTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		timeoutHandler := TimeoutHandler(time.Second)
		handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(time.Millisecond)
		}))

		req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		assert.Equal(t, http.StatusOK, resp.Code)
	})
}

func TestWithinTimeoutBadCode(t *testing.T) {
	timeoutHandler := TimeoutHandler(time.Second)
	handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	assert.Equal(t, http.StatusInternalServerError, resp.Code)
}

func TestWithTimeoutTimedout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		defer close(release)
		timeoutHandler := TimeoutHandler(time.Millisecond)
		handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-release
			_, err := w.Write([]byte(`foo`))
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}

			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		assert.Equal(t, http.StatusServiceUnavailable, resp.Code)
	})
}

func TestWithoutTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		timeoutHandler := TimeoutHandler(0)
		handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(100 * time.Millisecond)
		}))

		req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		assert.Equal(t, http.StatusOK, resp.Code)
	})
}

func TestTimeoutPanic(t *testing.T) {
	timeoutHandler := TimeoutHandler(time.Minute)
	handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("foo")
	}))

	req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
	resp := httptest.NewRecorder()
	assert.Panics(t, func() {
		handler.ServeHTTP(resp, req)
	})
}

func TestTimeoutSSE(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		timeoutHandler := TimeoutHandler(time.Millisecond)
		handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(time.Millisecond * 10)
			r.Header.Set("Content-Type", "text/event-stream")
			r.Header.Set("Cache-Control", "no-cache")
			r.Header.Set("Connection", "keep-alive")
			r.Header.Set("Transfer-Encoding", "chunked")
		}))

		req := httptest.NewRequest(http.MethodGet, "http://localhost", nil)
		req.Header.Set(headerAccept, valueSSE)
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		assert.Equal(t, http.StatusOK, resp.Code)
	})
}

func TestTimeoutWebsocket(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		timeoutHandler := TimeoutHandler(time.Millisecond)
		handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(time.Millisecond * 10)
		}))

		req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
		req.Header.Set(headerUpgrade, valueWebsocket)
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		assert.Equal(t, http.StatusOK, resp.Code)
	})
}

func TestTimeoutWroteHeaderTwice(t *testing.T) {
	timeoutHandler := TimeoutHandler(time.Minute)
	handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := w.Write([]byte(`hello`))
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		w.Header().Set("foo", "bar")
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	assert.Equal(t, http.StatusOK, resp.Code)
}

func TestTimeoutWriteBadCode(t *testing.T) {
	timeoutHandler := TimeoutHandler(time.Minute)
	handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(1000)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
	resp := httptest.NewRecorder()
	assert.Panics(t, func() {
		handler.ServeHTTP(resp, req)
	})
}

func TestTimeoutClientClosed(t *testing.T) {
	timeoutHandler := TimeoutHandler(time.Minute)
	handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))

	req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
	ctx, cancel := context.WithCancel(context.Background())
	req = req.WithContext(ctx)
	cancel()
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	assert.Equal(t, statusClientClosedRequest, resp.Code)
}

func TestTimeoutHijack(t *testing.T) {
	resp := httptest.NewRecorder()

	writer := &timeoutWriter{
		w: response.NewWithCodeResponseWriter(resp),
	}

	assert.NotPanics(t, func() {
		_, _, _ = writer.Hijack()
	})

	writer = &timeoutWriter{
		w: response.NewWithCodeResponseWriter(mockedHijackable{resp}),
	}

	assert.NotPanics(t, func() {
		_, _, _ = writer.Hijack()
	})
}

func TestTimeoutFlush(t *testing.T) {
	timeoutHandler := TimeoutHandler(time.Minute)
	handler := timeoutHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "Streaming unsupported!", http.StatusInternalServerError)
			return
		}

		flusher.Flush()
	}))

	req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	assert.Equal(t, http.StatusOK, resp.Code)
}

func TestTimeoutFlushKeepsStatusCode(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		code    int
		body    string
	}{
		{
			name: "status then flush",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte("not found"))
				w.(http.Flusher).Flush()
			},
			code: http.StatusNotFound,
			body: "not found",
		},
		{
			name: "status, flush, then more body",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte("a"))
				w.(http.Flusher).Flush()
				_, _ = w.Write([]byte("b"))
				w.(http.Flusher).Flush()
				_, _ = w.Write([]byte("c"))
			},
			code: http.StatusBadGateway,
			body: "abc",
		},
		{
			name: "flush without explicit status",
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("ok"))
				w.(http.Flusher).Flush()
			},
			code: http.StatusOK,
			body: "ok",
		},
		{
			name: "status set after the first flush is too late",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.(http.Flusher).Flush()
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("late"))
			},
			code: http.StatusOK,
			body: "late",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := TimeoutHandler(time.Minute)(test.handler)
			req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
			resp := httptest.NewRecorder()
			handler.ServeHTTP(resp, req)
			assert.Equal(t, test.code, resp.Code)
			assert.Equal(t, test.body, resp.Body.String())
		})
	}
}

func TestTimeoutFlushKeepsStatusCodeOnRealServer(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("upstream failed"))
		w.(http.Flusher).Flush()
	}))
	defer upstream.Close()
	target, err := url.Parse(upstream.URL)
	assert.NoError(t, err)

	mux := http.NewServeMux()
	mux.HandleFunc("/flush", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not found"))
		w.(http.Flusher).Flush()
	})
	mux.Handle("/proxy", httputil.NewSingleHostReverseProxy(target))
	server := httptest.NewServer(TimeoutHandler(time.Minute)(mux))
	defer server.Close()

	tests := []struct {
		path string
		code int
		body string
	}{
		{path: "/flush", code: http.StatusNotFound, body: "not found"},
		{path: "/proxy", code: http.StatusBadGateway, body: "upstream failed"},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			resp, err := http.Get(server.URL + test.path)
			assert.NoError(t, err)
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			assert.NoError(t, err)
			assert.Equal(t, test.code, resp.StatusCode)
			assert.Equal(t, test.body, string(body))
		})
	}
}

func TestTimeoutFlushAfterTimeout(t *testing.T) {
	returned := make(chan struct{})
	flushed := make(chan struct{})
	handler := TimeoutHandler(time.Millisecond)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			defer close(flushed)
			<-returned
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("late"))
			w.(http.Flusher).Flush()
		}))
	req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	close(returned)
	<-flushed
	assert.Equal(t, http.StatusServiceUnavailable, resp.Code)
	assert.Equal(t, reason, resp.Body.String())
	assert.False(t, resp.Flushed)
}

func TestTimeoutAfterFlush(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		returned := make(chan struct{})
		handler := TimeoutHandler(time.Second)(http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write([]byte("partial"))
				w.(http.Flusher).Flush()
				<-returned
				_, err := w.Write([]byte("late"))
				assert.ErrorIs(t, err, http.ErrHandlerTimeout)
				w.(http.Flusher).Flush()
			}))
		req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		close(returned)
		synctest.Wait()
		assert.Equal(t, http.StatusPartialContent, resp.Code)
		assert.Equal(t, "partial", resp.Body.String())
	})
}

func TestTimeoutFlushRacesWithTimeout(t *testing.T) {
	for i := 0; i < 50; i++ {
		finished := make(chan struct{})
		handler := TimeoutHandler(time.Millisecond)(http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				defer close(finished)
				w.WriteHeader(http.StatusAccepted)
				for j := 0; j < 200; j++ {
					_, _ = w.Write([]byte("x"))
					w.(http.Flusher).Flush()
				}
			}))
		req := httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody)
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		<-finished
		assert.Contains(t, []int{http.StatusAccepted, http.StatusServiceUnavailable}, resp.Code)
	}
}

func TestTimeoutPusher(t *testing.T) {
	handler := &timeoutWriter{
		w: mockedPusher{},
	}

	assert.Panics(t, func() {
		_ = handler.Push("any", nil)
	})

	handler = &timeoutWriter{
		w: httptest.NewRecorder(),
	}
	assert.Equal(t, http.ErrNotSupported, handler.Push("any", nil))
}

func TestTimeoutWriter_Hijack(t *testing.T) {
	writer := &timeoutWriter{
		w:   httptest.NewRecorder(),
		h:   make(http.Header),
		req: httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody),
	}
	_, _, err := writer.Hijack()
	assert.Error(t, err)
}

func TestTimeoutWroteTwice(t *testing.T) {
	c := logtest.NewCollector(t)
	writer := &timeoutWriter{
		w:   response.NewWithCodeResponseWriter(httptest.NewRecorder()),
		h:   make(http.Header),
		req: httptest.NewRequest(http.MethodGet, "http://localhost", http.NoBody),
	}
	writer.writeHeaderLocked(http.StatusOK)
	writer.writeHeaderLocked(http.StatusOK)
	assert.Contains(t, c.String(), "superfluous response.WriteHeader call")
}

type mockedPusher struct{}

func (m mockedPusher) Header() http.Header {
	panic("implement me")
}

func (m mockedPusher) Write(_ []byte) (int, error) {
	panic("implement me")
}

func (m mockedPusher) WriteHeader(_ int) {
	panic("implement me")
}

func (m mockedPusher) Push(_ string, _ *http.PushOptions) error {
	panic("implement me")
}

type mockedResponseWriter struct {
	http.ResponseWriter
}

func (m mockedResponseWriter) Header() http.Header {
	return m.ResponseWriter.Header()
}

func (m mockedResponseWriter) Write(bytes []byte) (int, error) {
	return m.ResponseWriter.Write(bytes)
}

func (m mockedResponseWriter) WriteHeader(statusCode int) {
	m.ResponseWriter.WriteHeader(statusCode)
}

type blockedFlushWriter struct {
	*httptest.ResponseRecorder
	cancel  context.CancelFunc
	release chan struct{}
}

func (w *blockedFlushWriter) Flush() {
	if w.cancel != nil {
		w.cancel()
	}
	<-w.release
}

func (w *blockedFlushWriter) SetWriteDeadline(deadline time.Time) error {
	if !deadline.IsZero() && !deadline.After(time.Now()) {
		close(w.release)
	}
	return nil
}

func TestTimeoutInterruptsBlockedFlush(t *testing.T) {
	for _, name := range []string{"deadline", "cancel"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				writer := &blockedFlushWriter{
					ResponseRecorder: httptest.NewRecorder(),
					release:          make(chan struct{}),
				}
				if name == "cancel" {
					writer.cancel = cancel
				}

				handler := TimeoutHandler(time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusPartialContent)
					_, _ = io.WriteString(w, "partial")
					w.(http.Flusher).Flush()
					_, err := io.WriteString(w, "late")
					assert.ErrorIs(t, err, http.ErrHandlerTimeout)
				}))
				req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
				start := time.Now()
				handler.ServeHTTP(newDetailLoggedResponseWriter(
					response.NewWithCodeResponseWriter(writer), new(bytes.Buffer)), req)
				if name == "cancel" {
					assert.Zero(t, time.Since(start))
				} else {
					assert.Equal(t, time.Second, time.Since(start))
				}
				assert.Equal(t, http.StatusPartialContent, writer.Code)
				assert.Equal(t, "partial", writer.Body.String())
			})
		})
	}
}
