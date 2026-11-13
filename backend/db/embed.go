package db

import "embed"

//go:embed migrations/*.sql runtime_grants.sql
var Migrations embed.FS
