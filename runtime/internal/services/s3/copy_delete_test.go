package s3

import "testing"

func Test_parseCopySource_questionInKey(t *testing.T) {
	t.Parallel()
	bucket, key, ok := parseCopySource("/my-bucket/folder/q%3Fmark")
	if !ok || bucket != "my-bucket" || key != "folder/q?mark" {
		t.Fatalf("got %q %q ok=%v", bucket, key, ok)
	}
}

func Test_parseCopySource_versionIdOnly(t *testing.T) {
	t.Parallel()
	bucket, key, ok := parseCopySource("my-bucket/obj.txt?versionId=abc")
	if !ok || bucket != "my-bucket" || key != "obj.txt" {
		t.Fatalf("got %q %q ok=%v", bucket, key, ok)
	}
}