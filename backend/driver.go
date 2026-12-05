package main

// Load both PostgreSQL (pgx) and SQLite drivers.
import (
    _ "github.com/jackc/pgx/v5/stdlib"
    _ "modernc.org/sqlite"
)

const driverName = "sqlite"
