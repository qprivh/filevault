package main

import (
	"log"
	"net"
	"os"

	"filevault/internal/grpcutil"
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

	audit := newAuditClient(getEnv("AUDIT_SERVICE", "localhost:50054"))
	conflict := newConflictClient(getEnv("CONFLICT_SERVICE", "localhost:50057"))

	serverOptions, err := grpcutil.ServerOptions()
	if err != nil {
		log.Fatalf("failed to configure gRPC server transport: %v", err)
	}
	grpcServer := grpc.NewServer(serverOptions...)
	pb.RegisterFileServiceServer(grpcServer, &fileServer{
		db:          db,
		storageRoot: storageRoot,
		audit:       audit,
		conflict:    conflict,
	})
	reflection.Register(grpcServer)

	port := getEnv("GRPC_PORT", "50052")
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	log.Printf("file-service started on port %s (%s)", port, grpcutil.TLSModeDescription())
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
