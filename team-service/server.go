package main

import (
	"context"
	"database/sql"
	"filevault/internal/audit"

	pb "filevault/proto/team"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type teamServer struct {
	pb.UnimplementedTeamServiceServer
	store TeamStore
	audit *audit.Client
}

func validRole(role string) bool {
	return role == "admin" || role == "editor" || role == "viewer"
}

func (s *teamServer) requireAdmin(ctx context.Context, teamID, userID string) error {
	role, err := s.store.MemberRole(ctx, teamID, userID)
	if err == sql.ErrNoRows {
		return status.Error(codes.PermissionDenied, "not a team member")
	}
	if err != nil {
		return status.Error(codes.Internal, "db error")
	}
	if role != "admin" {
		return status.Error(codes.PermissionDenied, "admin role required")
	}
	return nil
}

func (s *teamServer) CreateTeam(ctx context.Context, req *pb.CreateTeamRequest) (*pb.CreateTeamResponse, error) {
	if req.Name == "" {
		return nil, status.Error(codes.InvalidArgument, "team name is required")
	}

	tx, err := s.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to start transaction")
	}
	defer tx.Rollback()

	teamID, createdAt, err := s.store.InsertTeam(ctx, tx, req.Name, req.Description, req.UserId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create team: %v", err)
	}

	if err := s.store.InsertMember(ctx, tx, teamID, req.UserId, "admin"); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to add creator as admin: %v", err)
	}

	if err = tx.Commit(); err != nil {
		return nil, status.Error(codes.Internal, "commit failed")
	}

	s.audit.Log(ctx, s.store.DB(), req.UserId, "team_create", teamID, `{"name":"`+req.Name+`"}`)

	return &pb.CreateTeamResponse{
		Team: &pb.Team{
			Id: teamID, Name: req.Name, Description: req.Description,
			CreatedBy: req.UserId, CreatedAt: timeToString(createdAt),
		},
	}, nil
}

func (s *teamServer) GetTeam(ctx context.Context, req *pb.GetTeamRequest) (*pb.GetTeamResponse, error) {
	ok, err := s.store.IsMember(ctx, req.TeamId, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !ok {
		return nil, status.Error(codes.PermissionDenied, "not a team member")
	}

	team, err := s.store.GetTeamByID(ctx, req.TeamId)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "team not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.GetTeamResponse{Team: team}, nil
}

func (s *teamServer) AddMember(ctx context.Context, req *pb.AddMemberRequest) (*pb.AddMemberResponse, error) {
	if !validRole(req.Role) {
		return nil, status.Error(codes.InvalidArgument, "invalid role; allowed: admin, editor, viewer")
	}
	if err := s.requireAdmin(ctx, req.TeamId, req.UserId); err != nil {
		return nil, err
	}

	if err := s.store.AddTeamMember(ctx, req.TeamId, req.MemberId, req.Role); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to add member: %v", err)
	}

	s.audit.Log(ctx, s.store.DB(), req.UserId, "team_member_add", req.TeamId,
		`{"member":"`+req.MemberId+`","role":"`+req.Role+`"}`)

	return &pb.AddMemberResponse{Success: true, Message: "member added"}, nil
}

func (s *teamServer) RemoveMember(ctx context.Context, req *pb.RemoveMemberRequest) (*pb.RemoveMemberResponse, error) {
	if err := s.requireAdmin(ctx, req.TeamId, req.UserId); err != nil {
		return nil, err
	}

	ok, err := s.store.DeleteTeamMember(ctx, req.TeamId, req.MemberId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !ok {
		return nil, status.Error(codes.NotFound, "member not in team")
	}

	s.audit.Log(ctx, s.store.DB(), req.UserId, "team_member_remove", req.TeamId,
		`{"member":"`+req.MemberId+`"}`)

	return &pb.RemoveMemberResponse{Success: true, Message: "member removed"}, nil
}

func (s *teamServer) UpdateMemberRole(ctx context.Context, req *pb.UpdateMemberRoleRequest) (*pb.UpdateMemberRoleResponse, error) {
	if !validRole(req.NewRole) {
		return nil, status.Error(codes.InvalidArgument, "invalid role")
	}
	if err := s.requireAdmin(ctx, req.TeamId, req.UserId); err != nil {
		return nil, err
	}

	ok, err := s.store.UpdateMemberRole(ctx, req.TeamId, req.MemberId, req.NewRole)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !ok {
		return nil, status.Error(codes.NotFound, "member not found")
	}

	s.audit.Log(ctx, s.store.DB(), req.UserId, "team_role_update", req.TeamId,
		`{"member":"`+req.MemberId+`","new_role":"`+req.NewRole+`"}`)

	return &pb.UpdateMemberRoleResponse{Success: true, Message: "role updated"}, nil
}

func (s *teamServer) ListTeamMembers(ctx context.Context, req *pb.ListTeamMembersRequest) (*pb.ListTeamMembersResponse, error) {
	ok, err := s.store.IsMember(ctx, req.TeamId, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !ok {
		return nil, status.Error(codes.PermissionDenied, "not a team member")
	}

	members, err := s.store.ListTeamMembers(ctx, req.TeamId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.ListTeamMembersResponse{Members: members}, nil
}

func (s *teamServer) ListUserTeams(ctx context.Context, req *pb.ListUserTeamsRequest) (*pb.ListUserTeamsResponse, error) {
	teams, err := s.store.ListUserTeams(ctx, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.ListUserTeamsResponse{Teams: teams}, nil
}

func timeToString(v interface{}) string {
	if t, ok := v.(interface{ String() string }); ok {
		return t.String()
	}
	return ""
}
