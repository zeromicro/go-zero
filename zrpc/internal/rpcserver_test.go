package internal

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/proc"
	"github.com/zeromicro/go-zero/internal/mock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
)

func TestRpcServer(t *testing.T) {
	const addr = "localhost:54321"
	server := NewRpcServer(addr, WithRpcHealth(true))
	server.SetName("mock")
	registered := make(chan *grpc.Server, 1)
	done := make(chan error, 1)
	go func() {
		done <- server.Start(func(server *grpc.Server) {
			mock.RegisterDepositServiceServer(server, new(mock.DepositServer))
			registered <- server
		})
	}()

	var grpcServer *grpc.Server
	select {
	case grpcServer = <-registered:
	case err := <-done:
		t.Fatalf("RPC server exited before registration: %v", err)
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if !assert.NoError(t, err) {
		return
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client := grpc_health_v1.NewHealthClient(conn)
	resp, err := client.Check(ctx, &grpc_health_v1.HealthCheckRequest{}, grpc.WaitForReady(true))
	if assert.NoError(t, err) {
		assert.Equal(t, grpc_health_v1.HealthCheckResponse_SERVING, resp.GetStatus())
	}
	grpcServer.GracefulStop()
	proc.Shutdown()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("RPC server did not stop")
	}
}

func TestRpcServer_WithBadAddress(t *testing.T) {
	server := NewRpcServer("localhost:111111", WithRpcHealth(true))
	server.SetName("mock")
	err := server.Start(func(server *grpc.Server) {
		mock.RegisterDepositServiceServer(server, new(mock.DepositServer))
	})
	assert.NotNil(t, err)

	proc.WrapUp()
}
