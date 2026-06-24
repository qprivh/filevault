package main

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"filevault/internal/audit"
	pb "filevault/proto/team"

	"github.com/DATA-DOG/go-sqlmock"
)

func newTeamTestServer(db *sql.DB) *teamServer {
	return &teamServer{store: newTeamStore(db), audit: audit.NewClient()}
}

// ===== CreateTeam =====

func TestCreateTeam_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectBegin()
	// Создаём команду
	mock.ExpectQuery("INSERT INTO teams").
		WithArgs("DevOps Team", "Platform engineering", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).
			AddRow("team-uuid-1", time.Now()))
	// Добавляем создателя как admin
	mock.ExpectExec("INSERT INTO team_members").
		WithArgs("team-uuid-1", "user-1", "admin").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	server := newTeamTestServer(db)
	resp, err := server.CreateTeam(context.Background(), &pb.CreateTeamRequest{
		Name:        "DevOps Team",
		Description: "Platform engineering",
		UserId:      "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Team.Id != "team-uuid-1" {
		t.Errorf("expected team-uuid-1, got %s", resp.Team.Id)
	}
	if resp.Team.Name != "DevOps Team" {
		t.Errorf("expected name DevOps Team, got %s", resp.Team.Name)
	}
}

func TestCreateTeam_EmptyName(t *testing.T) {
	db, _, _ := sqlmock.New()
	defer db.Close()

	server := newTeamTestServer(db)
	_, err := server.CreateTeam(context.Background(), &pb.CreateTeamRequest{
		Name:   "",
		UserId: "user-1",
	})
	if err == nil {
		t.Error("expected error for empty name")
	}
}

func TestCreateTeam_DBError(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectQuery("INSERT INTO teams").
		WillReturnError(sql.ErrConnDone)
	mock.ExpectRollback()

	server := newTeamTestServer(db)
	_, err := server.CreateTeam(context.Background(), &pb.CreateTeamRequest{
		Name:   "Test",
		UserId: "user-1",
	})
	if err == nil {
		t.Error("expected db error")
	}
}

// ===== GetTeam =====

func TestGetTeam_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Проверка членства
	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("team-1", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	// Получение команды
	mock.ExpectQuery("SELECT id, name").
		WithArgs("team-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "description", "created_by", "created_at",
		}).AddRow("team-1", "Engineering", "Engineering team", "user-1", time.Now()))

	server := newTeamTestServer(db)
	resp, err := server.GetTeam(context.Background(), &pb.GetTeamRequest{
		TeamId: "team-1",
		UserId: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Team.Name != "Engineering" {
		t.Errorf("expected Engineering, got %s", resp.Team.Name)
	}
}

func TestGetTeam_NotMember(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("team-1", "outsider").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	server := newTeamTestServer(db)
	_, err := server.GetTeam(context.Background(), &pb.GetTeamRequest{
		TeamId: "team-1",
		UserId: "outsider",
	})
	if err == nil {
		t.Error("expected error for non-member")
	}
}

// ===== AddMember =====

func TestAddMember_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Проверка что вызывающий — admin
	mock.ExpectQuery("SELECT role FROM team_members").
		WithArgs("team-1", "admin-user").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("admin"))

	// Добавляем нового члена
	mock.ExpectExec("INSERT INTO team_members").
		WithArgs("team-1", "new-member", "editor").
		WillReturnResult(sqlmock.NewResult(0, 1))

	server := newTeamTestServer(db)
	resp, err := server.AddMember(context.Background(), &pb.AddMemberRequest{
		TeamId:   "team-1",
		UserId:   "admin-user",
		MemberId: "new-member",
		Role:     "editor",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Success {
		t.Error("expected success")
	}
}

func TestAddMember_NotAdmin(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Вызывающий — editor, не admin
	mock.ExpectQuery("SELECT role FROM team_members").
		WithArgs("team-1", "editor-user").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("editor"))

	server := newTeamTestServer(db)
	_, err := server.AddMember(context.Background(), &pb.AddMemberRequest{
		TeamId:   "team-1",
		UserId:   "editor-user",
		MemberId: "newbie",
		Role:     "viewer",
	})
	if err == nil {
		t.Error("expected error: editor cannot add members")
	}
}

func TestAddMember_InvalidRole(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT role FROM team_members").
		WithArgs("team-1", "admin-user").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("admin"))

	server := newTeamTestServer(db)
	_, err := server.AddMember(context.Background(), &pb.AddMemberRequest{
		TeamId:   "team-1",
		UserId:   "admin-user",
		MemberId: "newbie",
		Role:     "superuser", // невалидная роль
	})
	if err == nil {
		t.Error("expected error: invalid role")
	}
}

// ===== RemoveMember =====

func TestRemoveMember_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT role FROM team_members").
		WithArgs("team-1", "admin-user").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("admin"))

	mock.ExpectExec("DELETE FROM team_members").
		WithArgs("team-1", "leaving-member").
		WillReturnResult(sqlmock.NewResult(0, 1))

	server := newTeamTestServer(db)
	resp, err := server.RemoveMember(context.Background(), &pb.RemoveMemberRequest{
		TeamId:   "team-1",
		UserId:   "admin-user",
		MemberId: "leaving-member",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Success {
		t.Error("expected success")
	}
}

func TestRemoveMember_NotAdmin(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT role FROM team_members").
		WithArgs("team-1", "viewer-user").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("viewer"))

	server := newTeamTestServer(db)
	_, err := server.RemoveMember(context.Background(), &pb.RemoveMemberRequest{
		TeamId:   "team-1",
		UserId:   "viewer-user",
		MemberId: "someone",
	})
	if err == nil {
		t.Error("expected error: viewer cannot remove members")
	}
}

// ===== UpdateMemberRole =====

func TestUpdateMemberRole_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT role FROM team_members").
		WithArgs("team-1", "admin-user").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("admin"))

	mock.ExpectExec("UPDATE team_members SET role").
		WithArgs("admin", "team-1", "user-2").
		WillReturnResult(sqlmock.NewResult(0, 1))

	server := newTeamTestServer(db)
	resp, err := server.UpdateMemberRole(context.Background(), &pb.UpdateMemberRoleRequest{
		TeamId:   "team-1",
		UserId:   "admin-user",
		MemberId: "user-2",
		NewRole:  "admin",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Success {
		t.Error("expected success")
	}
}

// ===== ListTeamMembers =====

func TestListTeamMembers_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("team-1", "member-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	rows := sqlmock.NewRows([]string{
		"user_id", "username", "email", "role", "joined_at",
	}).
		AddRow("u1", "alice", "alice@test.com", "admin", time.Now()).
		AddRow("u2", "bob", "bob@test.com", "editor", time.Now()).
		AddRow("u3", "carol", "carol@test.com", "viewer", time.Now())

	mock.ExpectQuery("SELECT").
		WithArgs("team-1").
		WillReturnRows(rows)

	server := newTeamTestServer(db)
	resp, err := server.ListTeamMembers(context.Background(), &pb.ListTeamMembersRequest{
		TeamId: "team-1",
		UserId: "member-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Members) != 3 {
		t.Errorf("expected 3 members, got %d", len(resp.Members))
	}
}

// ===== ListUserTeams =====

func TestListUserTeams_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	rows := sqlmock.NewRows([]string{
		"id", "name", "description", "created_by", "created_at",
	}).
		AddRow("t1", "Engineering", "Eng team", "u1", time.Now()).
		AddRow("t2", "Product", "Product team", "u2", time.Now())

	mock.ExpectQuery("SELECT").
		WithArgs("user-1").
		WillReturnRows(rows)

	server := newTeamTestServer(db)
	resp, err := server.ListUserTeams(context.Background(), &pb.ListUserTeamsRequest{
		UserId: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Teams) != 2 {
		t.Errorf("expected 2 teams, got %d", len(resp.Teams))
	}
}

func TestListUserTeams_Empty(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT").
		WithArgs("loner").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "description", "created_by", "created_at",
		}))

	server := newTeamTestServer(db)
	resp, err := server.ListUserTeams(context.Background(), &pb.ListUserTeamsRequest{
		UserId: "loner",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Teams) != 0 {
		t.Errorf("expected 0 teams, got %d", len(resp.Teams))
	}
}
