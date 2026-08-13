package app

import (
	"testing"
)

func TestIsSecretEnvVar(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"DATABASE_URL", false},
		{"LOG_LEVEL", false},
		{"REDIS_URL", false},
		{"DB_PASSWORD", true},
		{"db_password", true},
		{"SECRET_KEY", true},
		{"API_TOKEN", true},
		{"AWS_SECRET_ACCESS_KEY", true},
		{"CREDENTIALS_FILE", true},
		{"PATH", false},
		{"HOME", false},
		// Previously false-positive: KEY as substring
		{"MY_KEY_ID", false},
		{"KEYBOARD_LAYOUT", false},
		// Suffix _KEY should still match
		{"SSH_KEY", true},
		{"API_KEY", true},
		{"ENCRYPTION_KEYS", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isSecretEnvVar(tt.name)
			if got != tt.want {
				t.Errorf("isSecretEnvVar(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}
