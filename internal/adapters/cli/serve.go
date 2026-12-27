package cli

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/nestai-tools/genesis/internal/adapters/api"
	"github.com/nestai-tools/genesis/internal/platform"
)

// Version is set by the release build.
var Version = "dev"

func runServe(args []string, out, stderr io.Writer) int {
	f := flag.NewFlagSet("genesis serve", flag.ContinueOnError)
	f.SetOutput(stderr)
	var o api.Options
	port := f.Int("port", 7890, "Local TCP port (0 selects a free port).")
	f.StringVar(&o.Root, "root", "", "Existing parent directory for workspaces, e.g. ./calls.")
	f.Func("workspace", "Restrict access to a registered alias. Repeatable, excludes --root.", func(alias string) error { o.Workspaces = append(o.Workspaces, alias); return nil })
	f.BoolVar(&o.Write, "write", false, "Allow uploads and workspace changes. Creating workspaces also needs --root.")
	f.BoolVar(&o.AllowAI, "allow-ai", false, "Allow explicit provider requests and charges. Requires --write.")
	f.Usage = func() {
		fmt.Fprintln(stderr, "Usage: genesis serve [--port 7890] [--root DIR | --workspace ALIAS ...] [--write [--allow-ai]]")
		fmt.Fprintln(stderr, "Listens on 127.0.0.1. Use GENESIS_SERVE_TOKEN or read the temporary token file printed at startup.")
		f.PrintDefaults()
	}
	if err := f.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if f.NArg() != 0 || *port < 0 || *port > 65535 {
		f.Usage()
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	o.Prepare = prepareProvider
	o.Watch = func(root string) api.Reader { return api.Reader(watchReader(root)) }
	o.Version = Version
	o.Token = os.Getenv("GENESIS_SERVE_TOKEN")
	// Child processes such as converters and providers must not inherit the API token.
	if o.Token != "" {
		if err := os.Unsetenv("GENESIS_SERVE_TOKEN"); err != nil {
			return fail(stderr, "serve", err)
		}
		defer os.Setenv("GENESIS_SERVE_TOKEN", o.Token)
	}
	var path string
	if o.Token == "" {
		o.Token = rand.Text() + rand.Text()
		dir, err := platform.ConfigDir()
		if err != nil {
			return fail(stderr, "serve", err)
		}
		if err = os.MkdirAll(dir, 0700); err != nil {
			return fail(stderr, "serve", err)
		}
		f, err := os.CreateTemp(dir, "serve-*.token")
		if err != nil {
			return fail(stderr, "serve", err)
		}
		path = f.Name()
		defer os.Remove(path)
		_, err = io.WriteString(f, o.Token)
		if err = errors.Join(err, f.Close()); err != nil {
			return fail(stderr, "serve", err)
		}
	}
	app, err := api.New(ctx, o)
	if err != nil {
		return fail(stderr, "serve", err)
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		return fail(stderr, "serve", err)
	}
	srv := &http.Server{Handler: app, BaseContext: func(net.Listener) context.Context { return ctx }, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 2 * time.Minute, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	fmt.Fprintf(out, "Genesis API · http://%s/v2 (FlatBuffers) · /v1 (JSON) · write=%t · ai=%t\n", ln.Addr(), o.Write, o.AllowAI)
	if path != "" {
		fmt.Fprintln(out, "Bearer token file · "+path)
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case <-ctx.Done():
	case err = <-done:
		stop()
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if e := srv.Shutdown(shutdown); e != nil {
		_ = srv.Close()
		err = e
	}
	if e := app.Shutdown(shutdown); e != nil {
		err = e
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fail(stderr, "serve", err)
	}
	return 0
}
