package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Exercise real HTTP/1.1 framing: a body limit must not depend on Content-Length.
func TestAdmissionBodyBoundaries(t *testing.T) {
	const valid = `{"kind":"demo.checksum","payload":"hello"}`
	type boundaryCase struct {
		name, body string
		status     int
		code       string
	}
	var cases []boundaryCase
	for _, size := range []int{(16 << 10) - 1, 16 << 10, (16 << 10) + 1} {
		status, code := http.StatusAccepted, ""
		if size > 16<<10 {
			status, code = http.StatusRequestEntityTooLarge, "body_too_large"
		}
		padding := strings.Repeat(" ", size-len(valid))
		for _, position := range []string{"leading", "trailing"} {
			body := padding + valid
			if position == "trailing" {
				body = valid + padding
			}
			cases = append(cases, boundaryCase{fmt.Sprintf("%s/%d_bytes", position, size), body, status, code})
		}
	}
	// The decoded UTF-8 payload has a separate byte limit, not a rune limit.
	for _, size := range []int{4096, 4097} {
		payload := strings.Repeat("é", 2048) + strings.Repeat("a", size-4096)
		status, code := http.StatusAccepted, ""
		if size > 4096 {
			status, code = http.StatusBadRequest, "invalid_request"
		}
		cases = append(cases, boundaryCase{fmt.Sprintf("payload/%d_bytes", size), `{"kind":"demo.checksum","payload":"` + payload + `"}`, status, code})
	}
	for _, tc := range cases {
		for _, chunked := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/chunked=%t", tc.name, chunked), func(t *testing.T) {
				_, api := fixture(t)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if chunked {
						if r.ContentLength != -1 || len(r.TransferEncoding) != 1 || r.TransferEncoding[0] != "chunked" {
							t.Errorf("expected chunked request: length=%d encoding=%v", r.ContentLength, r.TransferEncoding)
						}
					} else if r.ContentLength <= 0 || len(r.TransferEncoding) != 0 {
						t.Errorf("expected Content-Length request: length=%d encoding=%v", r.ContentLength, r.TransferEncoding)
					}
					api.ServeHTTP(w, r)
				}))
				defer server.Close()
				client := server.Client()
				defer client.CloseIdleConnections()
				submit := func(body string) (int, http.Header, []byte) {
					t.Helper()
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
					defer cancel()
					var reader io.Reader = strings.NewReader(body)
					if chunked {
						// Hide Len so net/http sends chunked transfer encoding.
						reader = struct{ io.Reader }{reader}
					}
					req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/v1/jobs", reader)
					if err != nil {
						t.Fatal(err)
					}
					req.Header.Set("Idempotency-Key", "boundary-key")
					req.Header.Set("Content-Type", "application/json")
					resp, err := client.Do(req)
					if err != nil {
						t.Fatal(err)
					}
					defer resp.Body.Close()
					data, err := io.ReadAll(resp.Body)
					if err != nil {
						t.Fatal(err)
					}
					return resp.StatusCode, resp.Header, data
				}
				status, headers, data := submit(tc.body)
				if status != tc.status {
					t.Fatalf("status=%d want=%d body=%s", status, tc.status, data)
				}
				if tc.code != "" {
					var response struct {
						Error struct{ Code string } `json:"error"`
					}
					if err := json.Unmarshal(data, &response); err != nil || response.Error.Code != tc.code {
						t.Fatalf("error code: body=%s err=%v", data, err)
					}
					// Failed decoding/validation must not consume the idempotency key.
					status, headers, data = submit(valid)
					if status != http.StatusAccepted {
						t.Fatalf("corrected request: status=%d body=%s", status, data)
					}
				}
				if headers.Get("Idempotency-Replayed") != "false" || headers.Get("Location") == "" {
					t.Fatalf("acceptance headers=%v", headers)
				}
				// Whitespace must not change the normalized spec or job identity.
				replayBody := strings.TrimSpace(tc.body)
				if tc.code != "" {
					replayBody = valid
				}
				status, replayHeaders, data := submit(replayBody)
				if status != http.StatusOK || replayHeaders.Get("Idempotency-Replayed") != "true" || replayHeaders.Get("Location") != headers.Get("Location") {
					t.Fatalf("replay: status=%d headers=%v body=%s", status, replayHeaders, data)
				}
			})
		}
	}
}
