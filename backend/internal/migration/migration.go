package migration

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

// Detect fingerprints an uploaded backup without parsing its rows. It is used
// by the restore endpoint to reject foreign databases before replacing the
// live database.
func Detect(r io.Reader) (Source, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxUploadBytes+1))
	if err != nil {
		return SourceUnknown, fmt.Errorf("read upload: %w", err)
	}
	if len(raw) > maxUploadBytes {
		return SourceUnknown, errors.New("backup exceeds 128 MiB limit")
	}
	return DetectBytes(raw)
}

// DetectBytes is Detect for callers that already hold the bytes.
func DetectBytes(raw []byte) (Source, error) {
	ex, err := extractSQLite(raw)
	if err != nil {
		return SourceUnknown, err
	}
	db, cleanup, err := openSnapshot(ex.DB)
	if err != nil {
		return SourceUnknown, err
	}
	defer cleanup()
	return DetectDatabase(db)
}

// DetectDatabase fingerprints an already isolated, read-only snapshot.
func DetectDatabase(db *sql.DB) (Source, error) {
	sch, err := readSchema(db)
	if err != nil {
		return SourceUnknown, err
	}
	return detectSource(sch), nil
}

// maxXrayConfigBytes caps the raw Xray JSON fallback read when archive
// extraction fails, preventing a large non-archive upload from loading up to
// maxUploadBytes (128 MiB) into the Go heap.
const maxXrayConfigBytes = 4 << 20 // 4 MiB

// Parse inspects an uploaded backup and returns a vendor-neutral snapshot.
// It is read-only: nothing is written to the panel database.
func Parse(r io.Reader) (*Snapshot, error) {
	return ParseWithTempDir(r, "")
}

// ParseWithTempDir streams the upload into a temporary file on disk (under
// tempDir when provided, normally the database filesystem rather than tmpfs),
// extracts any archive to disk, and only opens the SQLite snapshot read-only.
// No full database copy is ever held in memory.
func ParseWithTempDir(r io.Reader, tempDir string) (*Snapshot, error) {
	dir, err := os.MkdirTemp(tempDir, "3m-ui-migration-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(dir)
	uploadPath := filepath.Join(dir, "upload")
	upload, err := os.OpenFile(uploadPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create upload file: %w", err)
	}
	written, copyErr := io.Copy(upload, io.LimitReader(r, maxUploadBytes+1))
	if syncErr := upload.Sync(); copyErr == nil {
		copyErr = syncErr
	}
	if closeErr := upload.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		return nil, fmt.Errorf("read upload: %w", copyErr)
	}
	if written == 0 {
		return nil, errors.New("upload is empty")
	}
	if written > maxUploadBytes {
		return nil, errors.New("backup exceeds 128 MiB limit")
	}

	sourcePath, err := extractUploadFile(uploadPath, dir)
	if err != nil {
		// A raw Xray JSON config is text, not an archive. Read it only on the
		// failure path when within maxXrayConfigBytes so a large non-archive
		// upload cannot load 128 MiB into the Go heap.
		if written <= maxXrayConfigBytes {
			raw, readErr := os.ReadFile(uploadPath)
			if readErr == nil && looksLikeXrayConfig(raw) {
				return parseXrayConfig(raw)
			}
		}
		return nil, err
	}
	db, cleanup, err := openSnapshotFile(sourcePath)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	sch, err := readSchema(db)
	if err != nil {
		return nil, err
	}
	source := detectSource(sch)
	switch source {
	case SourceSelf:
		return nil, errors.New("this is a backup exported by this panel; use Restore instead of migration")
	case SourceXUI:
		return parseXUI(db, sch)
	case SourceSUI:
		return parseSUI(db, sch)
	default:
		return nil, fmt.Errorf("unrecognised backup: tables found: %v", sch.tableNames())
	}
}

func uploadHead(path string, n int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, n)
	got, err := io.ReadFull(f, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return nil, err
	}
	return buf[:got], nil
}

func isSQLiteHead(b []byte) bool {
	return len(b) >= len(sqliteMagic) && string(b[:len(sqliteMagic)]) == sqliteMagic
}

func copyBoundedFile(dst string, src io.Reader, limit int64) error {
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(src, limit+1))
	if copyErr == nil && n > limit {
		copyErr = fmt.Errorf("entry exceeds the %d-byte extraction limit", limit)
	}
	if copyErr == nil {
		copyErr = out.Sync()
	}
	if closeErr := out.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		_ = os.Remove(dst)
	}
	return copyErr
}

// extractUploadFile inspects an upload on disk and returns the path of the
// extracted SQLite database, streaming through zip/tar entries without loading
// them into memory.
func extractUploadFile(uploadPath, dir string) (string, error) {
	head, err := uploadHead(uploadPath, len(sqliteMagic))
	if err != nil {
		return "", err
	}
	if isSQLiteHead(head) {
		return uploadPath, nil
	}
	if len(head) >= 4 && head[0] == 'P' && head[1] == 'K' && head[2] == 0x03 && head[3] == 0x04 {
		zr, err := zip.OpenReader(uploadPath)
		if err != nil {
			return "", fmt.Errorf("open zip: %w", err)
		}
		defer zr.Close()
		names := make([]string, 0, len(zr.File))
		for _, f := range zr.File {
			names = append(names, f.Name)
		}
		sort.SliceStable(names, func(i, j int) bool { return dbNameScore(names[i]) > dbNameScore(names[j]) })
		for _, name := range names {
			var f *zip.File
			for _, zf := range zr.File {
				if zf.Name == name {
					f = zf
					break
				}
			}
			if f == nil || f.FileInfo().IsDir() {
				continue
			}
			if f.UncompressedSize64 > uint64(maxUploadBytes) {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			sniff := make([]byte, len(sqliteMagic))
			n, _ := io.ReadFull(rc, sniff)
			rc.Close()
			if !isSQLiteHead(sniff[:n]) {
				continue
			}
			rc, err = f.Open()
			if err != nil {
				continue
			}
			dst := filepath.Join(dir, "source.db")
			err = copyBoundedFile(dst, rc, maxUploadBytes)
			rc.Close()
			if err != nil {
				return "", err
			}
			return dst, nil
		}
		return "", errors.New("zip archive does not contain a SQLite database")
	}
	if len(head) >= 2 && head[0] == 0x1f && head[1] == 0x8b {
		in, err := os.Open(uploadPath)
		if err != nil {
			return "", err
		}
		gz, err := gzip.NewReader(in)
		if err != nil {
			in.Close()
			return "", fmt.Errorf("open gzip: %w", err)
		}
		plain := filepath.Join(dir, "plain")
		copyErr := copyBoundedFile(plain, gz, maxUploadBytes)
		gz.Close()
		in.Close()
		if copyErr != nil {
			return "", fmt.Errorf("read gzip: %w", copyErr)
		}
		phead, err := uploadHead(plain, len(sqliteMagic))
		if err != nil {
			return "", err
		}
		if isSQLiteHead(phead) {
			return plain, nil
		}
		pf, err := os.Open(plain)
		if err != nil {
			return "", err
		}
		defer pf.Close()
		tr := tar.NewReader(pf)
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", fmt.Errorf("read tar: %w", err)
			}
			if hdr.FileInfo().IsDir() {
				continue
			}
			sniff := make([]byte, len(sqliteMagic))
			n, _ := io.ReadFull(tr, sniff)
			if !isSQLiteHead(sniff[:n]) {
				continue
			}
			dst := filepath.Join(dir, "source.db")
			out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				return "", err
			}
			if _, err = out.Write(sniff[:n]); err == nil {
				_, err = io.Copy(out, io.LimitReader(tr, maxUploadBytes+1-int64(n)))
				if err == nil {
					info, statErr := out.Stat()
					if statErr == nil && info.Size() > maxUploadBytes {
						err = fmt.Errorf("entry exceeds the %d-byte extraction limit", maxUploadBytes)
					}
				}
			}
			if err == nil {
				err = out.Sync()
			}
			if closeErr := out.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				_ = os.Remove(dst)
				return "", err
			}
			return dst, nil
		}
		return "", errors.New("tar archive does not contain a SQLite database")
	}
	return "", errors.New("unsupported backup format: expected a SQLite database, zip or tar.gz")
}

// ParseFile is a convenience wrapper for local tooling and tests.
func ParseFile(path string) (*Snapshot, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(f)
}
