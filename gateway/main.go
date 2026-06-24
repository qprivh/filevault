package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"filevault/internal/tls"
	authpb "filevault/proto/auth"
	conflictpb "filevault/proto/conflict"
	filepb "filevault/proto/file"
	permpb "filevault/proto/permission"
	teampb "filevault/proto/team"
	versionpb "filevault/proto/version"

	"google.golang.org/grpc"
)

func grpcConn(addr string) *grpc.ClientConn {
	dialOpt, err := tls.DialOption()
	if err != nil {
		log.Fatalf("gateway tls dial option: %v", err)
	}
	cb := newCircuitBreaker()
	conn, err := grpc.NewClient(addr, dialOpt,
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(110*1024*1024),
			grpc.MaxCallSendMsgSize(110*1024*1024),
		),
		grpc.WithUnaryInterceptor(
			func(ctx context.Context, method string, req, reply interface{},
				cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
				return retryInterceptor(2, 100*time.Millisecond)(
					ctx, method, req, reply, cc,
					func(ctx context.Context, method string, req, reply interface{},
						cc *grpc.ClientConn, opts ...grpc.CallOption) error {
						return cb.call(ctx, method, req, reply, cc, invoker, opts...)
					}, opts...)
			}),
	)
	if err != nil {
		log.Fatalf("failed to connect to %s: %v", addr, err)
	}
	return conn
}

func main() {
	authConn := grpcConn(getEnv("AUTH_SERVICE", "localhost:50051"))
	defer authConn.Close()

	fileConn := grpcConn(getEnv("FILE_SERVICE", "localhost:50052"))
	defer fileConn.Close()

	versionConn := grpcConn(getEnv("VERSION_SERVICE", "localhost:50053"))
	defer versionConn.Close()

	teamConn := grpcConn(getEnv("TEAM_SERVICE", "localhost:50055"))
	defer teamConn.Close()

	permConn := grpcConn(getEnv("PERMISSION_SERVICE", "localhost:50056"))
	defer permConn.Close()

	conflictConn := grpcConn(getEnv("CONFLICT_SERVICE", "localhost:50057"))
	defer conflictConn.Close()

	gw := &Gateway{
		authClient:       authpb.NewAuthServiceClient(authConn),
		fileClient:       filepb.NewFileServiceClient(fileConn),
		versionClient:    versionpb.NewVersionServiceClient(versionConn),
		teamClient:       teampb.NewTeamServiceClient(teamConn),
		permissionClient: permpb.NewPermissionServiceClient(permConn),
		conflictClient:   conflictpb.NewConflictServiceClient(conflictConn),
	}

	port := getEnv("PORT", "8080")
	log.Printf("api-gateway started on port %s", port)
	if err := http.ListenAndServe(":"+port, gw.setupRoutes()); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
