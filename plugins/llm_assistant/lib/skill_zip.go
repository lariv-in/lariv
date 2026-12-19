package lib

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"time"

	extract "github.com/hashicorp/go-extract"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

type skillManifest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Content     string `json:"content"`
}

// ExportSkillZip packages a skill and its linked files into a zip archive.
func ExportSkillZip(ctx context.Context, app *core.App, pool *pgxpool.Pool, skillID int64) ([]byte, string, error) {
	s, found, err := GetSkill(ctx, pool, skillID)
	if err != nil {
		return nil, "", err
	}
	if !found {
		return nil, "", errors.New("skill not found")
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	manifestBytes, err := json.MarshalIndent(skillManifest{
		Name:        s.Name,
		Description: s.Description,
		Content:     s.Content,
	}, "", "  ")
	if err != nil {
		return nil, "", err
	}
	if w, err := zw.Create("skill.json"); err == nil {
		_, _ = w.Write(manifestBytes)
	}
	if w, err := zw.Create("SKILL.md"); err == nil {
		_, _ = w.Write([]byte("# " + s.Name + "\n\n" + s.Description + "\n\n" + s.Content))
	}

	fileIDs, _ := ListSkillFileIDs(ctx, pool, s.ID)
	for _, fid := range fileIDs {
		data, info, err := fsOpenNode(ctx, app, fid)
		if err != nil || info.IsDirectory {
			continue
		}
		if w, err := zw.Create("files/" + path.Base(info.Name)); err == nil {
			_, _ = w.Write(data)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, "", err
	}
	slug := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s.Name)), " ", "-")
	if slug == "" {
		slug = "skill"
	}
	return buf.Bytes(), slug + ".zip", nil
}

type skillArchiveFile struct {
	name string
	data []byte
}

// skillArchiveTarget implements go-extract's in-memory extraction target so skill
// archives are parsed and size-checked without touching the host filesystem.
type skillArchiveTarget struct {
	files   []skillArchiveFile
	entries map[string]bool
}

func (t *skillArchiveTarget) CreateFile(name string, src io.Reader, _ fs.FileMode, _ bool, _ int64) (int64, error) {
	key := strings.TrimPrefix(path.Clean(filepath.ToSlash(name)), "/")
	if key == "" || key == "." {
		return 0, errors.New("archive contains an entry with no name")
	}
	data, err := io.ReadAll(io.LimitReader(src, MaxUploadBytes+1))
	if err != nil {
		return 0, err
	}
	if len(data) > MaxUploadBytes {
		return 0, errors.New("extracted file exceeds maximum upload size")
	}
	t.entries[key] = false
	t.files = append(t.files, skillArchiveFile{name: key, data: data})
	return int64(len(data)), nil
}

func (t *skillArchiveTarget) CreateDir(name string, _ fs.FileMode) error {
	key := strings.TrimPrefix(path.Clean(filepath.ToSlash(name)), "/")
	if key != "" && key != "." {
		t.entries[key] = true
	}
	return nil
}

func (t *skillArchiveTarget) CreateSymlink(string, string, bool) error {
	return errors.New("symlinks are not supported in skill archives")
}

func (t *skillArchiveTarget) Lstat(name string) (fs.FileInfo, error) {
	key := strings.TrimPrefix(path.Clean(filepath.ToSlash(name)), "/")
	isDir, ok := t.entries[key]
	if !ok {
		return nil, &fs.PathError{Op: "lstat", Path: name, Err: fs.ErrNotExist}
	}
	return skillEntryInfo{name: path.Base(key), isDir: isDir}, nil
}

func (t *skillArchiveTarget) Stat(name string) (fs.FileInfo, error)       { return t.Lstat(name) }
func (t *skillArchiveTarget) Chmod(string, fs.FileMode) error             { return nil }
func (t *skillArchiveTarget) Chtimes(string, time.Time, time.Time) error  { return nil }
func (t *skillArchiveTarget) Lchtimes(string, time.Time, time.Time) error { return nil }
func (t *skillArchiveTarget) Chown(string, int, int) error                { return nil }

type skillEntryInfo struct {
	name  string
	isDir bool
}

func (i skillEntryInfo) Name() string       { return i.name }
func (i skillEntryInfo) Size() int64        { return 0 }
func (i skillEntryInfo) Mode() fs.FileMode  { return 0o644 }
func (i skillEntryInfo) ModTime() time.Time { return time.Time{} }
func (i skillEntryInfo) IsDir() bool        { return i.isDir }
func (i skillEntryInfo) Sys() any           { return nil }

// ImportSkillZip creates a skill from an uploaded archive containing skill.json (or SKILL.md).
func ImportSkillZip(ctx context.Context, app *core.App, pool *pgxpool.Pool, archiveBytes []byte, ownerID *int64) (Skill, error) {
	target := &skillArchiveTarget{entries: map[string]bool{}}
	cfg := extract.NewConfig(
		extract.WithDenySymlinkExtraction(true),
		extract.WithContinueOnUnsupportedFiles(true),
		extract.WithMaxInputSize(MaxUploadBytes),
		extract.WithMaxExtractionSize(MaxUploadBytes),
	)
	if err := extract.UnpackTo(ctx, target, "", bytes.NewReader(archiveBytes), cfg); err != nil {
		return Skill{}, err
	}

	var manifest *skillManifest
	var mdText string
	type extraFile struct {
		name string
		data []byte
	}
	var files []extraFile

	for _, f := range target.files {
		base := path.Base(f.name)
		switch {
		case base == "skill.json":
			var m skillManifest
			if err := json.Unmarshal(f.data, &m); err != nil {
				return Skill{}, err
			}
			manifest = &m
		case base == "SKILL.md":
			mdText = string(f.data)
		case strings.HasPrefix(f.name, "files/") || strings.Contains(f.name, "/files/"):
			files = append(files, extraFile{name: base, data: f.data})
		}
	}

	var name, desc, content string
	if manifest != nil {
		name = manifest.Name
		desc = manifest.Description
		content = manifest.Content
	} else if mdText != "" {
		name = "Imported Skill"
		content = mdText
	} else {
		return Skill{}, errors.New("zip archive missing skill.json or SKILL.md")
	}

	s, err := CreateSkill(ctx, pool, name, desc, content)
	if err != nil {
		return Skill{}, err
	}
	if len(files) > 0 {
		var linked []int64
		for _, ef := range files {
			if info, err := fsCreateFileAt(ctx, app, []string{"skills", name}, ef.name, ef.data, ownerID, nil); err == nil {
				linked = append(linked, info.ID)
			}
		}
		if len(linked) > 0 {
			_ = SetSkillFileIDs(ctx, pool, s.ID, linked)
		}
	}
	return s, nil
}
