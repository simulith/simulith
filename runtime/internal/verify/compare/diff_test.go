package compare

import (
	"strings"
	"testing"
)

func TestFirstFieldDiff_scalarMismatch(t *testing.T) {
	t.Parallel()

	aws := []byte(`{"Item":{"Id":{"S":"1"},"Name":{"S":"x"}}}`)
	sim := []byte(`{"Item":{"Id":{"S":"1"},"Name":{"S":"y"}}}`)

	fd, ok := FirstFieldDiff(aws, sim)
	if !ok {
		t.Fatal("expected field diff")
	}
	if fd.Path != "Item.Name.S" {
		t.Fatalf("path = %q, want Item.Name.S", fd.Path)
	}
	if !strings.Contains(fd.AWS, `"x"`) || !strings.Contains(fd.Simulith, `"y"`) {
		t.Fatalf("values = aws:%q sim:%q", fd.AWS, fd.Simulith)
	}
}

func TestFirstFieldDiff_missingKey(t *testing.T) {
	t.Parallel()

	aws := []byte(`{"Item":{"Id":{"S":"1"}}}`)
	sim := []byte(`{"Item":{"Id":{"S":"1"},"Name":{"S":"y"}}}`)

	fd, ok := FirstFieldDiff(aws, sim)
	if !ok {
		t.Fatal("expected field diff")
	}
	if fd.Path != "Item.Name" {
		t.Fatalf("path = %q", fd.Path)
	}
	if fd.AWS != "(missing)" {
		t.Fatalf("aws = %q", fd.AWS)
	}
}

func TestFirstFieldDiff_arrayIndex(t *testing.T) {
	t.Parallel()

	aws := []byte(`{"Items":[{"Pk":{"S":"a"}},{"Pk":{"S":"b"}}]}`)
	sim := []byte(`{"Items":[{"Pk":{"S":"a"}},{"Pk":{"S":"c"}}]}`)

	fd, ok := FirstFieldDiff(aws, sim)
	if !ok {
		t.Fatal("expected field diff")
	}
	if fd.Path != "Items[1].Pk.S" {
		t.Fatalf("path = %q", fd.Path)
	}
}

func TestEqualWithDetail_reportsPath(t *testing.T) {
	t.Parallel()

	aws := []byte(`{"Item":{"Id":{"S":"1"},"Name":{"S":"x"}}}`)
	sim := []byte(`{"Item":{"Id":{"S":"1"},"Name":{"S":"y"}}}`)

	ok, diff, detail := EqualWithDetail(aws, sim)
	if ok || detail == nil {
		t.Fatalf("expected mismatch with detail, ok=%v detail=%v", ok, detail)
	}
	if !strings.Contains(diff, "first difference at: Item.Name.S") {
		t.Fatalf("diff = %q", diff)
	}
	if detail.Path != "Item.Name.S" {
		t.Fatalf("detail path = %q", detail.Path)
	}
}

func TestEqual_reportsDiffPath(t *testing.T) {
	t.Parallel()

	aws := []byte(`{"Item":{"Id":{"S":"1"},"Name":{"S":"x"}}}`)
	sim := []byte(`{"Item":{"Id":{"S":"1"},"Name":{"S":"y"}}}`)
	ok, diff := Equal(aws, sim)
	if ok {
		t.Fatal("expected mismatch")
	}
	if !strings.Contains(diff, "Item.Name.S") {
		t.Fatalf("diff = %q", diff)
	}
}
