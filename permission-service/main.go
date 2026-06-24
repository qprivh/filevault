package main

import (
	"log"
	"filevault/internal/audit"
	"filevault/internal/tls"
	"net"

	pb "filevault/proto/permission"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	db := connectDB()
	defer db.Close()

	auditClient := audit.NewClient()

	tlsOpt, err := tls.ServerOption()
	if err != nil {
		log.Fatalf("tls setup: %v", err)
	}
	grpcServer := grpc.NewServer(tlsOpt)
	pb.RegisterPermissionServiceServer(grpcServer, &permissionServer{
		store: newPermStore(db),
		audit: auditClient,
	})
	reflection.Register(grpcServer)

	port := getEnv("GRPC_PORT", "50056")
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	log.Printf("permission-service started on port %s", port)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
