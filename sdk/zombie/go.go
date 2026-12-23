package zombie

import (
	"fmt"

	"github.com/asymmetric-effort/zombie/sdk/internal"
)

// Go runs a function in a new goroutine. A panic in it becomes
// an error that ends the invocation — it does not crash the process.
// The first result (return or panic) ends the invocation.
func Go(f func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				internal.Finish(fmt.Errorf("panic: %v", r))
			}
		}()
		f()
	}()
}
