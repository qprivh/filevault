package main

import (
	"context"

	authpb "filevault/proto/auth"
	conflictpb "filevault/proto/conflict"
	filepb "filevault/proto/file"
	permpb "filevault/proto/permission"
	teampb "filevault/proto/team"
	versionpb "filevault/proto/version"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ===== Auth =====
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
	return &authpb.SearchUsersResponse{
		Users: []*authpb.UserInfo{
			{Id: "user-1", Username: "alice", Email: "alice@test.com"},
			{Id: "user-2", Username: "bob", Email: "bob@test.com"},
		},
	}, nil
}

// ===== File =====
type mockFileClient struct {
	notFound bool
}

func (m *mockFileClient) GetFileStream(ctx context.Context, in *filepb.GetFileRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[filepb.FileChunk], error) {
	return nil, status.Error(codes.Unimplemented, "mock not implemented")
}

func (m *mockFileClient) UploadFile(ctx context.Context, in *filepb.UploadRequest, opts ...grpc.CallOption) (*filepb.UploadResponse, error) {
	return &filepb.UploadResponse{FileId: "mock-file-id", Version: 1}, nil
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
func (m *mockFileClient) ListFileTeams(ctx context.Context, in *filepb.ListFileTeamsRequest, opts ...grpc.CallOption) (*filepb.ListFileTeamsResponse, error) {
	return &filepb.ListFileTeamsResponse{}, nil
}

// ===== Version =====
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

// ===== Team =====
type mockTeamClient struct{}

func (m *mockTeamClient) CreateTeam(ctx context.Context, in *teampb.CreateTeamRequest, opts ...grpc.CallOption) (*teampb.CreateTeamResponse, error) {
	return &teampb.CreateTeamResponse{Team: &teampb.Team{Id: "mock-team-id", Name: in.Name}}, nil
}
func (m *mockTeamClient) GetTeam(ctx context.Context, in *teampb.GetTeamRequest, opts ...grpc.CallOption) (*teampb.GetTeamResponse, error) {
	return &teampb.GetTeamResponse{Team: &teampb.Team{Id: in.TeamId}}, nil
}
func (m *mockTeamClient) AddMember(ctx context.Context, in *teampb.AddMemberRequest, opts ...grpc.CallOption) (*teampb.AddMemberResponse, error) {
	return &teampb.AddMemberResponse{Success: true}, nil
}
func (m *mockTeamClient) RemoveMember(ctx context.Context, in *teampb.RemoveMemberRequest, opts ...grpc.CallOption) (*teampb.RemoveMemberResponse, error) {
	return &teampb.RemoveMemberResponse{Success: true}, nil
}
func (m *mockTeamClient) UpdateMemberRole(ctx context.Context, in *teampb.UpdateMemberRoleRequest, opts ...grpc.CallOption) (*teampb.UpdateMemberRoleResponse, error) {
	return &teampb.UpdateMemberRoleResponse{Success: true}, nil
}
func (m *mockTeamClient) ListTeamMembers(ctx context.Context, in *teampb.ListTeamMembersRequest, opts ...grpc.CallOption) (*teampb.ListTeamMembersResponse, error) {
	return &teampb.ListTeamMembersResponse{}, nil
}
func (m *mockTeamClient) ListUserTeams(ctx context.Context, in *teampb.ListUserTeamsRequest, opts ...grpc.CallOption) (*teampb.ListUserTeamsResponse, error) {
	return &teampb.ListUserTeamsResponse{}, nil
}

// ===== Permission =====
type mockPermissionClient struct{}

func (m *mockPermissionClient) GrantPermission(ctx context.Context, in *permpb.GrantPermissionRequest, opts ...grpc.CallOption) (*permpb.GrantPermissionResponse, error) {
	return &permpb.GrantPermissionResponse{Success: true, Id: "mock-perm-id"}, nil
}
func (m *mockPermissionClient) RevokePermission(ctx context.Context, in *permpb.RevokePermissionRequest, opts ...grpc.CallOption) (*permpb.RevokePermissionResponse, error) {
	return &permpb.RevokePermissionResponse{Success: true}, nil
}
func (m *mockPermissionClient) CheckPermission(ctx context.Context, in *permpb.CheckPermissionRequest, opts ...grpc.CallOption) (*permpb.CheckPermissionResponse, error) {
	return &permpb.CheckPermissionResponse{Allowed: true}, nil
}
func (m *mockPermissionClient) UpdatePermission(ctx context.Context, in *permpb.UpdatePermissionRequest, opts ...grpc.CallOption) (*permpb.UpdatePermissionResponse, error) {
	return &permpb.UpdatePermissionResponse{Success: true}, nil
}
func (m *mockPermissionClient) ListResourcePermissions(ctx context.Context, in *permpb.ListResourcePermissionsRequest, opts ...grpc.CallOption) (*permpb.ListResourcePermissionsResponse, error) {
	return &permpb.ListResourcePermissionsResponse{}, nil
}
func (m *mockPermissionClient) ListUserPermissions(ctx context.Context, in *permpb.ListUserPermissionsRequest, opts ...grpc.CallOption) (*permpb.ListUserPermissionsResponse, error) {
	return &permpb.ListUserPermissionsResponse{}, nil
}

// ===== Conflict =====
type mockConflictClient struct{}

func (m *mockConflictClient) DetectConflict(ctx context.Context, in *conflictpb.DetectConflictRequest, opts ...grpc.CallOption) (*conflictpb.DetectConflictResponse, error) {
	return &conflictpb.DetectConflictResponse{Created: false}, nil
}
func (m *mockConflictClient) GetConflict(ctx context.Context, in *conflictpb.GetConflictRequest, opts ...grpc.CallOption) (*conflictpb.GetConflictResponse, error) {
	return &conflictpb.GetConflictResponse{}, nil
}
func (m *mockConflictClient) ListUserConflicts(ctx context.Context, in *conflictpb.ListUserConflictsRequest, opts ...grpc.CallOption) (*conflictpb.ListUserConflictsResponse, error) {
	return &conflictpb.ListUserConflictsResponse{}, nil
}
func (m *mockConflictClient) ListFileConflicts(ctx context.Context, in *conflictpb.ListFileConflictsRequest, opts ...grpc.CallOption) (*conflictpb.ListFileConflictsResponse, error) {
	return &conflictpb.ListFileConflictsResponse{}, nil
}
func (m *mockConflictClient) ResolveConflict(ctx context.Context, in *conflictpb.ResolveConflictRequest, opts ...grpc.CallOption) (*conflictpb.ResolveConflictResponse, error) {
	return &conflictpb.ResolveConflictResponse{Success: true}, nil
}
func (m *mockConflictClient) AbandonConflict(ctx context.Context, in *conflictpb.AbandonConflictRequest, opts ...grpc.CallOption) (*conflictpb.AbandonConflictResponse, error) {
	return &conflictpb.AbandonConflictResponse{Success: true}, nil
}
