package pclog

import (
	"path/filepath"
	"sync"
	"testing"
)

// The output of a stopped process can still arrive while its log is closed.
func TestPCLog_WriteDuringClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "process.log")
	for range 500 {
		l := NewLogger()
		l.Open(path, nil)

		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				for range 20 {
					l.Info("out", "api", 0)
					l.Error("err", "api", 0)
				}
			})
		}
		l.Close()
		wg.Wait()
	}
}
