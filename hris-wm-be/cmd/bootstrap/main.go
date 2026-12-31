package main

import (
	"context"
	"database/sql"
	"log"
	"os"
	"time"

	_ "github.com/lib/pq"
	"hris-wm-be/internal/auth"
	"hris-wm-be/internal/dbconfig"
	"hris-wm-be/internal/localenv"
)

func main() {
	if err := localenv.Load(); err != nil {
		log.Fatal(err)
	}
	
	dsn, err := dbconfig.DSN()
	if err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatal("database configuration invalid")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		log.Fatal("database unavailable")
	}
	role := os.Getenv("BOOTSTRAP_ROLE")
	if role == "" {
		role = "superadmin"
	}
	if err = auth.BootstrapWithRole(ctx, db, os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_NAME"), os.Getenv("ADMIN_PASSWORD"), role); err != nil {
		log.Fatal(err)
	}
	log.Printf("%s provisioned. Remove ADMIN_PASSWORD from the environment.", role)
}
