package runtime

import (
	"context"
	"os/signal"
	"syscall"

	"github.com/asymmetric-effort/zombie/sdk/internal"
	"github.com/asymmetric-effort/zombie/sdk/log"
	"github.com/asymmetric-effort/zombie/sdk/secrets"
	"github.com/asymmetric-effort/zombie/sdk/stats"
	"github.com/asymmetric-effort/zombie/sdk/zombie"
)

// Decorate wraps an entry point function and returns a function
// that runs it and gives the exit code and the error.
//
// The decorator creates context with signal handling (SIGINT, SIGTERM, SIGHUP),
// creates channels, binds scope, starts socket goroutines, runs the entry point
// via zombie.Go, waits for the result, flushes logs/stats, destroys secrets,
// and returns the exit code.
func Decorate(entryPoint func() error) func() (int, error) {
	return func() (int, error) {
		// The outer scope: the author never sees these four.
		ctx, stop := signal.NotifyContext(context.Background(),
			syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		defer stop()
		in := make(chan []byte)
		out := make(chan []byte)
		done := make(chan error, 1)

		// Give the modules of the SDK access to the scope.
		internal.Bind(ctx, in, out, done)

		// Goroutines move data between the sockets and the channels.
		conn := internal.Start(ctx, in, out)
		internal.ActiveConn = conn

		// Run the entry point function. The first result ends the
		// invocation: its return value, or a panic in any goroutine
		// that zombie.Go started, which includes this one.
		zombie.Go(func() { internal.Finish(entryPoint()) })
		err := <-done

		// Clean up before every exit.
		if err != nil {
			log.Error([]byte(err.Error()), nil)
		}
		conn.SendAndClose(err)
		secrets.DestroyAll()
		log.FlushAndWait()
		stats.FlushAndWait()

		if err != nil {
			return 1, err
		}
		return 0, nil
	}
}
