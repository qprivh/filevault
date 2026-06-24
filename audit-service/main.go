package main

import (
	"context"
	"filevault/internal/db"
	"filevault/internal/tls"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	pb "filevault/proto/audit"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	db := connectDB()
	defer db.Close()

	// 0.7 — Запускаем outbox worker
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	worker := NewOutboxWorker(db)
	go worker.Run(ctx)

	// Graceful shutdown при SIGTERM/SIGINT
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		log.Printf("shutdown signal received")
		cancel()
	}()

	tlsOpt, err := tls.ServerOption()
	if err != nil {
		log.Fatalf("tls setup: %v", err)
	}
	grpcServer := grpc.NewServer(tlsOpt)
	pb.RegisterAuditServiceServer(grpcServer, &auditServer{store: newAuditStore(db)})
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

func getEnv(key, fallback string) string {
	return db.GetEnv(key, fallback)
}
