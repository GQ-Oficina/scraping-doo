package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv(t *testing.T) {
	t.Run("ignores missing file", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), ".env")
		if err := loadDotEnv(missing); err != nil {
			t.Fatalf("expected nil error for missing .env, got %v", err)
		}
	})

	t.Run("loads quoted values and skips comments without overriding existing env", func(t *testing.T) {
		dir := t.TempDir()
		envPath := filepath.Join(dir, ".env")
		content := `
# Database config
DATABASE_URL=postgres://user:pass@localhost:5432/db
LOCAL_LIST_FIXTURE="./pagina_list/Multi-Family, Single Family, Condos, Townhouse in Miami FL.html"
export S3_BUCKET='my-bucket'
AWS_ACCESS_KEY_ID="minioadmin" # trailing comment
EXISTING_VAR=from-file
`
		if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
			t.Fatalf("write temp .env: %v", err)
		}

		t.Setenv("EXISTING_VAR", "from-os")
		for _, k := range []string{"DATABASE_URL", "LOCAL_LIST_FIXTURE", "S3_BUCKET", "AWS_ACCESS_KEY_ID"} {
			t.Setenv(k, "")
			os.Unsetenv(k)
		}

		if err := loadDotEnv(envPath); err != nil {
			t.Fatalf("loadDotEnv error: %v", err)
		}

		cases := []struct {
			key  string
			want string
		}{
			{key: "DATABASE_URL", want: "postgres://user:pass@localhost:5432/db"},
			{key: "LOCAL_LIST_FIXTURE", want: "./pagina_list/Multi-Family, Single Family, Condos, Townhouse in Miami FL.html"},
			{key: "S3_BUCKET", want: "my-bucket"},
			{key: "AWS_ACCESS_KEY_ID", want: "minioadmin"},
			{key: "EXISTING_VAR", want: "from-os"},
		}
		for _, tc := range cases {
			if got := os.Getenv(tc.key); got != tc.want {
				t.Errorf("%s = %q, want %q", tc.key, got, tc.want)
			}
		}
	})

	t.Run("returns error on malformed line", func(t *testing.T) {
		dir := t.TempDir()
		envPath := filepath.Join(dir, ".env")
		if err := os.WriteFile(envPath, []byte("INVALID_LINE\n"), 0o600); err != nil {
			t.Fatalf("write temp .env: %v", err)
		}
		if err := loadDotEnv(envPath); err == nil {
			t.Fatal("expected error for malformed line, got nil")
		}
	})
}
