package spec

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/interop/grpc_testing"
	"google.golang.org/grpc/metadata"
	grpcstatus "google.golang.org/grpc/status"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

// callee is a gRPC service. canceled receives a value when a client leaves.
type callee struct {
	grpc_testing.UnimplementedTestServiceServer
	canceled chan struct{}
}

// UnaryCall fails on demand, and otherwise gives back what it received.
func (c *callee) UnaryCall(ctx context.Context, r *grpc_testing.SimpleRequest) (*grpc_testing.SimpleResponse, error) {
	if wanted := r.GetResponseStatus(); wanted != nil {
		return nil, grpcstatus.Error(codes.Code(wanted.GetCode()), wanted.GetMessage()) // #nosec G115 -- a code of the test
	}
	received, _ := metadata.FromIncomingContext(ctx)
	method, _ := grpc.Method(ctx)
	_ = grpc.SetTrailer(ctx, metadata.Pairs("method", method))
	return &grpc_testing.SimpleResponse{
		Payload:  r.GetPayload(),
		Hostname: strings.Join(received.Get(":authority"), ","),
		Username: strings.Join(received.Get("x-consumer-name"), ","),
		ServerId: strings.Join(received.Get("x-forwarded-port"), ","),
		// The credentials that the service received.
		OauthScope: strings.Join(received.Get("authorization"), ","),
	}, nil
}

func (c *callee) StreamingInputCall(stream grpc_testing.TestService_StreamingInputCallServer) error {
	var size int
	for {
		message, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return stream.SendAndClose(&grpc_testing.StreamingInputCallResponse{AggregatedPayloadSize: int32(size)}) // #nosec G115 -- a few megabytes
		}
		if err != nil {
			return err
		}
		size += len(message.GetPayload().GetBody())
	}
}

// FullDuplexCall answers each message as it comes.
func (c *callee) FullDuplexCall(stream grpc_testing.TestService_FullDuplexCallServer) error {
	for {
		message, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			c.canceled <- struct{}{}
			return err
		}
		if err := stream.Send(&grpc_testing.StreamingOutputCallResponse{Payload: message.GetPayload()}); err != nil {
			return err
		}
	}
}

// serveGRPC starts a gRPC server that the gateway can call.
func serveGRPC(t *testing.T, service *callee) (host, port string, checks *health.Server) {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	checks = health.NewServer()
	grpc_testing.RegisterTestServiceServer(server, service)
	grpc_health_v1.RegisterHealthServer(server, checks)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	if host, err = os.Hostname(); err != nil {
		t.Fatal(err)
	}
	if _, port, err = net.SplitHostPort(listener.Addr().String()); err != nil {
		t.Fatal(err)
	}
	return host, port, checks
}

func dial(t *testing.T, address, authority string, security credentials.TransportCredentials) grpc_testing.TestServiceClient {
	t.Helper()
	return grpc_testing.NewTestServiceClient(connect(t, address, authority, security))
}

func dialGateway(t *testing.T, authority string) grpc_testing.TestServiceClient {
	t.Helper()
	return dial(t, strings.TrimPrefix(stack.Gateway, "http://"), authority, insecure.NewCredentials())
}

func connect(t *testing.T, address, authority string, security credentials.TransportCredentials) *grpc.ClientConn {
	t.Helper()
	connection, err := grpc.NewClient(address, grpc.WithTransportCredentials(security), grpc.WithAuthority(authority))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	return connection
}
