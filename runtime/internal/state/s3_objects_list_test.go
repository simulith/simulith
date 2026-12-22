package state

import (
	"context"
	"testing"
)

func TestS3Store_listObjectsV2_prefixAndPagination(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)

	if _, err := store.CreateBucket(ctx, "list-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	for _, key := range []string{"a/1.txt", "a/2.txt", "b/1.txt"} {
		if _, err := store.PutObject(ctx, "list-bucket", key, []byte("x"), "text/plain"); err != nil {
			t.Fatalf("PutObject %s: %v", key, err)
		}
	}

	page, err := store.ListObjectsV2(ctx, "list-bucket", "a/", 0, "")
	if err != nil {
		t.Fatalf("ListObjectsV2: %v", err)
	}
	if len(page.Objects) != 2 || page.IsTruncated {
		t.Fatalf("prefix a/ = %+v", page)
	}

	page1, err := store.ListObjectsV2(ctx, "list-bucket", "", 1, "")
	if err != nil {
		t.Fatalf("ListObjectsV2 page1: %v", err)
	}
	if len(page1.Objects) != 1 || !page1.IsTruncated || page1.NextContinuationToken == "" {
		t.Fatalf("page1 = %+v", page1)
	}

	page2, err := store.ListObjectsV2(ctx, "list-bucket", "", 1, page1.NextContinuationToken)
	if err != nil {
		t.Fatalf("ListObjectsV2 page2: %v", err)
	}
	if len(page2.Objects) != 1 {
		t.Fatalf("page2 = %+v", page2)
	}
	if page1.Objects[0].Key == page2.Objects[0].Key {
		t.Fatal("expected different keys across pages")
	}
}

func TestS3Store_listObjectsV2_noSuchBucket(t *testing.T) {
	t.Parallel()
	store := openS3TestStore(t)
	_, err := store.ListObjectsV2(context.Background(), "missing", "", 0, "")
	if err != ErrS3BucketNotFound {
		t.Fatalf("err = %v", err)
	}
}
