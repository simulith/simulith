package report

import "github.com/simulith/simulith/runtime/internal/verify/compare"

// DiffDetailFromCompare maps a compare field diff into the report schema.
func DiffDetailFromCompare(fd *compare.FieldDiff) *DiffDetail {
	if fd == nil {
		return nil
	}
	return &DiffDetail{
		Path:     fd.Path,
		AWS:      fd.AWS,
		Simulith: fd.Simulith,
	}
}
