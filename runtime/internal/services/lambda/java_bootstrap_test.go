package lambda

import (
	"encoding/binary"
	"testing"
)

func TestParseJavaHandler(t *testing.T) {
	t.Parallel()
	class, method, err := parseJavaHandler("com.example.App::handleRequest")
	if err != nil || class != "com.example.App" || method != "handleRequest" {
		t.Fatalf("got %q %q err=%v", class, method, err)
	}
	_, _, err = parseJavaHandler("bad.handler")
	if err == nil {
		t.Fatal("expected error for dot handler")
	}
}

// Embedded bootstrap must target Java 11+ runtimes (class file major <= 55).
func TestJavaBootstrapClassFileVersion(t *testing.T) {
	t.Parallel()
	data, err := javaBootstrapClasses.ReadFile("javabootstrap/out/Bootstrap.class")
	if err != nil {
		t.Fatalf("read Bootstrap.class: %v", err)
	}
	if len(data) < 8 || binary.BigEndian.Uint32(data[:4]) != 0xCAFEBABE {
		t.Fatal("invalid class file magic")
	}
	major := binary.BigEndian.Uint16(data[6:8])
	const java11Major = 55
	if major > java11Major {
		t.Fatalf("Bootstrap.class major version %d; rebuild with javac --release 11 (max %d)", major, java11Major)
	}
}
