package main

import (
	"context"
	"os"

	filepb "filevault/proto/file"
)

const uploadStreamChunkSize = 64 * 1024

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func (gw *Gateway) uploadFileStream(ctx context.Context, metadata *filepb.UploadMetadata, content []byte) (*filepb.UploadResponse, error) {
	stream, err := gw.fileClient.UploadFileStream(ctx)
	if err != nil {
		return nil, err
	}

	if err := stream.Send(&filepb.UploadChunk{
		Payload: &filepb.UploadChunk_Metadata{Metadata: metadata},
	}); err != nil {
		return nil, err
	}

	for offset := 0; offset < len(content); offset += uploadStreamChunkSize {
		end := offset + uploadStreamChunkSize
		if end > len(content) {
			end = len(content)
		}
		if err := stream.Send(&filepb.UploadChunk{
			Payload: &filepb.UploadChunk_Chunk{Chunk: content[offset:end]},
		}); err != nil {
			return nil, err
		}
	}

	return stream.CloseAndRecv()
}
