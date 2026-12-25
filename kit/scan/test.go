package scan

import (
	"os"
	"syscall"
)

// Test runs the tests of a package that reads PDFs. The reader is the program itself, called once more, and in
// a test that is the test: func TestMain(m *testing.M) { scan.Test(m) }
func Test(m interface{ Run() int }) {
	if len(os.Args) > 1 && os.Args[1] == Command {
		if err := Main(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		return
	}
	// Tests may be built with C, the app is not. A thread of C sets aside as much as this limit allows, by
	// default 8 MB, and in the reader that would be taken from its share.
	var l syscall.Rlimit
	if syscall.Getrlimit(syscall.RLIMIT_STACK, &l) == nil {
		l.Cur = min(l.Cur, 512<<10)
		_ = syscall.Setrlimit(syscall.RLIMIT_STACK, &l)
	}
	os.Exit(m.Run())
}
