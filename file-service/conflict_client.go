package main

import (
	"context"
	"log"
	"time"

	"filevault/internal/tls"
	pb "filevault/proto/conflict"

	"google.golang.org/grpc"
)

type ConflictClient struct {
	client pb.ConflictServiceClient
}

func newConflictClient(addr string) *ConflictClient {
	if addr == "" {
		return nil
	}
	dialOpt, err := tls.DialOption()
	if err != nil {
		log.Printf("conflict client tls dial option failed: %v", err)
		return nil
	}
	conn, err := grpc.NewClient(addr, dialOpt)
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
