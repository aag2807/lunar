// external/ holds pinned third-party test corpora as git submodules
// (JSONTestSuite). This file makes it a module of its own, so their Go code
// is not part of lunar's packages: go build ./... and go test ./... skip it.
module lunar/external

go 1.23.1
