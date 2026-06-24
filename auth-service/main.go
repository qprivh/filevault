package main

import (
	"filevault/internal/audit"
	"filevault/internal/db"
	"filevault/internal/tls"
	"log"
	"net"

	pb "filevault/proto/auth"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	db := connectDB()
	defer db.Close()

	auditClient := audit.NewClient()

	jwtSecret := getEnv("JWT_SECRET", "")
	if jwtSecret == "" {
		log.Fatalf("JWT_SECRET environment variable is required")
	}

	tlsOpt, err := tls.ServerOption()
	if err != nil {
		log.Fatalf("tls setup: %v", err)
	}
	grpcServer := grpc.NewServer(tlsOpt)
	pb.RegisterAuthServiceServer(grpcServer, &authServer{
		store:     newAuthStore(db),
		jwtSecret: jwtSecret,
		audit:     auditClient,
	})
	reflection.Register(grpcServer)

	port := getEnv("GRPC_PORT", "50051")
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	log.Printf("auth-service started on port %s", port)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}

func getEnv(key, fallback string) string {
	return db.GetEnv(key, fallback)
}
