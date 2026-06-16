package main

import (
	"log"
	"net"

	"filevault/internal/grpcutil"
	pb "filevault/proto/auth"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	db := connectDB()
	defer db.Close()

	audit := newAuditClient(getEnv("AUDIT_SERVICE", "localhost:50054"))

	serverOptions, err := grpcutil.ServerOptions()
	if err != nil {
		log.Fatalf("failed to configure gRPC server transport: %v", err)
	}
	grpcServer := grpc.NewServer(serverOptions...)
	pb.RegisterAuthServiceServer(grpcServer, &authServer{
		db:        db,
		jwtSecret: getEnv("JWT_SECRET", "change-me-in-production"),
		audit:     audit,
	})
	reflection.Register(grpcServer)

	port := getEnv("GRPC_PORT", "50051")
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	log.Printf("auth-service started on port %s (%s)", port, grpcutil.TLSModeDescription())
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
