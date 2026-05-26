package main

import (
	"log"
	"net"
	"os"

	pb "filevault/proto/file"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	db := connectDB()
	defer db.Close()

	storageRoot := getEnv("STORAGE_ROOT", "./storage")
	if err := os.MkdirAll(storageRoot, 0755); err != nil {
		log.Fatalf("failed to create storage dir: %v", err)
	}

	grpcServer := grpc.NewServer()
	pb.RegisterFileServiceServer(grpcServer, &fileServer{
		db:          db,
		storageRoot: storageRoot,
	})
	reflection.Register(grpcServer)

	port := getEnv("GRPC_PORT", "50052")
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	log.Printf("file-service started on port %s", port)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
