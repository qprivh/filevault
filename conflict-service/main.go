package main

import (
	"log"
	"filevault/internal/audit"
	"net"

	pb "filevault/proto/conflict"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	db := connectDB()
	defer db.Close()

	auditClient := audit.NewClient()

	grpcServer := grpc.NewServer()
	pb.RegisterConflictServiceServer(grpcServer, &conflictServer{
		db:    db,
		audit: auditClient,
	})
	reflection.Register(grpcServer)

	port := getEnv("GRPC_PORT", "50057")
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	log.Printf("conflict-service started on port %s", port)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
