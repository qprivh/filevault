package main

import (
	"context"
	"log"
	"time"

	pb "filevault/proto/conflict"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type ConflictClient struct {
	client pb.ConflictServiceClient
}

func newConflictClient(addr string) *ConflictClient {
	if addr == "" {
		return nil
	}
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Printf("conflict client connection failed: %v", err)
		return nil
	}
	return &ConflictClient{client: pb.NewConflictServiceClient(conn)}
}

// Detect — синхронный вызов (в отличие от audit, мы ждём результата!)
func (c *ConflictClient) Detect(ctx context.Context, fileID, userID string,
	basedOn, current int32, content []byte, hash string) (string, error) {

	if c == nil {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	resp, err := c.client.DetectConflict(ctx, &pb.DetectConflictRequest{
		FileId:         fileID,
		UserId:         userID,
		BasedOnVersion: basedOn,
		CurrentVersion: current,
		Content:        content,
		ContentHash:    hash,
	})
	if err != nil {
		return "", err
	}
	if !resp.Created {
		return "", nil
	}
	return resp.ConflictId, nil
}
