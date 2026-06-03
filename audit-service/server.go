package main

import (
	"context"
	"database/sql"

	pb "filevault/proto/audit"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type auditServer struct {
	pb.UnimplementedAuditServiceServer
	db *sql.DB
}

// LogAction — записываем действие в audit_logs
func (s *auditServer) LogAction(ctx context.Context, req *pb.LogActionRequest) (*pb.LogActionResponse, error) {

	var resourceID *string
	if req.ResourceId != "" {
		resourceID = &req.ResourceId
	}
	var ipAddress *string
	if req.IpAddress != "" {
		ipAddress = &req.IpAddress
	}

	details := req.Details
	if details == "" {
		details = "{}"
	}

	var logID string
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO audit_logs (user_id, action, resource_id, details, ip_address)
		 VALUES ($1, $2, $3, $4::jsonb, $5::inet)
		 RETURNING id`,
		req.UserId, req.Action, resourceID, details, ipAddress,
	).Scan(&logID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to log action: %v", err)
	}

	return &pb.LogActionResponse{
		LogId:   logID,
		Success: true,
	}, nil
}

// GetUserLogs — последние действия пользователя
func (s *auditServer) GetUserLogs(ctx context.Context, req *pb.GetUserLogsRequest) (*pb.GetUserLogsResponse, error) {

	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, action, COALESCE(resource_id::text, ''),
		        COALESCE(details::text, '{}'), COALESCE(ip_address::text, ''), created_at
		 FROM audit_logs
		 WHERE user_id = $1
		 ORDER BY created_at DESC
		 LIMIT $2`,
		req.UserId, limit,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	return &pb.GetUserLogsResponse{Logs: scanLogs(rows)}, nil
}

// GetResourceLogs — история действий с ресурсом
func (s *auditServer) GetResourceLogs(ctx context.Context, req *pb.GetResourceLogsRequest) (*pb.GetResourceLogsResponse, error) {

	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT id, COALESCE(user_id::text, ''), action, COALESCE(resource_id::text, ''),
		        COALESCE(details::text, '{}'), COALESCE(ip_address::text, ''), created_at
		 FROM audit_logs
		 WHERE resource_id = $1
		 ORDER BY created_at DESC
		 LIMIT $2`,
		req.ResourceId, limit,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	return &pb.GetResourceLogsResponse{Logs: scanLogs(rows)}, nil
}

// QueryLogs — расширенный поиск с фильтрами
func (s *auditServer) QueryLogs(ctx context.Context, req *pb.QueryLogsRequest) (*pb.QueryLogsResponse, error) {

	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}

	// Динамический запрос с фильтрами
	query := `SELECT id, COALESCE(user_id::text, ''), action, COALESCE(resource_id::text, ''),
	           COALESCE(details::text, '{}'), COALESCE(ip_address::text, ''), created_at
	          FROM audit_logs WHERE 1=1`
	args := []interface{}{}
	idx := 1

	if req.UserId != "" {
		query += " AND user_id = $" + itoa(idx)
		args = append(args, req.UserId)
		idx++
	}
	if req.Action != "" {
		query += " AND action = $" + itoa(idx)
		args = append(args, req.Action)
		idx++
	}
	if req.ResourceId != "" {
		query += " AND resource_id = $" + itoa(idx)
		args = append(args, req.ResourceId)
		idx++
	}
	query += " ORDER BY created_at DESC LIMIT $" + itoa(idx)
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	logs := scanLogs(rows)
	return &pb.QueryLogsResponse{Logs: logs, Total: int32(len(logs))}, nil
}

// scanLogs — общий метод парсинга строк
func scanLogs(rows *sql.Rows) []*pb.LogEntry {
	var logs []*pb.LogEntry
	for rows.Next() {
		entry := &pb.LogEntry{}
		var createdAt interface{}
		err := rows.Scan(&entry.LogId, &entry.UserId, &entry.Action,
			&entry.ResourceId, &entry.Details, &entry.IpAddress, &createdAt)
		if err != nil {
			continue
		}
		if t, ok := createdAt.(interface{ String() string }); ok {
			entry.CreatedAt = t.String()
		}
		logs = append(logs, entry)
	}
	return logs
}

// itoa — небольшой хелпер чтобы не импортировать strconv
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := []byte{}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
