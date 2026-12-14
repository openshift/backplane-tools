package omc

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyAssetDigest(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "omc.tar.gz")
	if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name    string
		digest  string
		wantErr bool
	}{
		{"match", "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", false},
		{"mismatch", "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", true},
		{"missing", "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := verifyAssetDigest(path, tt.digest); (err != nil) != tt.wantErr {
				t.Fatalf("verifyAssetDigest() = %v, want error: %t", err, tt.wantErr)
			}
		})
	}
}
