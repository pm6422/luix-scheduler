package config

import (
	"os"
	"strings"
	"testing"
)

func TestLegacyDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("SPRING_DATASOURCE_URL", "jdbc:postgresql://postgres:5432/luix_scheduler?stringtype=unspecified&sslmode=disable")
	t.Setenv("SPRING_DATASOURCE_USERNAME", "postgres")
	t.Setenv("SPRING_DATASOURCE_PASSWORD", "p@ss/word")
	want := "postgresql://postgres:p%40ss%2Fword@postgres:5432/luix_scheduler?sslmode=disable"
	if got := resolveDatabaseURL("prod"); got != want {
		t.Fatalf("resolveDatabaseURL() = %q, want %q", got, want)
	}

	t.Setenv("DATABASE_URL", "postgres://u:p@db:5432/app?sslmode=require")
	if got := resolveDatabaseURL("prod"); got != "postgres://u:p@db:5432/app?sslmode=require" {
		t.Fatalf("DATABASE_URL was not used as is: %q", got)
	}
}

func TestResolveDatabaseURLDevHostFallback(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("SPRING_DATASOURCE_URL", "")
	t.Setenv("POSTGRES_HOST", "postgres")
	t.Setenv("POSTGRES_PORT", "5432")
	t.Setenv("POSTGRES_DB", "luix_scheduler")
	t.Setenv("POSTGRES_USER", "postgres")
	t.Setenv("POSTGRES_PASSWORD", "pw")

	if _, err := os.Stat("/.dockerenv"); err == nil {
		t.Skip("running inside docker; skipping host fallback assertion")
	}

	gotDev := resolveDatabaseURL("dev")
	if !strings.Contains(gotDev, "@localhost:5432/luix_scheduler") {
		t.Fatalf("expected dev fallback to localhost, got %q", gotDev)
	}

	gotProd := resolveDatabaseURL("prod")
	if !strings.Contains(gotProd, "@postgres:5432/luix_scheduler") {
		t.Fatalf("expected prod to preserve postgres host, got %q", gotProd)
	}
}
