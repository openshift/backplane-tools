package base

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gogithub "github.com/google/go-github/v51/github"

	"github.com/openshift/backplane-tools/pkg/sources/github"
	"github.com/openshift/backplane-tools/pkg/utils"
)

type Github struct {
	// Default defines the default tool implementation
	Default
	// Source defines the source of the tool in GitHub
	Source *github.Source
	// VersionInLatestTag in
	VersionInLatestTag bool
}

func (t *Github) _LatestVersion() (string, error) {
	if t.VersionInLatestTag {
		return t.Source.FetchLatestTag()
	}
	release, err := t.Source.FetchLatestRelease()
	if err != nil {
		return "", err
	}
	return release.GetTagName(), nil
}

func (t *Github) LatestVersion() (string, error) {
	if t.latestVersion == "" {
		version, err := t._LatestVersion()
		if err != nil {
			return "", err
		}
		t.latestVersion = version
	}
	return t.latestVersion, nil
}

// InstallTarGz installs the platform archive from the latest release after verifying sha256sum.txt.
func (t *Github) InstallTarGz() error {
	// Pull latest release from GH
	release, err := t.Source.FetchLatestRelease()
	if err != nil {
		return err
	}

	matches := github.FindAssetsForArchAndOS(release.Assets)
	if len(matches) != 1 {
		return fmt.Errorf("unexpected number of assets found matching system spec: expected 1, got %d.\nMatching assets: %v", len(matches), matches)
	}
	toolArchiveAsset := matches[0]

	matches = github.FindAssetsContaining([]string{"sha256sum.txt"}, release.Assets)
	if len(matches) != 1 {
		return fmt.Errorf("unexpected number of checksum assets found: expected 1, got %d.\nMatching assets: %v", len(matches), matches)
	}
	checksumAsset := matches[0]

	// Download the arch- & os-specific assets
	toolDir := t.ToolDir()
	versionedDir := filepath.Join(toolDir, release.GetTagName())
	err = os.MkdirAll(versionedDir, os.FileMode(0o755))
	if err != nil {
		return fmt.Errorf("failed to create version-specific directory '%s': %w", versionedDir, err)
	}

	err = t.Source.DownloadReleaseAssets([]*gogithub.ReleaseAsset{checksumAsset, toolArchiveAsset}, versionedDir)
	if err != nil {
		return fmt.Errorf("failed to download one or more assets: %w", err)
	}

	// Verify checksum of downloaded assets
	toolArchiveFilepath := filepath.Join(versionedDir, toolArchiveAsset.GetName())
	binarySum, err := utils.Sha256sum(toolArchiveFilepath)
	if err != nil {
		return fmt.Errorf("failed to calculate checksum for '%s': %w", toolArchiveFilepath, err)
	}

	checksumFilePath := filepath.Join(versionedDir, checksumAsset.GetName())
	checksumLine, err := utils.GetLineInFileMatchingKey(checksumFilePath, toolArchiveAsset.GetName())
	if err != nil {
		return fmt.Errorf("failed to retrieve checksum from file '%s': %w", checksumFilePath, err)
	}
	checksumTokens := strings.Fields(checksumLine)
	if len(checksumTokens) != 2 {
		return fmt.Errorf("the checksum file '%s' is invalid: expected 2 fields, got %d", checksumFilePath, len(checksumTokens))
	}
	actual := checksumTokens[0]

	toolExecutable := t.ExecutableName()
	if strings.TrimSpace(binarySum) != strings.TrimSpace(actual) {
		return fmt.Errorf("warning: Checksum for '%s' does not match the calculated value. Please retry installation. If issue persists, this tool can be downloaded manually at %s", toolExecutable, toolArchiveAsset.GetBrowserDownloadURL())
	}

	// Untar binary bundle
	err = utils.Unarchive(toolArchiveFilepath, versionedDir)
	if err != nil {
		return fmt.Errorf("failed to unarchive the '%s' asset file '%s': %w", toolExecutable, toolArchiveFilepath, err)
	}

	// Link as latest
	latestFilePath := t.SymlinkPath()
	err = os.Remove(latestFilePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove existing '%s' binary at '%s': %w", toolExecutable, LatestDir, err)
	}

	toolBinaryFilepath := filepath.Join(versionedDir, toolExecutable)
	err = os.Symlink(toolBinaryFilepath, latestFilePath)
	if err != nil {
		return fmt.Errorf("failed to link new '%s' binary to '%s': %w", toolExecutable, LatestDir, err)
	}
	return nil
}
