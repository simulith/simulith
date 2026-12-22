// Separate module so local benchmark clones under runtime/artifacts/ do not
// pollute `go test ./...` for github.com/simulith/simulith/runtime (e.g. serverless template .go files in node_modules).
module github.com/simulith/simulith/runtime/artifacts

go 1.24
