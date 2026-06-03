package main

import (
	"context"
	"log"
	"time"

	pb "filevault/proto/audit"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type AuditClient struct {
	client pb.AuditServiceClient
}

func newAuditClient(addr string) *AuditClient {
	if addr == "" {
		return nil
	}
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Printf("audit client connection failed: %v", err)
		return nil
	}
	return &AuditClient{client: pb.NewAuditServiceClient(conn)}
}

// Log — отправляет лог асинхронно, не блокирует
func (a *AuditClient) Log(userID, action, resourceID, details string) {
	if a == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, err := a.client.LogAction(ctx, &pb.LogActionRequest{
			UserId:     userID,
			Action:     action,
			ResourceId: resourceID,
			Details:    details,
		})
		if err != nil {
			log.Printf("audit log failed: %v", err)
		}
	}()
}
