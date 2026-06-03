package main

import (
	"log"
	"net"

	pb "filevault/proto/version"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	db := connectDB()
	defer db.Close()

	audit := newAuditClient(getEnv("AUDIT_SERVICE", "localhost:50054"))

	grpcServer := grpc.NewServer()
	pb.RegisterVersionServiceServer(grpcServer, &versionServer{
		db:    db,
		audit: audit,
	})
	reflection.Register(grpcServer)

	port := getEnv("GRPC_PORT", "50053")
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	log.Printf("version-service started on port %s", port)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
