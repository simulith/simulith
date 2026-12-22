# Java invoke bootstrap (Simulith)

Embedded classes used by Lambda `java*` subprocess invoke (`go:embed javabootstrap/out/*`).

Rebuild after editing `Bootstrap.java` or `HandlerContext.java`:

```bash
cd runtime/internal/services/lambda/javabootstrap
javac --release 11 -d out Bootstrap.java HandlerContext.java
# or: bash build.sh
```

Requires JDK on PATH (`javac` + `java`).
