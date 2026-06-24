package main

import (
	"filevault/internal/audit"
	"filevault/internal/authz"
	"filevault/internal/db"
	"filevault/internal/tls"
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

	auditClient := audit.NewClient()
	authzChecker := authz.NewChecker(db)
	conflict := newConflictClient(getEnv("CONFLICT_SERVICE", "localhost:50057"))

	tlsOpt, err := tls.ServerOption()
	if err != nil {
		log.Fatalf("tls setup: %v", err)
	}
	grpcServer := grpc.NewServer(tlsOpt,
		grpc.MaxRecvMsgSize(110*1024*1024),
		grpc.MaxSendMsgSize(110*1024*1024),
	)
	pb.RegisterFileServiceServer(grpcServer, &fileServer{
		store:       newStore(db, storageRoot, auditClient, authzChecker),
		storageRoot: storageRoot,
		audit:       auditClient,
		conflict:    conflict,
		authz:       authzChecker,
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

func getEnv(key, fallback string) string {
	return db.GetEnv(key, fallback)
}
