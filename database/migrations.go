package database

import "embed"

// Migrations disertakan dalam binary agar perintah tidak bergantung pada lokasi SQL.
//
//go:embed migrations/*.sql
var Migrations embed.FS
