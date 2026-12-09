package httpapi

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/w4llisz/small-chain-platform/internal/jobs"
)

type admissionCounter struct {
	jobBackend
	calls atomic.Int32
}

func (b *admissionCounter) Submit(ctx context.Context, key string, spec jobs.Spec) (jobs.Job, bool, error) {
	b.calls.Add(1)
	return b.jobBackend.Submit(ctx, key, spec)
}

// A Reader may return data and an error together, or defer the error until
// the next Read. Both forms must prevent admission, even after a complete JSON value.
type interruptedBody struct {
	data     string
	err      error
	together bool
	closed   bool
}

func (b *interruptedBody) Read(p []byte) (int, error) {
	n := copy(p, b.data)
	b.data = b.data[n:]
	if len(b.data) == 0 && (b.together || n == 0) {
		return n, b.err
	}
	return n, nil
}
func (b *interruptedBody) Close() error { b.closed = true; return nil }

func assertInterruptedRejection(t *testing.T, api *API, backend *admissionCounter, status int, headers http.Header, body string) {
	t.Helper()
	if status != http.StatusBadRequest || !strings.Contains(body, `"code":"invalid_json"`) || strings.Contains(body, "private-read-error") {
		t.Fatalf("rejection: status=%d body=%s", status, body)
	}
	if headers.Get("Location") != "" || headers.Get("Idempotency-Replayed") != "" || backend.calls.Load() != 0 {
		t.Fatalf("rejected request reached admission: calls=%d headers=%v", backend.calls.Load(), headers)
	}
	retry := request(api, "POST", "/v1/jobs", "interrupted-key", `{"kind":"demo.checksum"}`)
	if retry.Code != http.StatusAccepted || retry.Header().Get("Idempotency-Replayed") != "false" || backend.calls.Load() != 1 {
		t.Fatalf("corrected submission: calls=%d status=%d body=%s", backend.calls.Load(), retry.Code, retry.Body.String())
	}
}

func TestInterruptedBodyNeverReachesAdmission(t *testing.T) {
	for _, data := range []string{`{"kind":`, `{"kind":"demo.checksum"}`, `{"kind":"demo.checksum"} `} {
		for _, together := range []bool{false, true} {
			t.Run(fmt.Sprintf("%q/together=%t", data, together), func(t *testing.T) {
				_, api := fixture(t)
				backend := &admissionCounter{jobBackend: api.backend}
				api.backend = backend
				body := &interruptedBody{data: data, err: errors.New("private-read-error"), together: together}
				r := httptest.NewRequest(http.MethodPost, "/v1/jobs", body)
				r.Header.Set("Idempotency-Key", "interrupted-key")
				w := httptest.NewRecorder()
				api.ServeHTTP(w, r)
				if !body.closed {
					t.Error("request body was not closed")
				}
				assertInterruptedRejection(t, api, backend, w.Code, w.Header(), w.Body.String())
			})
		}
	}
}

func TestTruncatedHTTPBodyNeverReachesAdmission(t *testing.T) {
	for _, body := range []string{`{"kind":`, `{"kind":"demo.checksum"}`} {
		t.Run(body, func(t *testing.T) {
			_, api := fixture(t)
			backend := &admissionCounter{jobBackend: api.backend}
			api.backend = backend
			server := httptest.NewServer(api)
			defer server.Close()
			conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			// Advertise more bytes than sent, then close only the write half so the
			// server sees unexpected EOF and the client can still inspect its response.
			_, err = fmt.Fprintf(conn, "POST /v1/jobs HTTP/1.1\r\nHost: localhost\r\nIdempotency-Key: interrupted-key\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body)+10, body)
			if err != nil {
				t.Fatal(err)
			}
			if err := conn.(*net.TCPConn).CloseWrite(); err != nil {
				t.Fatal(err)
			}
			resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			data, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			assertInterruptedRejection(t, api, backend, resp.StatusCode, resp.Header, string(data))
		})
	}
}
