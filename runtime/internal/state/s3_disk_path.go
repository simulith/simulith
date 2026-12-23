package state

import (
	"fmt"
	"strings"
)

const s3WindowsForbidden = "<>:\"/\\|?*%"

// s3DiskSegmentNeedsEscape reports whether a key path segment cannot be used as a
// single path component on Windows (Serverless deployment keys often include ISO-8601
// timestamps with colons).
func s3DiskSegmentNeedsEscape(seg string) bool {
	if seg == "" {
		return false
	}
	if strings.TrimSpace(seg) != seg {
		return true
	}
	for _, r := range seg {
		if s3DiskRuneNeedsEscape(r) {
			return true
		}
	}
	trimmed := strings.TrimRight(seg, ". ")
	return trimmed != seg
}

func s3DiskRuneNeedsEscape(r rune) bool {
	return r < 0x20 || strings.ContainsRune(s3WindowsForbidden, r)
}

func s3EncodeDiskSegment(seg string) string {
	if !s3DiskSegmentNeedsEscape(seg) {
		return seg
	}
	var b strings.Builder
	for _, r := range seg {
		if s3DiskRuneNeedsEscape(r) {
			fmt.Fprintf(&b, "%%%02X", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// s3KeyAllowsLegacyDiskFallback reports whether it is safe to read or delete the
// pre-encoding on-disk path for this key. Literal "%" segments can legacy-collide
// with the encoded path of another key (e.g. "a%3Ab" vs "a:b" → both "a%3Ab").
func s3KeyAllowsLegacyDiskFallback(key string) bool {
	for _, seg := range s3SplitKeySegments(key) {
		if strings.Contains(seg, "%") {
			return false
		}
	}
	return true
}

func s3ObjectDiskPathCandidates(dataDir, bucket, key string) ([]string, error) {
	enc, err := s3ObjectPath(dataDir, bucket, key)
	if err != nil {
		return nil, err
	}
	if !s3KeyAllowsLegacyDiskFallback(key) {
		return []string{enc}, nil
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

func s3SplitKeySegments(key string) []string {
	parts := strings.Split(key, "/")
	out := parts[:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}