package main

import (
	"log"
	"net/http"

	authpb "filevault/proto/auth"
	filepb "filevault/proto/file"
	versionpb "filevault/proto/version"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	authConn, _ := grpc.NewClient(getEnv("AUTH_SERVICE", "localhost:50051"),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	fileConn, _ := grpc.NewClient(getEnv("FILE_SERVICE", "localhost:50052"),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	versionConn, _ := grpc.NewClient(getEnv("VERSION_SERVICE", "localhost:50053"),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)

	gw := &Gateway{
		authClient:    authpb.NewAuthServiceClient(authConn),
		fileClient:    filepb.NewFileServiceClient(fileConn),
		versionClient: versionpb.NewVersionServiceClient(versionConn),
	}

	port := getEnv("PORT", "8080")
	log.Printf("api-gateway started on port %s", port)
	http.ListenAndServe(":"+port, gw.setupRoutes())
}
