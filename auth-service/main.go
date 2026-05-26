package main

import (
	"log"
	"net"
	"os"

	pb "filevault/proto/auth"

	"google.golang.org/grpc"
)

func main() {
	// Подключаемся к БД
	db := connectDB()
	defer db.Close()

	// Создаём gRPC сервер
	grpcServer := grpc.NewServer()

	// Регистрируем наш сервис
	pb.RegisterAuthServiceServer(grpcServer, &authServer{
		db:        db,
		jwtSecret: getEnv("JWT_SECRET", "change-me-in-production"),
	})

	// Слушаем на порту 50051
	port := getEnv("GRPC_PORT", "50051")
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	log.Printf("auth-service started on port %s", port)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}

	_ = os.Getenv // убирает предупреждение компилятора
}
