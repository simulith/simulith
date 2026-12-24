package state

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"runtime"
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

func s3DiskEncodeSegments() bool {
	return runtime.GOOS == "windows"
}

func s3ObjectDiskPathCandidates(dataDir, bucket, key string) ([]string, error) {
	enc, err := s3ObjectPath(dataDir, bucket, key)
	if err != nil {
		return nil, err
	}
	if !s3DiskEncodeSegments() {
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

func s3BodyMatchesETag(body []byte, etag string) bool {
	etag = strings.Trim(strings.TrimSpace(etag), `"`)
	sum := md5.Sum(body)
	return hex.EncodeToString(sum[:]) == etag
}

func s3MultipartCompositeETag(etag string) bool {
	etag = strings.Trim(strings.TrimSpace(etag), `"`)
	i := strings.LastIndex(etag, "-")
	if i <= 0 {
		return false
	}
	suffix := etag[i+1:]
	if suffix == "" {
		return false
	}
	for _, r := range suffix {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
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