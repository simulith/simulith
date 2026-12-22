#!/usr/bin/env bash
# Rebuild invoke-bootstrap.jar (Bootstrap + HandlerContext). Requires JDK.
set -euo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$DIR"
mkdir -p out
javac --release 11 -d out Bootstrap.java HandlerContext.java
jar cf invoke-bootstrap.jar -C out .
echo "Built $DIR/invoke-bootstrap.jar"
