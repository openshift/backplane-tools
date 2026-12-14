package omc

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gogithub "github.com/google/go-github/v80/github"

	"github.com/openshift/backplane-tools/pkg/sources/github"
	"github.com/openshift/backplane-tools/pkg/tools/base"
	"github.com/openshift/backplane-tools/pkg/utils"
)

// Tool implements the interface to manage the 'omc' binary
type Tool struct {
	base.Github
}

func New() *Tool {
	t := &Tool{
		Github: base.Github{
			Default: base.NewDefault("omc"),
			Source:  github.NewSource("gmeghnag", "omc"),
		},
	}
	return t
}

func (t *Tool) Install() error {
	// Pull latest release from GH
	release, err := t.Source.FetchLatestRelease()
	if err != nil {
		return err
	}

	matches := github.FindAssetsForArchAndOS(release.Assets)
	matches = github.FindAssetsContaining([]string{".tar.gz"}, matches)
	toolArchiveAsset, err := selectArchive(matches)
	if err != nil {
		return err
	}

	// Download the arch- & os-specific assets
	toolDir := t.ToolDir()
	versionedDir := filepath.Join(toolDir, release.GetTagName())
	err = os.MkdirAll(versionedDir, os.FileMode(0o750))
	if err != nil {
		return fmt.Errorf("failed to create version-specific directory '%s': %w", versionedDir, err)
	}

	err = t.Source.DownloadReleaseAssets([]*gogithub.ReleaseAsset{toolArchiveAsset}, versionedDir)
	if err != nil {
		return fmt.Errorf("failed to download one or more assets: %w", err)
	}

	toolArchiveFilepath := filepath.Join(versionedDir, toolArchiveAsset.GetName())
	if err := verifyAssetDigest(toolArchiveFilepath, toolArchiveAsset.GetDigest()); err != nil {
		return err
	}

	toolExecutable := t.ExecutableName()

	// Untar binary bundle
	err = utils.Unarchive(toolArchiveFilepath, versionedDir)
	if err != nil {
		return fmt.Errorf("failed to unarchive the '%s' asset file '%s': %w", toolExecutable, toolArchiveFilepath, err)
	}

	// Link as latest
	latestFilePath := t.SymlinkPath()
	err = os.Remove(latestFilePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove existing '%s' binary at '%s': %w", toolExecutable, base.LatestDir, err)
	}

	toolBinaryFilepath := filepath.Join(versionedDir, toolExecutable)
	err = os.Symlink(toolBinaryFilepath, latestFilePath)
	if err != nil {
		return fmt.Errorf("failed to link new '%s' binary to '%s': %w", toolExecutable, base.LatestDir, err)
	}
	return nil
}

func selectArchive(matches []*gogithub.ReleaseAsset) (*gogithub.ReleaseAsset, error) {
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) == 2 {
		// Prefer arm64 when upstream publishes the same target under both architecture names.
		for i, asset := range matches {
			stem, ok := strings.CutSuffix(asset.GetName(), "_arm64.tar.gz")
			if ok && matches[1-i].GetName() == stem+"_aarch64.tar.gz" {
				return asset, nil
			}
		}
	}
	return nil, fmt.Errorf("unexpected number of assets found matching system spec: expected 1, got %d.\nMatching assets: %v", len(matches), matches)
}

func verifyAssetDigest(path, digest string) error {
	if digest == "" {
		return fmt.Errorf("GitHub release asset %q has no digest", path)
	}
	sum, err := utils.Sha256sum(path)
	if err != nil {
		return err
	}
	if digest != "sha256:"+sum {
		return fmt.Errorf("SHA-256 digest for %q does not match GitHub release metadata", path)
	}
	return nil
}
