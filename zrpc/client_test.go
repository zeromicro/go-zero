package zrpc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/core/discov"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/internal/mock"
	"github.com/zeromicro/go-zero/zrpc/internal/balancer/consistenthash"
	"github.com/zeromicro/go-zero/zrpc/internal/balancer/p2c"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/resolver/manual"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func init() {
	logx.Disable()
}

func dialer(t *testing.T) func(context.Context, string) (net.Conn, error) {
	t.Helper()
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	mock.RegisterDepositServiceServer(server, &mock.DepositServer{})

	t.Cleanup(server.Stop)
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()

	return func(context.Context, string) (net.Conn, error) {
		return listener.Dial()
	}
}

func TestNewClientWithScopedIPv6Endpoint(t *testing.T) {
	const endpoint = "[fe80::1%en0]:8080"
	dial := dialer(t)
	addresses := make(chan string, 1)
	client, err := NewClient(RpcClientConf{
		Endpoints: []string{endpoint},
	}, WithDialOption(grpc.WithContextDialer(func(ctx context.Context, addr string) (net.Conn, error) {
		select {
		case addresses <- addr:
		default:
		}
		return dial(ctx, addr)
	})))
	require.NoError(t, err)
	t.Cleanup(func() { client.Conn().Close() })
	select {
	case addr := <-addresses:
		assert.Equal(t, endpoint, addr)
	default:
		t.Fatal("client connected without calling the dialer")
	}
}

func TestDepositServer_Deposit(t *testing.T) {
	tests := []struct {
		name    string
		amount  float32
		timeout time.Duration
		res     *mock.DepositResponse
		errCode codes.Code
		errMsg  string
	}{
		{
			name:    "invalid request with negative amount",
			amount:  -1.11,
			errCode: codes.InvalidArgument,
			errMsg:  fmt.Sprintf("cannot deposit %v", -1.11),
		},
		{
			name:    "valid request with non negative amount",
			res:     &mock.DepositResponse{Ok: true},
			errCode: codes.OK,
		},
		{
			name:    "valid request with long handling time",
			amount:  500,
			errCode: codes.DeadlineExceeded,
			// gRPC error message format varies across versions; only check the code
		},
		{
			name:    "valid request with timeout call option",
			amount:  500,
			timeout: time.Second * 3,
			res:     &mock.DepositResponse{Ok: true},
			errCode: codes.OK,
			errMsg:  "",
		},
	}

	directClient := MustNewClient(
		RpcClientConf{
			Endpoints: []string{"foo"},
			App:       "foo",
			Token:     "bar",
			Timeout:   250,
			Middlewares: ClientMiddlewaresConf{
				Trace:      true,
				Duration:   true,
				Prometheus: true,
				Breaker:    true,
				Timeout:    true,
			},
		},
		WithDialOption(grpc.WithContextDialer(dialer(t))),
		WithUnaryClientInterceptor(func(ctx context.Context, method string, req, reply any,
			cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			return invoker(ctx, method, req, reply, cc, opts...)
		}),
	)
	nonBlockClient := MustNewClient(
		RpcClientConf{
			Endpoints: []string{"foo"},
			App:       "foo",
			Token:     "bar",
			Timeout:   250,
			NonBlock:  true,
			Middlewares: ClientMiddlewaresConf{
				Trace:      true,
				Duration:   true,
				Prometheus: true,
				Breaker:    true,
				Timeout:    true,
			},
		},
		WithDialOption(grpc.WithContextDialer(dialer(t))),
		WithUnaryClientInterceptor(func(ctx context.Context, method string, req, reply any,
			cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			return invoker(ctx, method, req, reply, cc, opts...)
		}),
	)
	tarConfClient := MustNewClient(
		RpcClientConf{
			Target:        "foo",
			App:           "foo",
			Token:         "bar",
			Timeout:       250,
			KeepaliveTime: time.Second * 15,
			Middlewares: ClientMiddlewaresConf{
				Trace:      true,
				Duration:   true,
				Prometheus: true,
				Breaker:    true,
				Timeout:    true,
			},
		},
		WithDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())),
		WithDialOption(grpc.WithContextDialer(dialer(t))),
		WithUnaryClientInterceptor(func(ctx context.Context, method string, req, reply any,
			cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			return invoker(ctx, method, req, reply, cc, opts...)
		}),
	)
	targetClient, err := NewClientWithTarget("foo",
		WithDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())),
		WithDialOption(grpc.WithContextDialer(dialer(t))), WithUnaryClientInterceptor(
			func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn,
				invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
				return invoker(ctx, method, req, reply, cc, opts...)
			}), WithTimeout(250*time.Millisecond))
	require.NoError(t, err)
	clients := []Client{
		directClient,
		nonBlockClient,
		tarConfClient,
		targetClient,
	}
	for _, client := range clients {
		t.Cleanup(func() { client.Conn().Close() })
	}
	DontLogClientContentForMethod("foo")
	SetClientSlowThreshold(time.Second)

	for _, tt := range tests {
		tt := tt
		for _, client := range clients {
			client := client
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()

				cli := mock.NewDepositServiceClient(client.Conn())
				request := &mock.DepositRequest{Amount: tt.amount}

				var (
					ctx      = context.Background()
					response *mock.DepositResponse
					err      error
				)

				if tt.timeout > 0 {
					response, err = cli.Deposit(ctx, request, WithCallTimeout(tt.timeout))
				} else {
					response, err = cli.Deposit(ctx, request)
				}

				assert.Equal(t, tt.errCode, status.Code(err))
				if tt.errMsg != "" {
					assert.Equal(t, tt.errMsg, status.Convert(err).Message())
				}
				if tt.res == nil {
					assert.Nil(t, response)
				} else {
					require.NotNil(t, response)
					assert.Equal(t, tt.res.GetOk(), response.GetOk())
				}
			})
		}
	}
}

func TestNewClientWithError(t *testing.T) {
	_, err := NewClient(
		RpcClientConf{
			App:     "foo",
			Token:   "bar",
			Timeout: 1000,
		},
		WithDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())),
		WithUnaryClientInterceptor(func(ctx context.Context, method string, req, reply any,
			cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			return invoker(ctx, method, req, reply, cc, opts...)
		}),
	)
	assert.NotNil(t, err)

	_, err = NewClient(
		RpcClientConf{
			Etcd: discov.EtcdConf{
				Hosts: []string{"localhost:2379"},
				Key:   "mock",
			},
			App:     "foo",
			Token:   "bar",
			Timeout: 1,
		},
		// Keep discovery empty without connecting to a local etcd server.
		WithDialOption(grpc.WithResolvers(manual.NewBuilderWithScheme("etcd"))),
		WithDialOption(grpc.WithTimeout(10*time.Millisecond)),
		WithDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())),
		WithUnaryClientInterceptor(func(ctx context.Context, method string, req, reply any,
			cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			return invoker(ctx, method, req, reply, cc, opts...)
		}),
	)
	assert.ErrorContains(t, err, context.DeadlineExceeded.Error())
}

func TestNewClientWithTarget(t *testing.T) {
	_, err := NewClientWithTarget("",
		WithDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())),
		WithUnaryClientInterceptor(func(ctx context.Context, method string, req, reply any,
			cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			return invoker(ctx, method, req, reply, cc, opts...)
		}))

	assert.NotNil(t, err)
}

func TestMakeLBServiceConfig(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "empty name uses default p2c",
			input:    "",
			expected: fmt.Sprintf(`{"loadBalancingPolicy":"%s"}`, p2c.Name),
		},
		{
			name:     "custom balancer name",
			input:    "consistent_hash",
			expected: `{"loadBalancingPolicy":"consistent_hash"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := makeLBServiceConfig(tt.input)
			if got != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, got)
			}
		})
	}
}

func TestSetHashKey(t *testing.T) {
	ctx := context.Background()
	key := "abc123"

	ctx = SetHashKey(ctx, key)
	got := consistenthash.GetHashKey(ctx)
	assert.Equal(t, key, got)

	assert.Empty(t, consistenthash.GetHashKey(context.Background()))
}
