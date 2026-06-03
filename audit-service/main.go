package main

import (
	"log"
	"net"

	pb "filevault/proto/audit"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	db := connectDB()
	defer db.Close()

	grpcServer := grpc.NewServer()
	pb.RegisterAuditServiceServer(grpcServer, &auditServer{db: db})
	reflection.Register(grpcServer)

	port := getEnv("GRPC_PORT", "50054")
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	log.Printf("audit-service started on port %s", port)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
