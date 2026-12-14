package utils

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// safeJoinUnder resolves name relative to destination and rejects paths that escape
// destination after cleaning (zip-slip / tar-slip mitigation).
func safeJoinUnder(destination, name string) (string, error) {
	return safeJoinFrom(destination, destination, name)
}

// safeJoinFrom resolves name relative to base and rejects paths that escape
// destination after cleaning.
func safeJoinFrom(destination, base, name string) (string, error) {
	if name == "" {
		return "", errors.New("archive entry has empty name")
	}
	if filepath.IsAbs(name) {
		return "", fmt.Errorf("archive entry has absolute path: %q", name)
	}

	dest := filepath.Clean(destination)
	target := filepath.Clean(filepath.Join(base, name))

	if target != dest && !strings.HasPrefix(target, dest+string(os.PathSeparator)) {
		return "", fmt.Errorf("archive entry escapes destination: %q", name)
	}

	return target, nil
}

// Unarchive decompresses and extracts the contents of .tar.gz bundles to the specified destination
func Unarchive(source string, destination string) error {
	src, err := os.Open(source) // #nosec G304 -- Caller supplies the local downloaded archive.
	if err != nil {
		return fmt.Errorf("failed to open tarball '%s': %w", source, err)
	}
	defer func() {
		err = src.Close()
		if err != nil {
			fmt.Printf("WARNING: failed to close '%s': %v\n", src.Name(), err)
		}
	}()
	uncompressed, err := gzip.NewReader(src)
	if err != nil {
		return fmt.Errorf("failed to read the gzip file '%s': %w", source, err)
	}
	defer func() {
		err = uncompressed.Close()
		if err != nil {
			fmt.Printf("WARNING: failed to close gzip file '%s': %s", source, err.Error())
		}
	}()
	arc := tar.NewReader(uncompressed)
	symlinks := make([]*tar.Header, 0)
	var f *tar.Header
	for {
		f, err = arc.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to read from archive '%s': %w", source, err)
		}

		switch f.Typeflag {
		case tar.TypeDir:
			dirPath, err := safeJoinUnder(destination, f.Name)
			if err != nil {
				return err
			}
			err = os.MkdirAll(dirPath, f.FileInfo().Mode().Perm()&0o750)
			if err != nil {
				return fmt.Errorf("failed to create a directory: %w", err)
			}
		case tar.TypeReg:
			// Sometimes tarballs don't include dir entries for their subdirectories
			// (looking at you, gcloud).
			if err := makeParentDir(destination, f.Name); err != nil {
				return err
			}

			err = extractFile(destination, f, arc)
			if err != nil {
				return fmt.Errorf("failed to extract files: %w", err)
			}
		case tar.TypeLink:
			if err := extractHardLink(destination, f); err != nil {
				return fmt.Errorf("failed to extract hard link %q: %w", f.Name, err)
			}
		case tar.TypeSymlink:
			if err := validateSymlink(destination, f); err != nil {
				return fmt.Errorf("failed to validate symlink %q: %w", f.Name, err)
			}
			symlinks = append(symlinks, &tar.Header{Name: f.Name, Linkname: f.Linkname})
		default:
			return fmt.Errorf("unsupported tar entry type %v for %q", f.Typeflag, f.Name)
		}
	}

	// Create symlinks only after every regular file and hard link has been
	// extracted, so an archive cannot use a symlink to redirect a later write.
	for _, link := range symlinks {
		if err := extractSymlink(destination, link); err != nil {
			return fmt.Errorf("failed to extract symlink %q: %w", link.Name, err)
		}
	}
	return nil
}

// Unzip extracts files from a zip archive to the specified destination directory.
func Unzip(source string, destination string) error {
	return unzip(source, destination, 4<<30)
}

func unzip(source, destination string, remaining int64) error {
	reader, err := zip.OpenReader(source) // #nosec G304 -- Caller supplies the local downloaded archive.
	if err != nil {
		return err
	}
	defer func(reader *zip.ReadCloser) {
		err := reader.Close()
		if err != nil {
			fmt.Fprintf(os.Stderr, "possible memory leak: failed to close %s", source)
		}
	}(reader)

	if err := os.MkdirAll(destination, 0o750); err != nil {
		return err
	}
	root, err := os.OpenRoot(destination)
	if err != nil {
		return err
	}
	defer root.Close()

	for _, file := range reader.File {
		if !filepath.IsLocal(file.Name) {
			return fmt.Errorf("invalid zip entry path: %q", file.Name)
		}
		if file.FileInfo().IsDir() {
			if err := root.MkdirAll(file.Name, 0o750); err != nil {
				return err
			}
			continue
		}
		if remaining < 0 || file.UncompressedSize64 > uint64(remaining) {
			return fmt.Errorf("zip extraction limit exceeded at %q", file.Name)
		}
		if err := root.MkdirAll(filepath.Dir(file.Name), 0o750); err != nil {
			return err
		}
		inputFile, err := file.Open()
		if err != nil {
			return err
		}
		outputFile, err := root.OpenFile(file.Name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, file.Mode().Perm()&0o755)
		if err != nil {
			return errors.Join(err, inputFile.Close())
		}
		n, copyErr := io.CopyN(outputFile, inputFile, remaining+1)
		remaining -= n
		if remaining < 0 {
			copyErr = fmt.Errorf("zip extraction limit exceeded at %q", file.Name)
		} else if errors.Is(copyErr, io.EOF) {
			copyErr = nil
		}
		if err := errors.Join(copyErr, inputFile.Close(), outputFile.Close()); err != nil {
			return err
		}
	}
	return nil
}

func extractFile(destination string, f *tar.Header, arc io.Reader) error {
	path, err := safeJoinUnder(destination, f.Name)
	if err != nil {
		return err
	}
	return WriteFile(arc, path, f.FileInfo().Mode().Perm()&0o755)
}

func makeParentDir(destination, name string) error {
	parent := filepath.Dir(name)
	if parent == "." {
		return nil
	}

	parentPath, err := safeJoinUnder(destination, parent)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(parentPath, 0o750); err != nil {
		return fmt.Errorf("failed to create parent directory: %w", err)
	}
	return nil
}

func extractHardLink(destination string, f *tar.Header) error {
	linkPath, err := safeJoinUnder(destination, f.Name)
	if err != nil {
		return err
	}
	if err := makeParentDir(destination, f.Name); err != nil {
		return err
	}

	targetPath, err := safeJoinUnder(destination, f.Linkname)
	if err != nil {
		return fmt.Errorf("hard link target is invalid: %w", err)
	}
	targetInfo, err := os.Lstat(targetPath)
	if err != nil {
		return fmt.Errorf("failed to inspect hard link target %q: %w", f.Linkname, err)
	}
	if !targetInfo.Mode().IsRegular() {
		return fmt.Errorf("hard link target %q is not a regular file", f.Linkname)
	}

	if err := os.Link(targetPath, linkPath); err != nil {
		return fmt.Errorf("failed to create hard link to %q: %w", f.Linkname, err)
	}
	return nil
}

func validateSymlink(destination string, f *tar.Header) error {
	linkPath, err := safeJoinUnder(destination, f.Name)
	if err != nil {
		return err
	}
	_, err = safeJoinFrom(destination, filepath.Dir(linkPath), f.Linkname)
	return err
}

func extractSymlink(destination string, f *tar.Header) error {
	linkPath, err := safeJoinUnder(destination, f.Name)
	if err != nil {
		return err
	}
	if err := makeParentDir(destination, f.Name); err != nil {
		return err
	}
	if _, err := safeJoinFrom(destination, filepath.Dir(linkPath), f.Linkname); err != nil {
		return err
	}
	if err := os.Symlink(f.Linkname, linkPath); err != nil {
		return fmt.Errorf("failed to create symlink to %q: %w", f.Linkname, err)
	}
	return nil
}
