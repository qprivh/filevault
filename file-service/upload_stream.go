package main

import (
	"io"

	pb "filevault/proto/file"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *fileServer) UploadFileStream(stream pb.FileService_UploadFileStreamServer) error {
	var metadata *pb.UploadMetadata
	content := make([]byte, 0)

	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		switch payload := chunk.Payload.(type) {
		case *pb.UploadChunk_Metadata:
			if metadata != nil {
				return status.Error(codes.InvalidArgument, "metadata already received")
			}
			metadata = payload.Metadata
		case *pb.UploadChunk_Chunk:
			if metadata == nil {
				return status.Error(codes.InvalidArgument, "metadata required before content chunks")
			}
			content = append(content, payload.Chunk...)
		default:
			return status.Error(codes.InvalidArgument, "empty chunk payload")
		}
	}

	if metadata == nil {
		return status.Error(codes.InvalidArgument, "upload metadata required")
	}

	resp, err := s.processUpload(stream.Context(), &pb.UploadRequest{
		Filename:       metadata.Filename,
		Content:        content,
		UserId:         metadata.UserId,
		TeamId:         metadata.TeamId,
		Comment:        metadata.Comment,
		BasedOnVersion: metadata.BasedOnVersion,
	})
	if err != nil {
		return err
	}

	return stream.SendAndClose(resp)
}
