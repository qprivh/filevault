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
	db    *sql.DB
	audit *audit.Client
}

// validRole — проверяет что роль допустима
func validRole(role string) bool {
	return role == "admin" || role == "editor" || role == "viewer"
}

// isMember — проверяет состоит ли пользователь в команде
func (s *teamServer) isMember(ctx context.Context, teamID, userID string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM team_members WHERE team_id = $1 AND user_id = $2)`,
		teamID, userID,
	).Scan(&exists)
	return exists, err
}

// memberRole — возвращает роль пользователя в команде
func (s *teamServer) memberRole(ctx context.Context, teamID, userID string) (string, error) {
	var role string
	err := s.db.QueryRowContext(ctx,
		`SELECT role FROM team_members WHERE team_id = $1 AND user_id = $2`,
		teamID, userID,
	).Scan(&role)
	return role, err
}

// requireAdmin — возвращает ошибку если пользователь не admin
func (s *teamServer) requireAdmin(ctx context.Context, teamID, userID string) error {
	role, err := s.memberRole(ctx, teamID, userID)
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

// ===== CreateTeam =====

func (s *teamServer) CreateTeam(ctx context.Context, req *pb.CreateTeamRequest) (*pb.CreateTeamResponse, error) {
	if req.Name == "" {
		return nil, status.Error(codes.InvalidArgument, "team name is required")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to start transaction")
	}
	defer tx.Rollback()

	var teamID string
	var createdAt interface{}
	err = tx.QueryRowContext(ctx,
		`INSERT INTO teams (name, description, owner_id)
		 VALUES ($1, $2, $3)
		 RETURNING id, created_at`,
		req.Name, req.Description, req.UserId,
	).Scan(&teamID, &createdAt)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create team: %v", err)
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO team_members (team_id, user_id, role) VALUES ($1, $2, $3)`,
		teamID, req.UserId, "admin",
	)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to add creator as admin: %v", err)
	}

	if err = tx.Commit(); err != nil {
		return nil, status.Error(codes.Internal, "commit failed")
	}

	s.audit.Log(ctx, s.db, req.UserId, "team_create", teamID, `{"name":"`+req.Name+`"}`)

	return &pb.CreateTeamResponse{
		Team: &pb.Team{
			Id:          teamID,
			Name:        req.Name,
			Description: req.Description,
			CreatedBy:   req.UserId,
			CreatedAt:   timeToString(createdAt),
		},
	}, nil
}

// ===== GetTeam =====

func (s *teamServer) GetTeam(ctx context.Context, req *pb.GetTeamRequest) (*pb.GetTeamResponse, error) {
	ok, err := s.isMember(ctx, req.TeamId, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !ok {
		return nil, status.Error(codes.PermissionDenied, "not a team member")
	}

	team := &pb.Team{}
	var createdAt interface{}
	err = s.db.QueryRowContext(ctx,
		`SELECT id, name, COALESCE(description, ''), owner_id, created_at
		 FROM teams WHERE id = $1`,
		req.TeamId,
	).Scan(&team.Id, &team.Name, &team.Description, &team.CreatedBy, &createdAt)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "team not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	team.CreatedAt = timeToString(createdAt)

	return &pb.GetTeamResponse{Team: team}, nil
}

// ===== AddMember =====

func (s *teamServer) AddMember(ctx context.Context, req *pb.AddMemberRequest) (*pb.AddMemberResponse, error) {
	if !validRole(req.Role) {
		return nil, status.Error(codes.InvalidArgument, "invalid role; allowed: admin, editor, viewer")
	}
	if err := s.requireAdmin(ctx, req.TeamId, req.UserId); err != nil {
		return nil, err
	}

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO team_members (team_id, user_id, role) VALUES ($1, $2, $3)`,
		req.TeamId, req.MemberId, req.Role,
	)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to add member: %v", err)
	}

	s.audit.Log(ctx, s.db, req.UserId, "team_member_add", req.TeamId,
		`{"member":"`+req.MemberId+`","role":"`+req.Role+`"}`)

	return &pb.AddMemberResponse{Success: true, Message: "member added"}, nil
}

// ===== RemoveMember =====

func (s *teamServer) RemoveMember(ctx context.Context, req *pb.RemoveMemberRequest) (*pb.RemoveMemberResponse, error) {
	if err := s.requireAdmin(ctx, req.TeamId, req.UserId); err != nil {
		return nil, err
	}

	res, err := s.db.ExecContext(ctx,
		`DELETE FROM team_members WHERE team_id = $1 AND user_id = $2`,
		req.TeamId, req.MemberId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return nil, status.Error(codes.NotFound, "member not in team")
	}

	s.audit.Log(ctx, s.db, req.UserId, "team_member_remove", req.TeamId,
		`{"member":"`+req.MemberId+`"}`)

	return &pb.RemoveMemberResponse{Success: true, Message: "member removed"}, nil
}

// ===== UpdateMemberRole =====

func (s *teamServer) UpdateMemberRole(ctx context.Context, req *pb.UpdateMemberRoleRequest) (*pb.UpdateMemberRoleResponse, error) {
	if !validRole(req.NewRole) {
		return nil, status.Error(codes.InvalidArgument, "invalid role")
	}
	if err := s.requireAdmin(ctx, req.TeamId, req.UserId); err != nil {
		return nil, err
	}

	res, err := s.db.ExecContext(ctx,
		`UPDATE team_members SET role = $1 WHERE team_id = $2 AND user_id = $3`,
		req.NewRole, req.TeamId, req.MemberId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return nil, status.Error(codes.NotFound, "member not found")
	}

	s.audit.Log(ctx, s.db, req.UserId, "team_role_update", req.TeamId,
		`{"member":"`+req.MemberId+`","new_role":"`+req.NewRole+`"}`)

	return &pb.UpdateMemberRoleResponse{Success: true, Message: "role updated"}, nil
}

// ===== ListTeamMembers =====

func (s *teamServer) ListTeamMembers(ctx context.Context, req *pb.ListTeamMembersRequest) (*pb.ListTeamMembersResponse, error) {
	ok, err := s.isMember(ctx, req.TeamId, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !ok {
		return nil, status.Error(codes.PermissionDenied, "not a team member")
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT tm.user_id, u.username, u.email, tm.role, tm.joined_at
		 FROM team_members tm
		 JOIN users u ON u.id = tm.user_id
		 WHERE tm.team_id = $1
		 ORDER BY tm.joined_at`,
		req.TeamId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	var members []*pb.TeamMember
	for rows.Next() {
		m := &pb.TeamMember{}
		var joinedAt interface{}
		if err := rows.Scan(&m.UserId, &m.Username, &m.Email, &m.Role, &joinedAt); err != nil {
			continue
		}
		m.JoinedAt = timeToString(joinedAt)
		members = append(members, m)
	}
	return &pb.ListTeamMembersResponse{Members: members}, nil
}

// ===== ListUserTeams =====

func (s *teamServer) ListUserTeams(ctx context.Context, req *pb.ListUserTeamsRequest) (*pb.ListUserTeamsResponse, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT t.id, t.name, COALESCE(t.description, ''), t.owner_id, t.created_at
		 FROM teams t
		 JOIN team_members tm ON tm.team_id = t.id
		 WHERE tm.user_id = $1
		 ORDER BY t.created_at DESC`,
		req.UserId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	var teams []*pb.Team
	for rows.Next() {
		team := &pb.Team{}
		var createdAt interface{}
		if err := rows.Scan(&team.Id, &team.Name, &team.Description, &team.CreatedBy, &createdAt); err != nil {
			continue
		}
		team.CreatedAt = timeToString(createdAt)
		teams = append(teams, team)
	}
	return &pb.ListUserTeamsResponse{Teams: teams}, nil
}

// timeToString — конвертирует время из БД в строку
func timeToString(v interface{}) string {
	if t, ok := v.(interface{ String() string }); ok {
		return t.String()
	}
	return ""
}
