package s3

import "testing"

func Test_parseObjectRange_suffixOpenInvalid(t *testing.T) {
	t.Parallel()
	cases := []struct {
		hdr  string
		size int64
		ok   bool
	}{
		{"bytes=0-4", 10, true},
		{"bytes=5-", 10, true},
		{"bytes=-3", 10, true},
		{"bytes=0-", 0, false},
		{"bytes=10-", 10, false},
		{"bytes=-0", 10, false},
	}
	for _, tc := range cases {
		_, _, err := parseObjectRange(tc.hdr, tc.size)
		if tc.ok && err != nil {
			t.Fatalf("%q size=%d: %v", tc.hdr, tc.size, err)
		}
		if !tc.ok && err == nil {
			t.Fatalf("%q size=%d: expected error", tc.hdr, tc.size)
		}
	}
}