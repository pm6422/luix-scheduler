package config

import (
	"os"
	"strings"
	"testing"
)

func TestNormalizeDSN(t *testing.T) {
	got := NormalizeDSN("jdbc:postgresql://postgres:5432/luix_scheduler?stringtype=unspecified&sslmode=disable", "postgres", "secret")
	want := "postgres://postgres:secret@postgres:5432/luix_scheduler?sslmode=disable"
	if got != want {
		t.Fatalf("NormalizeDSN() = %q, want %q", got, want)
	}

	got2 := NormalizeDSN("postgres://u:p@db:5432/app?sslmode=require", "ignored", "ignored")
	if got2 != "postgres://u:p@db:5432/app?sslmode=require" {
		t.Fatalf("NormalizeDSN() preserved URL wrong: %q", got2)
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
