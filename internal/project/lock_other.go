//go:build js || wasip1

package project

// tryLock always succeeds: WebAssembly hosts have no file locks, and an
// embedder there compiles in memory (Options.Virtual) and writes nothing.
func tryLock(path string) (release func(), busy bool, err error) {
	return func() {}, false, nil
}
