package main

import (
	"log"
	"net/http"

	"filevault/internal/grpcutil"
	authpb "filevault/proto/auth"
	conflictpb "filevault/proto/conflict"
	filepb "filevault/proto/file"
	permpb "filevault/proto/permission"
	teampb "filevault/proto/team"
	versionpb "filevault/proto/version"

	"google.golang.org/grpc"
)

func main() {
	dialOptions, err := grpcutil.ClientDialOptions()
	if err != nil {
		log.Fatalf("failed to configure gRPC client transport: %v", err)
	}

	authConn, err := grpc.NewClient(getEnv("AUTH_SERVICE", "localhost:50051"), dialOptions...)
	if err != nil {
		log.Fatalf("failed to connect to auth service: %v", err)
	}
	defer authConn.Close()

	fileConn, err := grpc.NewClient(getEnv("FILE_SERVICE", "localhost:50052"), dialOptions...)
	if err != nil {
		log.Fatalf("failed to connect to file service: %v", err)
	}
	defer fileConn.Close()

	versionConn, err := grpc.NewClient(getEnv("VERSION_SERVICE", "localhost:50053"), dialOptions...)
	if err != nil {
		log.Fatalf("failed to connect to version service: %v", err)
	}
	defer versionConn.Close()

	teamConn, err := grpc.NewClient(getEnv("TEAM_SERVICE", "localhost:50055"), dialOptions...)
	if err != nil {
		log.Fatalf("failed to connect to team service: %v", err)
	}
	defer teamConn.Close()

	permConn, err := grpc.NewClient(getEnv("PERMISSION_SERVICE", "localhost:50056"), dialOptions...)
	if err != nil {
		log.Fatalf("failed to connect to permission service: %v", err)
	}
	defer permConn.Close()

	conflictConn, err := grpc.NewClient(getEnv("CONFLICT_SERVICE", "localhost:50057"), dialOptions...)
	if err != nil {
		log.Fatalf("failed to connect to conflict service: %v", err)
	}
	defer conflictConn.Close()

	gw := &Gateway{
		authClient:       authpb.NewAuthServiceClient(authConn),
		fileClient:       filepb.NewFileServiceClient(fileConn),
		versionClient:    versionpb.NewVersionServiceClient(versionConn),
		teamClient:       teampb.NewTeamServiceClient(teamConn),
		permissionClient: permpb.NewPermissionServiceClient(permConn),
		conflictClient:   conflictpb.NewConflictServiceClient(conflictConn), // ← ДОБАВЬ
	}

	port := getEnv("PORT", "8080")
	log.Printf("api-gateway started on port %s (%s)", port, grpcutil.TLSModeDescription())
	if err := http.ListenAndServe(":"+port, gw.setupRoutes()); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
