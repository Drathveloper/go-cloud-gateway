package bootstrap_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A backend may answer while it is still reading the request body and need the rest of it
// to finish its response, or just take longer to send it than the gateway waits for the
// rest of a body that nobody needs. Cutting the body then makes the http transport drop
// the connection to the backend, and the client gets a truncated response.
func TestInitialize_ResponseThatStartsDuringTheUploadIsNotCut(t *testing.T) {
	const (
		// The upload lasts 400ms and the beats 300ms, both longer than the 100ms the
		// rest of an unneeded body gets.
		lines    = 20
		beats    = 15
		interval = 20 * time.Millisecond
	)
	tests := []struct {
		backend     http.HandlerFunc
		name        string
		expected    string
		knownLength bool
	}{
		{name: "response made of the request body", backend: echoTheBody, expected: uploadLines(lines)},
		{
			name:        "response made of a request body of known length",
			backend:     echoTheBody,
			expected:    uploadLines(lines),
			knownLength: true,
		},
		{
			name: "response that does not depend on the request body",
			backend: func(writer http.ResponseWriter, request *http.Request) {
				if !startAnswer(writer) {
					return
				}
				go func() { _, _ = io.Copy(io.Discard, request.Body) }()
				beat(writer, request, interval, beats)
			},
			expected: strings.Repeat("beat\n", beats),
		},
	}
	for _, protocol := range bodyTestProtocols {
		for _, tt := range tests {
			t.Run(protocol.name+" "+tt.name, func(t *testing.T) {
				gatewayURL, client := bodyTestGateway{
					backendURL: newBodyTestBackend(t, tt.backend),
					timeout:    5 * time.Second,
					http2:      protocol.http2,
				}.start(t)
				ctx, cancel := context.WithTimeout(t.Context(), bodyTestWait)
				defer cancel()
				body := startUpload(ctx, lines, interval, false)
				if tt.knownLength {
					body.withLength(lines)
				}

				res := body.post(ctx, t, client, gatewayURL+"/upload")
				defer res.Body.Close() //nolint:errcheck
				select {
				case <-body.done:
					require.Fail(t, "the response was held back until the end of the upload")
				default:
				}
				received, err := io.ReadAll(res.Body)

				require.NoError(t, err, "the response was cut")
				assert.Equal(t, tt.expected, string(received))
				// The connection of an HTTP/1.1 request whose body may be left unread
				// cannot be kept, and the response says so.
				assert.Equal(t, !protocol.http2, res.Close)
			})
		}
	}
}

// The response of a streaming route ends when the backend ends it, also for a client that
// keeps its side of the exchange open: closing the request body waits for the read that is
// in progress, which would hold back the last chunk for as long as the route timeout.
func TestInitialize_StreamingRouteResponseEndsWhileTheRequestBodyIsOpen(t *testing.T) {
	const routeTimeout = 1500 * time.Millisecond
	for _, protocol := range bodyTestProtocols {
		t.Run(protocol.name, func(t *testing.T) {
			backend := newBodyTestBackend(t, func(writer http.ResponseWriter, _ *http.Request) {
				if startAnswer(writer) {
					_, _ = io.WriteString(writer, "bye\n")
				}
			})
			gatewayURL, client := bodyTestGateway{
				backendURL: backend,
				timeout:    routeTimeout,
				streaming:  true,
				http2:      protocol.http2,
			}.start(t)
			ctx, cancel := context.WithTimeout(t.Context(), bodyTestWait)
			defer cancel()
			start := time.Now()

			res := startUpload(ctx, 1, time.Millisecond, true).post(ctx, t, client, gatewayURL+"/bye")
			defer res.Body.Close() //nolint:errcheck
			received, err := io.ReadAll(res.Body)

			require.NoError(t, err)
			assert.Equal(t, "bye\n", string(received))
			assert.Less(t, time.Since(start), routeTimeout/2, "the end of the response was held back")
		})
	}
}
