package omc

import (
	"os"
	"path/filepath"
	"testing"

	gogithub "github.com/google/go-github/v80/github"
)

func TestSelectArchive(t *testing.T) {
	t.Parallel()

	arm64 := &gogithub.ReleaseAsset{Name: new("omc_Darwin_arm64.tar.gz")}
	aarch64 := &gogithub.ReleaseAsset{Name: new("omc_Darwin_aarch64.tar.gz")}
	other := &gogithub.ReleaseAsset{Name: new("omc_mac_aarch64.tar.gz")}
	for _, tt := range []struct {
		name    string
		matches []*gogithub.ReleaseAsset
		want    *gogithub.ReleaseAsset
	}{
		{"aliases", []*gogithub.ReleaseAsset{aarch64, arm64}, arm64},
		{"aliases reversed", []*gogithub.ReleaseAsset{arm64, aarch64}, arm64},
		{"alias only", []*gogithub.ReleaseAsset{aarch64}, aarch64},
		{"ambiguous", []*gogithub.ReleaseAsset{arm64, other}, nil},
		{"missing", nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := selectArchive(tt.matches)
			if got != tt.want || (err != nil) != (tt.want == nil) {
				t.Fatalf("selectArchive() = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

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
