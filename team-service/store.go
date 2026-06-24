package main

import (
	"context"
	"database/sql"

	pb "filevault/proto/team"
)

type TeamStore interface {
	DB() *sql.DB
	InsertTeam(ctx context.Context, tx *sql.Tx, name, description, ownerID string) (id string, createdAt interface{}, err error)
	InsertMember(ctx context.Context, tx *sql.Tx, teamID, userID, role string) error
	GetTeamByID(ctx context.Context, teamID string) (*pb.Team, error)
	AddTeamMember(ctx context.Context, teamID, userID, role string) error
	DeleteTeamMember(ctx context.Context, teamID, userID string) (bool, error)
	UpdateMemberRole(ctx context.Context, teamID, userID, newRole string) (bool, error)
	IsMember(ctx context.Context, teamID, userID string) (bool, error)
	MemberRole(ctx context.Context, teamID, userID string) (string, error)
	ListTeamMembers(ctx context.Context, teamID string) ([]*pb.TeamMember, error)
	ListUserTeams(ctx context.Context, userID string) ([]*pb.Team, error)
}

type postgresTeamStore struct {
	db *sql.DB
}

func newTeamStore(db *sql.DB) TeamStore {
	return &postgresTeamStore{db: db}
}

func (s *postgresTeamStore) DB() *sql.DB { return s.db }

func (s *postgresTeamStore) InsertTeam(ctx context.Context, tx *sql.Tx, name, description, ownerID string) (string, interface{}, error) {
	var id string
	var createdAt interface{}
	err := tx.QueryRowContext(ctx,
		`INSERT INTO teams (name, description, owner_id) VALUES ($1, $2, $3) RETURNING id, created_at`,
		name, description, ownerID,
	).Scan(&id, &createdAt)
	return id, createdAt, err
}

func (s *postgresTeamStore) InsertMember(ctx context.Context, tx *sql.Tx, teamID, userID, role string) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO team_members (team_id, user_id, role) VALUES ($1, $2, $3)`,
		teamID, userID, role,
	)
	return err
}

func (s *postgresTeamStore) GetTeamByID(ctx context.Context, teamID string) (*pb.Team, error) {
	team := &pb.Team{}
	var createdAt interface{}
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, COALESCE(description, ''), owner_id, created_at FROM teams WHERE id = $1`,
		teamID,
	).Scan(&team.Id, &team.Name, &team.Description, &team.CreatedBy, &createdAt)
	if err != nil {
		return nil, err
	}
	team.CreatedAt = timeToString(createdAt)
	return team, nil
}

func (s *postgresTeamStore) AddTeamMember(ctx context.Context, teamID, userID, role string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO team_members (team_id, user_id, role) VALUES ($1, $2, $3)`,
		teamID, userID, role,
	)
	return err
}

func (s *postgresTeamStore) DeleteTeamMember(ctx context.Context, teamID, userID string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM team_members WHERE team_id = $1 AND user_id = $2`,
		teamID, userID,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *postgresTeamStore) UpdateMemberRole(ctx context.Context, teamID, userID, newRole string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE team_members SET role = $1 WHERE team_id = $2 AND user_id = $3`,
		newRole, teamID, userID,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *postgresTeamStore) IsMember(ctx context.Context, teamID, userID string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM team_members WHERE team_id = $1 AND user_id = $2)`,
		teamID, userID,
	).Scan(&exists)
	return exists, err
}

func (s *postgresTeamStore) MemberRole(ctx context.Context, teamID, userID string) (string, error) {
	var role string
	err := s.db.QueryRowContext(ctx,
		`SELECT role FROM team_members WHERE team_id = $1 AND user_id = $2`,
		teamID, userID,
	).Scan(&role)
	return role, err
}

func (s *postgresTeamStore) ListTeamMembers(ctx context.Context, teamID string) ([]*pb.TeamMember, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT tm.user_id, u.username, u.email, tm.role, tm.joined_at
		 FROM team_members tm JOIN users u ON u.id = tm.user_id
		 WHERE tm.team_id = $1 ORDER BY tm.joined_at`,
		teamID,
	)
	if err != nil {
		return nil, err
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
	return members, nil
}

func (s *postgresTeamStore) ListUserTeams(ctx context.Context, userID string) ([]*pb.Team, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT t.id, t.name, COALESCE(t.description, ''), t.owner_id, t.created_at
		 FROM teams t JOIN team_members tm ON tm.team_id = t.id
		 WHERE tm.user_id = $1 ORDER BY t.created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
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
	return teams, nil
}
