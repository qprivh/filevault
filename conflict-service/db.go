package main

import (
	"database/sql"

	"filevault/internal/db"
)

func connectDB() *sql.DB {
	return db.MustConnect(db.DefaultConfig())
}
