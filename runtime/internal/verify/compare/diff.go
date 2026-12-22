package compare

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
)

// FieldDiff is the first JSON path where normalized AWS and Simulith values diverge.
type FieldDiff struct {
	Path     string
	AWS      string
	Simulith string
}

// FirstFieldDiff finds the first differing path in two normalized JSON blobs.
func FirstFieldDiff(aws, sim []byte) (FieldDiff, bool) {
	var av, bv any
	if err := json.Unmarshal(aws, &av); err != nil {
		return FieldDiff{}, false
	}
	if err := json.Unmarshal(sim, &bv); err != nil {
		return FieldDiff{}, false
	}
	return walkFirstDiff("", av, bv)
}

// FormatFieldDiff renders a human-readable diff for console and JSON diff string fields.
func FormatFieldDiff(fd FieldDiff) string {
	return fmt.Sprintf("first difference at: %s\n  AWS:      %s\n  Simulith: %s",
		fd.Path, fd.AWS, fd.Simulith)
}

// equalNormalized compares two normalized JSON blobs and returns the first field diff.
func equalNormalized(na, nb []byte) (bool, string, *FieldDiff) {
	if bytes.Equal(na, nb) {
		return true, "", nil
	}
	if fd, ok := FirstFieldDiff(na, nb); ok {
		return false, FormatFieldDiff(fd), &fd
	}
	return false, fmt.Sprintf("aws: %s\nsimulith: %s", string(na), string(nb)), nil
}

// EqualWithDetail compares normalized JSON and returns the first field diff when they differ.
func EqualWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := Normalize(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := Normalize(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}

func walkFirstDiff(path string, a, b any) (FieldDiff, bool) {
	switch av := a.(type) {
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok {
			return fieldDiffAt(path, a, b), true
		}
		for _, key := range sortedUnionKeys(av, bv) {
			subPath := joinPath(path, key)
			avVal, aOk := av[key]
			bvVal, bOk := bv[key]
			switch {
			case !aOk && !bOk:
				continue
			case !aOk:
				return FieldDiff{Path: subPath, AWS: "(missing)", Simulith: formatJSONValue(bvVal)}, true
			case !bOk:
				return FieldDiff{Path: subPath, AWS: formatJSONValue(avVal), Simulith: "(missing)"}, true
			default:
				if fd, ok := walkFirstDiff(subPath, avVal, bvVal); ok {
					return fd, true
				}
			}
		}
	case []any:
		bv, ok := b.([]any)
		if !ok {
			return fieldDiffAt(path, a, b), true
		}
		maxLen := len(av)
		if len(bv) > maxLen {
			maxLen = len(bv)
		}
		for i := 0; i < maxLen; i++ {
			subPath := joinIndexPath(path, i)
			switch {
			case i >= len(av):
				return FieldDiff{Path: subPath, AWS: "(missing)", Simulith: formatJSONValue(bv[i])}, true
			case i >= len(bv):
				return FieldDiff{Path: subPath, AWS: formatJSONValue(av[i]), Simulith: "(missing)"}, true
			default:
				if fd, ok := walkFirstDiff(subPath, av[i], bv[i]); ok {
					return fd, true
				}
			}
		}
	default:
		if jsonValuesEqual(a, b) {
			return FieldDiff{}, false
		}
		return fieldDiffAt(path, a, b), true
	}
	return FieldDiff{}, false
}

func fieldDiffAt(path string, a, b any) FieldDiff {
	if path == "" {
		path = "(root)"
	}
	return FieldDiff{
		Path:     path,
		AWS:      formatJSONValue(a),
		Simulith: formatJSONValue(b),
	}
}

func joinPath(base, key string) string {
	if base == "" {
		return key
	}
	return base + "." + key
}

func joinIndexPath(base string, index int) string {
	segment := fmt.Sprintf("[%d]", index)
	if base == "" {
		return segment[1 : len(segment)-1] // drop brackets for root index: "0"
	}
	return base + segment
}

func sortedUnionKeys(a, b map[string]any) []string {
	seen := make(map[string]struct{}, len(a)+len(b))
	for k := range a {
		seen[k] = struct{}{}
	}
	for k := range b {
		seen[k] = struct{}{}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func formatJSONValue(v any) string {
	if v == nil {
		return "null"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

func jsonValuesEqual(a, b any) bool {
	ab, errA := json.Marshal(a)
	bb, errB := json.Marshal(b)
	if errA != nil || errB != nil {
		return false
	}
	return bytes.Equal(ab, bb)
}
