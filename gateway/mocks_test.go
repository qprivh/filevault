package main

import (
	"context"

	authpb "filevault/proto/auth"
	filepb "filevault/proto/file"
	versionpb "filevault/proto/version"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// Mock Auth Client
type mockAuthClient struct {
	invalid bool
}

func (m *mockAuthClient) Register(ctx context.Context, in *authpb.RegisterRequest, opts ...grpc.CallOption) (*authpb.RegisterResponse, error) {
	return &authpb.RegisterResponse{UserId: "mock-user-id", Message: "ok"}, nil
}

func (m *mockAuthClient) Login(ctx context.Context, in *authpb.LoginRequest, opts ...grpc.CallOption) (*authpb.LoginResponse, error) {
	return &authpb.LoginResponse{AccessToken: "mock-token", UserId: "mock-user-id"}, nil
}

func (m *mockAuthClient) ValidateToken(ctx context.Context, in *authpb.ValidateRequest, opts ...grpc.CallOption) (*authpb.ValidateResponse, error) {
	if m.invalid || in.Token == "" {
		return &authpb.ValidateResponse{Valid: false}, nil
	}
	return &authpb.ValidateResponse{Valid: true, UserId: "mock-user-id", Email: "test@example.com"}, nil
}

func (m *mockAuthClient) SearchUsers(ctx context.Context, in *authpb.SearchUsersRequest, opts ...grpc.CallOption) (*authpb.SearchUsersResponse, error) {
	return &authpb.SearchUsersResponse{}, nil
}

// Mock File Client
type mockFileClient struct {
	notFound bool
}

func (m *mockFileClient) UploadFile(ctx context.Context, in *filepb.UploadRequest, opts ...grpc.CallOption) (*filepb.UploadResponse, error) {
	return &filepb.UploadResponse{FileId: "mock-file-id", Version: 1}, nil
}

func (m *mockFileClient) UploadFileStream(ctx context.Context, opts ...grpc.CallOption) (grpc.ClientStreamingClient[filepb.UploadChunk, filepb.UploadResponse], error) {
	return &mockUploadFileStream{}, nil
}

type mockUploadFileStream struct{}

func (m *mockUploadFileStream) Send(*filepb.UploadChunk) error { return nil }
func (m *mockUploadFileStream) CloseSend() error               { return nil }
func (m *mockUploadFileStream) Context() context.Context       { return context.Background() }
func (m *mockUploadFileStream) Header() (metadata.MD, error)   { return nil, nil }
func (m *mockUploadFileStream) Trailer() metadata.MD           { return nil }
func (m *mockUploadFileStream) SendMsg(any) error              { return nil }
func (m *mockUploadFileStream) RecvMsg(any) error              { return nil }
func (m *mockUploadFileStream) CloseAndRecv() (*filepb.UploadResponse, error) {
	return &filepb.UploadResponse{FileId: "mock-file-id", Version: 1, Status: "created"}, nil
}

func (m *mockFileClient) GetFile(ctx context.Context, in *filepb.GetFileRequest, opts ...grpc.CallOption) (*filepb.GetFileResponse, error) {
	if m.notFound {
		return nil, status.Error(codes.NotFound, "file not found")
	}
	return &filepb.GetFileResponse{FileId: in.FileId, Filename: "test.txt", Content: []byte("content")}, nil
}

func (m *mockFileClient) DeleteFile(ctx context.Context, in *filepb.DeleteFileRequest, opts ...grpc.CallOption) (*filepb.DeleteFileResponse, error) {
	return &filepb.DeleteFileResponse{Success: true}, nil
}

func (m *mockFileClient) ListFiles(ctx context.Context, in *filepb.ListFilesRequest, opts ...grpc.CallOption) (*filepb.ListFilesResponse, error) {
	return &filepb.ListFilesResponse{}, nil
}

func (m *mockFileClient) ListSharedFiles(ctx context.Context, in *filepb.ListSharedFilesRequest, opts ...grpc.CallOption) (*filepb.ListSharedFilesResponse, error) {
	return &filepb.ListSharedFilesResponse{}, nil
}

// Mock Version Client
type mockVersionClient struct{}

func (m *mockVersionClient) GetHistory(ctx context.Context, in *versionpb.GetHistoryRequest, opts ...grpc.CallOption) (*versionpb.GetHistoryResponse, error) {
	return &versionpb.GetHistoryResponse{}, nil
}

func (m *mockVersionClient) RevertToVersion(ctx context.Context, in *versionpb.RevertRequest, opts ...grpc.CallOption) (*versionpb.RevertResponse, error) {
	return &versionpb.RevertResponse{Success: true, NewVersion: 2}, nil
}

func (m *mockVersionClient) CompareVersions(ctx context.Context, in *versionpb.CompareRequest, opts ...grpc.CallOption) (*versionpb.CompareResponse, error) {
	return &versionpb.CompareResponse{}, nil
}
