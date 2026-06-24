package main

import "filevault/internal/db"

func getEnv(key, fallback string) string {
	return db.GetEnv(key, fallback)
}
