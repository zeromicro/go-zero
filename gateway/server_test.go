package gateway

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/discov"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/logx/logtest"
	"github.com/zeromicro/go-zero/internal/mock"
	"github.com/zeromicro/go-zero/rest/httpc"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/test/bufconn"
)

func init() {
	logx.Disable()
}

func dialer() func(context.Context, string) (net.Conn, error) {
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	mock.RegisterDepositServiceServer(server, &mock.DepositServer{})

	reflection.Register(server)

	go func() {
		if err := server.Serve(listener); err != nil {
			log.Fatal(err)
		}
	}()

	return func(context.Context, string) (net.Conn, error) {
		return listener.Dial()
	}
}

func TestMustNewServer(t *testing.T) {
	var c GatewayConf
	assert.NoError(t, conf.FillDefault(&c))
	// avoid popup alert on MacOS for asking permissions
	c.DevServer.Host = "localhost"
	c.Host = "localhost"
	c.Port = 18881

	s := MustNewServer(c, WithDialer(func(conf zrpc.RpcClientConf) zrpc.Client {
		return zrpc.MustNewClient(conf, zrpc.WithDialOption(grpc.WithContextDialer(dialer())))
	}), WithHeaderProcessor(func(header http.Header) []string {
		return []string{"foo"}
	}))
	s.upstreams = []Upstream{
		{
			Mappings: []RouteMapping{
				{
					Method:  "get",
					Path:    "/deposit/:amount",
					RpcPath: "mock.DepositService/Deposit",
				},
			},
			Grpc: &zrpc.RpcClientConf{
				Endpoints: []string{"foo"},
				Timeout:   1000,
				Middlewares: zrpc.ClientMiddlewaresConf{
					Trace:      true,
					Duration:   true,
					Prometheus: true,
					Breaker:    true,
					Timeout:    true,
				},
			},
		},
	}

	assert.NoError(t, s.build())
	go s.Server.Start()
	defer s.Stop()

	waitForGateway(t, c)

	resp, err := httpc.Do(context.Background(), http.MethodGet, "http://localhost:18881/deposit/100", nil)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	resp, err = httpc.Do(context.Background(), http.MethodGet, "http://localhost:18881/deposit_fail/100", nil)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestServer_ensureUpstreamNames(t *testing.T) {
	var s = Server{
		upstreams: []Upstream{
			{
				Grpc: &zrpc.RpcClientConf{
					Target: "target",
				},
			},
		},
	}

	assert.NoError(t, s.ensureUpstreamNames())
	assert.Equal(t, "target", s.upstreams[0].Name)
}

func TestServer_ensureUpstreamNames_badEtcd(t *testing.T) {
	var s = Server{
		upstreams: []Upstream{
			{
				Grpc: &zrpc.RpcClientConf{
					Etcd: discov.EtcdConf{},
				},
			},
		},
	}

	logtest.PanicOnFatal(t)
	assert.Panics(t, func() {
		s.Start()
	})
}

func TestHttpToHttp(t *testing.T) {
	server := startTestServer(t)
	defer server.Close()

	var c GatewayConf
	assert.NoError(t, conf.FillDefault(&c))
	c.DevServer.Host = "localhost"
	c.Host = "localhost"
	c.Port = 18882

	s := MustNewServer(c)
	s.upstreams = []Upstream{
		{
			Name: "test",
			Mappings: []RouteMapping{
				{
					Method: "get",
					Path:   "/api/ping",
				},
			},
			Http: &HttpClientConf{
				Target:  "localhost:45678",
				Timeout: 3000,
			},
		},
		{
			Mappings: []RouteMapping{
				{
					Method: "get",
					Path:   "/ping",
				},
			},
			Http: &HttpClientConf{
				Target: "localhost:45678",
				Prefix: "/api",
			},
		},
	}

	go s.Start()
	defer s.Stop()

	waitForGateway(t, c)

	t.Run("/api/ping", func(t *testing.T) {
		resp, err := httpc.Do(context.Background(), http.MethodGet,
			"http://localhost:18882/api/ping", nil)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		body, err := io.ReadAll(resp.Body)
		if assert.NoError(t, err) {
			assert.Equal(t, "pong", string(body))
		}
	})

	t.Run("/ping", func(t *testing.T) {
		resp, err := httpc.Do(context.Background(), http.MethodGet,
			"http://localhost:18882/ping", nil)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		body, err := io.ReadAll(resp.Body)
		if assert.NoError(t, err) {
			assert.Equal(t, "pong", string(body))
		}
	})

	t.Run("no upstream", func(t *testing.T) {
		resp, err := httpc.Do(context.Background(), http.MethodGet,
			"http://localhost:18882/ping/bad", nil)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("method not allowed", func(t *testing.T) {
		resp, err := httpc.Do(context.Background(), http.MethodPost,
			"http://localhost:18882/api/ping", nil)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
	})
}

func TestHttpToHttpContentType(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
	}{
		{
			name:        "csv",
			contentType: "text/csv; charset=utf-8",
			body:        "id,amount\n1,100\n",
		},
		{
			name:        "html",
			contentType: "text/html; charset=utf-8",
			body:        "<html><body>Login</body></html>",
		},
		{
			name:        "json",
			contentType: "application/json; charset=utf-8",
			body:        `{"code":0}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", test.contentType)
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(test.body))
				}))
			defer upstream.Close()

			handler := new(Server).buildHttpHandler(&HttpClientConf{
				Target: upstream.Listener.Addr().String(),
			})

			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/test", nil)
			handler.ServeHTTP(w, r)

			resp := w.Result()
			defer resp.Body.Close()

			assert.Equal(t, http.StatusOK, resp.StatusCode)
			assert.Equal(t, []string{test.contentType}, resp.Header.Values("Content-Type"))
			assert.Equal(t, test.body, w.Body.String())
		})
	}
}

func TestHttpToHttpBadUpstream(t *testing.T) {
	var c GatewayConf
	assert.NoError(t, conf.FillDefault(&c))
	c.DevServer.Host = "localhost"
	c.Host = "localhost"
	c.Port = 18883

	s := MustNewServer(c)
	s.upstreams = []Upstream{
		{
			Mappings: []RouteMapping{
				{
					Method: "get",
					Path:   "/api/ping",
				},
			},
			Http: &HttpClientConf{
				Target: "localhost:45678",
				Prefix: "\x7f/api",
			},
		},
	}

	go s.Start()
	defer s.Stop()

	waitForGateway(t, c)

	t.Run("/api/ping", func(t *testing.T) {
		resp, err := httpc.Do(context.Background(), http.MethodGet,
			"http://localhost:18883/api/ping", nil)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})
}

func TestHttpToHttpBadWriter(t *testing.T) {
	t.Run("bad url", func(t *testing.T) {
		handler := new(Server).buildHttpHandler(&HttpClientConf{
			Target:  "http://example.com",
			Timeout: 3000,
		})
		w := httptest.NewRecorder()
		handler.ServeHTTP(&badResponseWriter{w},
			httptest.NewRequest(http.MethodGet, "http://localhost:18884", nil))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("bad url", func(t *testing.T) {
		var c GatewayConf
		assert.NoError(t, conf.FillDefault(&c))
		c.DevServer.Host = "localhost"
		c.Host = "localhost"
		c.Port = 18884

		s := MustNewServer(c)
		s.upstreams = []Upstream{
			{
				Mappings: []RouteMapping{
					{
						Method: "get",
						Path:   "/api/ping",
					},
				},
				Http: &HttpClientConf{
					Target: "localhost:45678",
					Prefix: "\x7f/api",
				},
			},
		}

		go s.Start()
		defer s.Stop()

		handler := new(Server).buildHttpHandler(&HttpClientConf{
			Target:  "localhost:18884",
			Timeout: 3000,
		})
		w := httptest.NewRecorder()
		handler.ServeHTTP(&badResponseWriter{w},
			httptest.NewRequest(http.MethodGet, "http://localhost:18884/api/ping", nil))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

// Handler function for the root route
func pingHandler(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("pong"))
}

func waitForGateway(t *testing.T, c GatewayConf) {
	t.Helper()
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	require.Eventually(t, func() bool {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err != nil {
			return false
		}
		conn.Close()
		return true
	}, 2*time.Second, 10*time.Millisecond, "gateway did not start on %s", addr)
}

func startTestServer(t *testing.T) *http.Server {
	http.HandleFunc("/api/ping", pingHandler)

	server := &http.Server{
		Addr:    ":45678",
		Handler: http.DefaultServeMux,
	}

	listener, err := net.Listen("tcp", server.Addr)
	require.NoError(t, err)
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("failed to start server: %v", err)
		}
	}()

	return server
}

type badResponseWriter struct {
	http.ResponseWriter
}

func (w *badResponseWriter) Write([]byte) (int, error) {
	return 0, errors.New("bad writer")
}

func TestHttpToHttpEmptyMapping(t *testing.T) {
	var c GatewayConf
	assert.NoError(t, conf.FillDefault(&c))
	c.DevServer.Host = "localhost"
	c.Host = "localhost"
	c.Port = 18886

	s := MustNewServer(c)
	s.upstreams = []Upstream{
		{
			Name: "test-empty",
			Mappings: []RouteMapping{
				{}, // empty mapping, no Method/Path
			},
			Http: &HttpClientConf{
				Target: "localhost:45678",
			},
		},
	}

	assert.Error(t, s.build())
}

func TestHttpToHttpWithMatch(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/ping", pingHandler)
	backendServer := &http.Server{
		Addr:    ":45679",
		Handler: mux,
	}
	go func() {
		if err := backendServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("failed to start backend server: %v", err)
		}
	}()
	defer backendServer.Close()

	time.Sleep(time.Millisecond * 100)

	var c GatewayConf
	assert.NoError(t, conf.FillDefault(&c))
	c.DevServer.Host = "localhost"
	c.Host = "localhost"
	c.Port = 18885

	s := MustNewServer(c)
	s.upstreams = []Upstream{
		{
			Name: "test-match",
			Mappings: []RouteMapping{
				{
					// new Match-based config
					Match: &Match{
						Method: "GET",
						Path:   "/api/ping",
					},
				},
			},
			Http: &HttpClientConf{
				Target:  "localhost:45679",
				Timeout: 3000,
			},
		},
		{
			Mappings: []RouteMapping{
				{
					// old flat config still works
					Method: "get",
					Path:   "/ping",
				},
			},
			Http: &HttpClientConf{
				Target: "localhost:45679",
				Prefix: "/api",
			},
		},
	}

	go s.Start()
	defer s.Stop()

	time.Sleep(time.Millisecond * 200)

	t.Run("match-based /api/ping", func(t *testing.T) {
		resp, err := httpc.Do(context.Background(), http.MethodGet,
			"http://localhost:18885/api/ping", nil)
		assert.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		body, err := io.ReadAll(resp.Body)
		if assert.NoError(t, err) {
			assert.Equal(t, "pong", string(body))
		}
	})

	t.Run("flat-config /ping", func(t *testing.T) {
		resp, err := httpc.Do(context.Background(), http.MethodGet,
			"http://localhost:18885/ping", nil)
		assert.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		body, err := io.ReadAll(resp.Body)
		if assert.NoError(t, err) {
			assert.Equal(t, "pong", string(body))
		}
	})

	t.Run("match method not allowed", func(t *testing.T) {
		resp, err := httpc.Do(context.Background(), http.MethodPost,
			"http://localhost:18885/api/ping", nil)
		assert.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
	})
}

func TestWithMiddleware(t *testing.T) {
	var callOrder []string

	firstMiddleware := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			callOrder = append(callOrder, "first-start")
			w.Header().Set("X-First-Middleware", "called")
			next(w, r)
			callOrder = append(callOrder, "first-end")
		}
	}

	secondMiddleware := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			callOrder = append(callOrder, "second-start")
			w.Header().Set("X-Second-Middleware", "called")
			next(w, r)
			callOrder = append(callOrder, "second-end")
		}
	}

	var c GatewayConf
	err := conf.FillDefault(&c)
	assert.Nil(t, err)
	// Test multiple middlewares in one call
	server1 := MustNewServer(c, WithMiddleware(firstMiddleware, secondMiddleware))
	assert.Len(t, server1.middlewares, 2, "Should have 2 middlewares from one call")
	// Test multiple middleware calls
	server2 := MustNewServer(c, WithMiddleware(firstMiddleware), WithMiddleware(secondMiddleware))
	assert.Len(t, server2.middlewares, 2, "Should have 2 middlewares from separate calls")
	// Test execution order (onion model)
	finalHandler := func(w http.ResponseWriter, r *http.Request) {
		callOrder = append(callOrder, "handler")
		w.WriteHeader(http.StatusOK)
	}

	testHandler := server1.buildChainHandler(finalHandler)
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/test", nil)
	testHandler(w, r)

	expectedOrder := []string{"first-start", "second-start", "handler", "second-end", "first-end"}
	assert.Equal(t, expectedOrder, callOrder, "Middleware execution should follow onion model")
	assert.Equal(t, "called", w.Header().Get("X-First-Middleware"))
	assert.Equal(t, "called", w.Header().Get("X-Second-Middleware"))
}
