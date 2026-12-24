package state

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type s3DiskPathKind int

const (
	s3DiskPathEncoded s3DiskPathKind = iota
	s3DiskPathLiteral
)

type s3DiskCandidate struct {
	path string
	kind s3DiskPathKind
	info os.FileInfo
}

// s3ObjectPathEncoded is the v0.407.0 on-disk layout (percent-encoded segments on every OS).
func s3ObjectPathEncoded(dataDir, bucket, key string) (string, error) {
	return s3ObjectPathWithEncoding(dataDir, bucket, key, true)
}

// s3ObjectPathWrite is where new objects are stored (literal on Linux/Docker, encoded on Windows when needed).
func s3ObjectPathWrite(dataDir, bucket, key string) (string, error) {
	return s3ObjectPathWithEncoding(dataDir, bucket, key, s3DiskEncodeSegments())
}

func s3ObjectDiskPathCandidates(dataDir, bucket, key string) ([]string, error) {
	enc, err := s3ObjectPathEncoded(dataDir, bucket, key)
	if err != nil {
		return nil, err
	}
	leg, err := s3ObjectPathLegacy(dataDir, bucket, key)
	if err != nil {
		return nil, err
	}
	if enc == leg {
		return []string{enc}, nil
	}
	return []string{enc, leg}, nil
}

func resolveS3ObjectDiskPath(dataDir, bucket, key, etag string, size int64, updatedAt time.Time) (string, error) {
	candidatePaths, err := s3ObjectDiskPathCandidates(dataDir, bucket, key)
	if err != nil {
		return "", err
	}
	writePath, err := s3ObjectPathWrite(dataDir, bucket, key)
	if err != nil {
		return "", err
	}

	seen := make(map[string]struct{}, len(candidatePaths)+1)
	var found []s3DiskCandidate
	add := func(p string, kind s3DiskPathKind) {
		if _, ok := seen[p]; ok {
			return
		}
		seen[p] = struct{}{}
		info, statErr := os.Stat(p)
		if statErr != nil {
			return
		}
		found = append(found, s3DiskCandidate{path: p, kind: kind, info: info})
	}
	encPath, _ := s3ObjectPathEncoded(dataDir, bucket, key)
	for _, p := range candidatePaths {
		kind := s3DiskPathLiteral
		if p == encPath {
			kind = s3DiskPathEncoded
		}
		add(p, kind)
	}
	if _, ok := seen[writePath]; !ok {
		if info, statErr := os.Stat(writePath); statErr == nil {
			found = append(found, s3DiskCandidate{path: writePath, kind: s3DiskPathLiteral, info: info})
		}
	}

	if len(found) == 0 {
		return "", ErrS3ObjectNotFound
	}
	if len(found) == 1 {
		return found[0].path, nil
	}

	if etag != "" && !s3MultipartCompositeETag(etag) {
		var etagMatches []s3DiskCandidate
		for _, c := range found {
			body, readErr := os.ReadFile(c.path)
			if readErr != nil {
				continue
			}
			if s3BodyMatchesETag(body, etag) {
				etagMatches = append(etagMatches, c)
			}
		}
		if len(etagMatches) == 1 {
			return etagMatches[0].path, nil
		}
		if len(etagMatches) > 1 {
			for _, c := range etagMatches {
				if c.path == writePath {
					return c.path, nil
				}
			}
			for _, c := range etagMatches {
				if c.kind == s3DiskPathLiteral {
					return c.path, nil
				}
			}
			return etagMatches[0].path, nil
		}
	}

	sizeMatched := found[:0]
	for _, c := range found {
		if c.info.Size() == size {
			sizeMatched = append(sizeMatched, c)
		}
	}
	if len(sizeMatched) == 1 {
		return sizeMatched[0].path, nil
	}
	pool := found
	if len(sizeMatched) > 0 {
		pool = sizeMatched
	}
	return pickS3DiskCandidateByMtime(pool, updatedAt, writePath), nil
}

func pickS3DiskCandidateByMtime(cands []s3DiskCandidate, updatedAt time.Time, writePath string) string {
	updatedAt = updatedAt.UTC()
	best := cands[0]
	bestDelta := s3ModTimeDelta(best.info.ModTime(), updatedAt)
	for _, c := range cands[1:] {
		d := s3ModTimeDelta(c.info.ModTime(), updatedAt)
		if d < bestDelta {
			best = c
			bestDelta = d
			continue
		}
		if d == bestDelta {
			if c.path == writePath && best.path != writePath {
				best = c
			} else if c.kind == s3DiskPathLiteral && best.kind == s3DiskPathEncoded && c.path != writePath && best.path != writePath {
				// Prefer literal when equally stale (0.406.2) over 0.407.0 encoded orphan.
				best = c
			}
		}
	}
	return best.path
}

func s3ModTimeDelta(mod time.Time, updatedAt time.Time) time.Duration {
	d := updatedAt.Sub(mod.UTC())
	if d < 0 {
		return -d
	}
	return d
}

// s3RemovePriorAlternateLayouts drops on-disk files for alternate layouts of the same key
// when they still hold the previous revision (safe for 0.407.0 → new layout re-upload).
func (s *SQLiteStore) s3RemovePriorAlternateLayouts(ctx context.Context, bucket, key, keepPath string, prior S3Object) {
	cands, err := s3ObjectDiskPathCandidates(s.S3DataDir(), bucket, key)
	if err != nil {
		return
	}
	bucketDir := filepath.Join(s.S3DataDir(), bucket)
	dataDir := s.S3DataDir()
	seen := map[string]struct{}{keepPath: {}}
	for _, p := range cands {
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		if p == keepPath {
			continue
		}
		body, readErr := os.ReadFile(p)
		if readErr != nil {
			continue
		}
		if int64(len(body)) != prior.Size {
			continue
		}
		if s3MultipartCompositeETag(prior.ETag) {
			if prior.Size != int64(len(body)) {
				continue
			}
		} else if !s3BodyMatchesETag(body, prior.ETag) {
			continue
		}
		if s.s3DiskPathClaimedByOtherKey(ctx, dataDir, bucket, key, p) {
			continue
		}
		_ = removeS3ObjectPath(bucketDir, p)
		s3PruneEmptyDirs(filepath.Dir(p), bucketDir)
	}
}

func s3KeyMightShareDiskPath(excludeKey, otherKey string) bool {
	if excludeKey == otherKey {
		return false
	}
	if strings.Contains(excludeKey, ":") || strings.Contains(otherKey, ":") ||
		strings.Contains(excludeKey, "%") || strings.Contains(otherKey, "%") {
		return true
	}
	if strings.HasPrefix(excludeKey, otherKey+"/") || strings.HasPrefix(otherKey, excludeKey+"/") {
		return true
	}
	return false
}

func (s *SQLiteStore) s3DiskPathClaimedByOtherKey(ctx context.Context, dataDir, bucket, excludeKey, absPath string) bool {
	rows, err := s.db.QueryContext(ctx,
		`SELECT object_key FROM s3_objects WHERE bucket = ? AND object_key != ?`, bucket, excludeKey,
	)
	if err != nil {
		return true
	}
	var otherKeys []string
	for rows.Next() {
		var otherKey string
		if err := rows.Scan(&otherKey); err != nil {
			_ = rows.Close()
			return true
		}
		if !s3KeyMightShareDiskPath(excludeKey, otherKey) {
			continue
		}
		otherKeys = append(otherKeys, otherKey)
	}
	if err := rows.Close(); err != nil {
		return true
	}
	if err := rows.Err(); err != nil {
		return true
	}
	for _, otherKey := range otherKeys {
		writePath, err := s3ObjectPathWrite(dataDir, bucket, otherKey)
		if err == nil && writePath == absPath {
			return true
		}
		enc, encErr := s3ObjectPathEncoded(dataDir, bucket, otherKey)
		leg, legErr := s3ObjectPathLegacy(dataDir, bucket, otherKey)
		if !(encErr == nil && enc == absPath) && !(legErr == nil && leg == absPath) {
			continue
		}
		var etag, updated string
		var size int64
		rowErr := s.db.QueryRowContext(ctx,
			`SELECT etag, size, updated_at FROM s3_objects WHERE bucket = ? AND object_key = ?`,
			bucket, otherKey,
		).Scan(&etag, &size, &updated)
		if errors.Is(rowErr, sql.ErrNoRows) {
			continue
		}
		if rowErr != nil {
			return true
		}
		ts, parseErr := parseSQLiteTime(updated)
		if parseErr != nil {
			continue
		}
		resolved, resolveErr := resolveS3ObjectDiskPath(dataDir, bucket, otherKey, etag, size, ts.UTC())
		if resolveErr == nil && resolved == absPath {
			return true
		}
	}
	return false
}

func (s *SQLiteStore) s3AssertWritePathExclusive(ctx context.Context, bucket, excludeKey, writePath string) error {
	if s.s3DiskPathClaimedByOtherKey(ctx, s.S3DataDir(), bucket, excludeKey, writePath) {
		return ErrS3DiskPathCollision
	}
	return nil
}

func (s *SQLiteStore) removeObjectDiskFileIfUnshared(ctx context.Context, bucket string, obj S3Object) error {
	dataDir := s.S3DataDir()
	objectPath, err := resolveS3ObjectDiskPath(dataDir, bucket, obj.Key, obj.ETag, obj.Size, obj.UpdatedAt)
	if err != nil {
		if errors.Is(err, ErrS3ObjectNotFound) {
			return nil
		}
		return err
	}
	if s.s3DiskPathClaimedByOtherKey(ctx, dataDir, bucket, obj.Key, objectPath) {
		return nil
	}
	bucketDir := filepath.Join(dataDir, bucket)
	if err := removeS3ObjectPath(bucketDir, objectPath); err != nil {
		return err
	}
	s3PruneEmptyDirs(filepath.Dir(objectPath), bucketDir)
	return nil
}