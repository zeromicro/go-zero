package zrpc

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/internal/mock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func TestProxy(t *testing.T) {
	tests := []struct {
		name    string
		amount  float32
		res     *mock.DepositResponse
		errCode codes.Code
		errMsg  string
	}{
		{
			"invalid request with negative amount",
			-1.11,
			nil,
			codes.InvalidArgument,
			fmt.Sprintf("cannot deposit %v", -1.11),
		},
		{
			"valid request with non negative amount",
			0.00,
			&mock.DepositResponse{Ok: true},
			codes.OK,
			"",
		},
	}

	proxy := NewProxy("foo", WithDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())),
		WithDialOption(grpc.WithContextDialer(dialer(t))))
	conn, err := proxy.TakeConn(context.Background())
	require.NoError(t, err)
	defer conn.Close()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cached, err := proxy.TakeConn(context.Background())
			require.NoError(t, err)
			assert.Same(t, conn, cached)
			cli := mock.NewDepositServiceClient(conn)
			request := &mock.DepositRequest{Amount: tt.amount}
			response, err := cli.Deposit(context.Background(), request)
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

func TestRpcProxy_TakeConnNewClientFailed(t *testing.T) {
	proxy := NewProxy("foo", WithDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())),
		WithDialOption(grpc.WithBlock()),
		WithDialOption(grpc.WithTimeout(10*time.Millisecond)),
		WithDialOption(grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		})))
	_, err := proxy.TakeConn(context.Background())
	assert.ErrorContains(t, err, context.DeadlineExceeded.Error())
}
