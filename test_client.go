package main

import (
	"context"
	"fmt"
	"log"

	pb "filevault/proto/auth"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	conn, err := grpc.NewClient("localhost:50051",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Fatalf("connection failed: %v", err)
	}
	defer conn.Close()

	client := pb.NewAuthServiceClient(conn)
	ctx := context.Background()

	// Тест Register
	fmt.Println("=== Testing Register ===")
	regResp, err := client.Register(ctx, &pb.RegisterRequest{
		Username: "testuser",
		Email:    "test@example.com",
		Password: "password123",
	})
	if err != nil {
		log.Printf("Register error: %v", err)
	} else {
		fmt.Printf("UserID: %s\nMessage: %s\n", regResp.UserId, regResp.Message)
	}

	// Тест Login
	fmt.Println("\n=== Testing Login ===")
	loginResp, err := client.Login(ctx, &pb.LoginRequest{
		Email:    "test@example.com",
		Password: "password123",
	})
	if err != nil {
		log.Printf("Login error: %v", err)
	} else {
		fmt.Printf("AccessToken: %s...\nUserID: %s\n",
			loginResp.AccessToken[:20], loginResp.UserId)
	}

	// Тест ValidateToken
	fmt.Println("\n=== Testing ValidateToken ===")
	valResp, err := client.ValidateToken(ctx, &pb.ValidateRequest{
		Token: loginResp.AccessToken,
	})
	if err != nil {
		log.Printf("ValidateToken error: %v", err)
	} else {
		fmt.Printf("Valid: %v\nUserID: %s\nEmail: %s\n",
			valResp.Valid, valResp.UserId, valResp.Email)
	}
}
