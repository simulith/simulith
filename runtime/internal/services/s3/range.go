package s3

import (
	"errors"
	"strconv"
	"strings"
)

var errInvalidRange = errors.New("invalid range")

// parseObjectRange interprets a single Range: bytes=… header against objectSize.
// Returns start/end inclusive byte indices and whether the range is satisfiable.
func parseObjectRange(rangeHeader string, objectSize int64) (start, end int64, err error) {
	rangeHeader = strings.TrimSpace(rangeHeader)
	if rangeHeader == "" || objectSize < 0 {
		return 0, 0, errInvalidRange
	}
	if !strings.HasPrefix(strings.ToLower(rangeHeader), "bytes=") {
		return 0, 0, errInvalidRange
	}
	spec := strings.TrimSpace(rangeHeader[6:])
	if spec == "" || strings.Contains(spec, ",") {
		return 0, 0, errInvalidRange
	}
	if strings.HasPrefix(spec, "-") {
		suffix, parseErr := strconv.ParseInt(strings.TrimPrefix(spec, "-"), 10, 64)
		if parseErr != nil || suffix <= 0 {
			return 0, 0, errInvalidRange
		}
		if suffix > objectSize {
			suffix = objectSize
		}
		return objectSize - suffix, objectSize - 1, nil
	}
	parts := strings.SplitN(spec, "-", 2)
	if len(parts) != 2 {
		return 0, 0, errInvalidRange
	}
	start, parseErr := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
	if parseErr != nil || start < 0 {
		return 0, 0, errInvalidRange
	}
	endPart := strings.TrimSpace(parts[1])
	if endPart == "" {
		if start >= objectSize {
			return 0, 0, errInvalidRange
		}
		return start, objectSize - 1, nil
	}
	var endVal int64
	endVal, parseErr = strconv.ParseInt(endPart, 10, 64)
	if parseErr != nil || endVal < start {
		return 0, 0, errInvalidRange
	}
	if start >= objectSize {
		return 0, 0, errInvalidRange
	}
	end = endVal
	if end >= objectSize {
		end = objectSize - 1
	}
	return start, end, nil
}

func contentRangeValue(start, end, total int64) string {
	return "bytes " + strconv.FormatInt(start, 10) + "-" + strconv.FormatInt(end, 10) + "/" + strconv.FormatInt(total, 10)
}