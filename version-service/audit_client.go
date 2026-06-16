package main

import (
	"context"
	"log"
	"time"

	"filevault/internal/grpcutil"
	pb "filevault/proto/audit"

	"google.golang.org/grpc"
)

type AuditClient struct {
	client pb.AuditServiceClient
}

func newAuditClient(addr string) *AuditClient {
	if addr == "" {
		return nil
	}
	dialOptions, err := grpcutil.ClientDialOptions()
	if err != nil {
		log.Printf("gRPC client transport configuration failed: %v", err)
		return nil
	}
	conn, err := grpc.NewClient(addr, dialOptions...)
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
