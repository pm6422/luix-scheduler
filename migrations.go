// Package scheduler embeds the migrations of the application's database.
package scheduler

import "embed"

// Migrations holds the SQL files applied at startup.
//
//go:embed db/migrations/*.sql
var Migrations embed.FS
