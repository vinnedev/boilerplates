package testserver

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	commandPackage  = "github.com/vinnedev/boilerplates/go/http/cmd"
	startDeadline   = 20 * time.Second
	stopDeadline    = 20 * time.Second
	requestDeadline = 10 * time.Second
	pollInterval    = 50 * time.Millisecond
	readinessPath   = "/ready"
)

var client = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type Server struct {
	URL     string
	command *exec.Cmd
	output  *output
	exited  chan struct{}
	exitErr error
}

type Response struct {
	Status int
	Header http.Header
	Body   string
}

func Build(t *testing.T) string {
	t.Helper()

	if testing.Short() {
		t.Skip("integration test: builds and runs the service binary")
	}

	binary := filepath.Join(t.TempDir(), "service")

	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, commandPackage)
	if combined, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build %s: %v\n%s", commandPackage, err, combined)
	}

	return binary
}

func Start(t *testing.T, binary string, environment map[string]string) *Server {
	t.Helper()

	port := freePort(t)
	settings := maps.Clone(environment)
	settings["HOST"] = "127.0.0.1"
	settings["PORT"] = strconv.Itoa(port)

	server := &Server{
		URL:     "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)),
		command: newCommand(t, binary, settings, "serve"),
		output:  &output{},
		exited:  make(chan struct{}),
	}
	server.command.Stdout = server.output
	server.command.Stderr = server.output

	if err := server.command.Start(); err != nil {
		t.Fatalf("start %s: %v", binary, err)
	}

	go func() {
		server.exitErr = server.command.Wait()
		close(server.exited)
	}()

	t.Cleanup(func() {
		select {
		case <-server.exited:
		default:
			_ = server.command.Process.Kill()

			<-server.exited
		}
	})

	server.waitReady(t)

	return server
}

func Run(t *testing.T, binary string, environment map[string]string, arguments ...string) (string, error) {
	t.Helper()

	combined, err := newCommand(t, binary, environment, arguments...).CombinedOutput()

	return string(combined), err
}

func (server *Server) Request(t *testing.T, method, path, body string, header http.Header) Response {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), requestDeadline)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, method, server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build %s %s: %v", method, path, err)
	}

	maps.Copy(request.Header, header)

	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", method, path, err, server.Logs())
	}

	content, readErr := io.ReadAll(response.Body)
	closeErr := response.Body.Close()

	if err := errors.Join(readErr, closeErr); err != nil {
		t.Fatalf("read %s %s: %v", method, path, err)
	}

	return Response{Status: response.StatusCode, Header: response.Header, Body: string(content)}
}

func (server *Server) Logs() string {
	return server.output.String()
}

func (server *Server) Terminate(t *testing.T) {
	t.Helper()

	if err := server.command.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("signal service: %v", err)
	}
}

func (server *Server) Stop(t *testing.T) error {
	t.Helper()

	server.Terminate(t)

	return server.Wait(t)
}

func (server *Server) Wait(t *testing.T) error {
	t.Helper()

	select {
	case <-server.exited:
		return server.exitErr
	case <-time.After(stopDeadline):
		t.Fatalf("service did not stop within %s\n%s", stopDeadline, server.Logs())

		return nil
	}
}

func (server *Server) waitReady(t *testing.T) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), startDeadline)
	defer cancel()

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		if ready(ctx, server.URL+readinessPath) {
			return
		}

		select {
		case <-server.exited:
			t.Fatalf("service exited before it was ready: %v\n%s", server.exitErr, server.Logs())
		case <-ctx.Done():
			t.Fatalf("service not ready within %s\n%s", startDeadline, server.Logs())
		case <-ticker.C:
		}
	}
}

func ready(ctx context.Context, url string) bool {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return false
	}

	_, drainErr := io.Copy(io.Discard, response.Body)
	closeErr := response.Body.Close()

	return drainErr == nil && closeErr == nil && response.StatusCode == http.StatusOK
}

func newCommand(t *testing.T, binary string, environment map[string]string, arguments ...string) *exec.Cmd {
	t.Helper()

	command := exec.CommandContext(t.Context(), binary, arguments...)
	command.Dir = t.TempDir()
	command.Env = make([]string, 0, len(environment))

	for key, value := range environment {
		command.Env = append(command.Env, key+"="+value)
	}

	command.Cancel = func() error {
		return command.Process.Signal(os.Interrupt)
	}
	command.WaitDelay = stopDeadline

	return command
}

func freePort(t *testing.T) int {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}

	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listener address = %T, want *net.TCPAddr", listener.Addr())
	}

	if err := listener.Close(); err != nil {
		t.Fatalf("release port: %v", err)
	}

	return address.Port
}

type output struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (captured *output) Write(data []byte) (int, error) {
	captured.mutex.Lock()
	defer captured.mutex.Unlock()

	return captured.buffer.Write(data)
}

func (captured *output) String() string {
	captured.mutex.Lock()
	defer captured.mutex.Unlock()

	return captured.buffer.String()
}
