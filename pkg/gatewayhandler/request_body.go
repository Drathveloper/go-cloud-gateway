package gatewayhandler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// unreadBodyGrace is how long a response waits for what is left of a request body that
// nobody is going to read: see requestBody.giveUp.
const unreadBodyGrace = 100 * time.Millisecond

// errRequestBodyAbandoned is the error of the reads of a request body that was abandoned
// because the route timed out. It is a context.DeadlineExceeded: the http transport may
// report it instead of the timeout that caused it, and both must be answered alike.
var errRequestBodyAbandoned = fmt.Errorf("request body abandoned: %w", context.DeadlineExceeded)

// requestBody is the body of the inbound request. It sits under the replayable body of
// the gateway request, so every read of the client goes through it: the reads of the
// http transport that forwards the body to the backend, which run on another goroutine,
// and the ones of a filter that captures it.
//
// It knows whether the client has been read to the end, and it owns the read deadline of
// the connection in the two cases the server read timeout does not fit: see Abandon and
// renewReadDeadline.
//
// A nil requestBody is a request without a body: Abandon, renewReadDeadline and release
// are then no-ops.
type requestBody struct {
	body io.ReadCloser
	// writer is the response writer of the request, which gives access to the read
	// deadline of its connection.
	writer http.ResponseWriter
	// ended is closed once done is set. It is only made when the handler waits for it: see
	// keepFlowing.
	ended chan struct{}
	// graceEnd is when the grace of the rest of the body ends. It is zero until the grace
	// starts, which it does once: see giveUp.
	graceEnd time.Time
	// timeout is the deadline given to every read while renew is set.
	timeout time.Duration
	// mu guards the fields below, and is held while the read deadline is set: no
	// deadline may be set once the body is done, as the connection moves on to
	// detecting a client that goes away and then to its next request.
	mu sync.Mutex
	// done is set once a read failed, io.EOF included, the body was closed or the
	// handler released it: nothing is left to read. See end.
	done bool
	// renew is set while every read has to renew the read deadline.
	renew bool
	// abandoned is set once Abandon made the reads fail.
	abandoned bool
	// settled is set once the handler has decided how to answer: the body cannot be
	// abandoned after that. See settle.
	settled bool
	// givenUp is set once giveUp has set a deadline for the rest of the body.
	givenUp bool
	// started is set once the body has been read from.
	started bool
	// duplex is set once the body keeps flowing to the backend while the response is
	// sent. The server does not read the rest of the body on its own then.
	duplex bool
	// http1 is whether the request came over HTTP/1, where the server reads the rest
	// of the body before it writes the response.
	http1 bool
}

// trackRequestBody puts a requestBody in place of the body of the request and returns it.
// It returns nil when the request has no body, which HTTP/2 tells by its length alone.
func trackRequestBody(writer http.ResponseWriter, request *http.Request) *requestBody {
	if request.Body == nil || request.Body == http.NoBody || request.ContentLength == 0 {
		return nil
	}
	body := &requestBody{body: request.Body, writer: writer, http1: request.ProtoMajor == 1}
	request.Body = body
	return body
}

// Read reads from the client. After renewReadDeadline every read gets its own deadline.
func (b *requestBody) Read(output []byte) (int, error) {
	b.startRead()
	read, err := b.body.Read(output)
	if err != nil {
		err = b.finish(err)
	}
	return read, err
}

// Close closes the body of the request. The deadline of the last read is left in place:
// it bounds what net/http still reads of the body to be able to reuse the connection.
//
// The http transport closes the body before it has read it to the end when it gives up
// on the request, because the backend cannot be reached for instance. Closing a body
// makes net/http read what is left of it, so the transport, and the error it reports,
// would wait for the client: the rest of the body gets the same grace as in giveUp.
// Once the handler is answering, a new deadline could outlive a body that the server has
// read to the end by then, see settle: only release sets one, when that cannot happen.
func (b *requestBody) Close() error {
	b.mu.Lock()
	if !b.settled {
		b.giveUpLocked()
	}
	b.mu.Unlock()
	b.release()
	return b.body.Close() //nolint:wrapcheck
}

// Abandon makes the pending and the future reads of the body fail at once, unless it has
// been read to the end. The gateway calls it when the route times out and the handler
// before it answers a timeout: a body that is still arriving is of no use anymore, but
// the http transport does not return before the read it is waiting on does, and net/http
// reads what is left of the body before it writes the response, both for as long as the
// server read timeout allows. The server closes the connection after the response, as it
// cannot be reused without reading the rest of the body.
//
// It is safe to call from any goroutine and at any time: it does nothing once the
// handler has released the body.
func (b *requestBody) Abandon() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done || b.settled {
		return
	}
	b.abandoned = true
	_ = http.NewResponseController(b.writer).SetReadDeadline(time.Unix(1, 0))
}

// settle stops the body from being abandoned from now on and reports whether it has
// been. The handler calls it right before it answers, and closes the connection after
// the response of an abandoned body.
//
// net/http closes that connection on its own when part of the body is left unread, but
// not in the one case Abandon cannot tell apart: a read that is returning the end of the
// body. net/http has then already started the background read that detects a client that
// goes away, the deadline in the past makes that read fail, and net/http cancels the
// context of the connection for good, without closing it. Every later request of a
// connection kept alive in that state would start with a cancelled context.
func (b *requestBody) settle() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.settled = true
	return b.abandoned
}

// startRead records that the body is being read and, after renewReadDeadline, gives the
// read that is about to start its own deadline.
func (b *requestBody) startRead() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.started = true
	if b.renew {
		_ = http.NewResponseController(b.writer).SetReadDeadline(time.Now().Add(b.timeout))
	}
}

// giveUp bounds how long the server waits for what is left of the body, once nothing
// needs it anymore: the handler calls it before it writes an error of the gateway, and
// release does it at the end of a response that was sent while the body was arriving.
//
// On HTTP/1 the server reads the rest of the body before it writes the response, to be
// able to reuse the connection, for as long as the server read timeout allows: the
// client of a slow upload only learnt that it was rejected once it had sent everything.
// The response now waits for unreadBodyGrace at most. A body that is complete by then,
// which is the usual case, keeps its connection: giving up at once would close the
// connection of every request with a body that the gateway rejects. Past the grace the
// response is sent and the server closes the connection.
//
// The grace of a body starts once: a second call, or one after keepFlowing, does not make
// it longer.
//
// It does nothing on HTTP/2, where the server does not wait for the body, nor once the
// body has been read to the end or abandoned.
func (b *requestBody) giveUp() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.giveUpLocked()
}

func (b *requestBody) giveUpLocked() {
	if !b.http1 || b.done || b.abandoned {
		return
	}
	b.renew = false
	if err := http.NewResponseController(b.writer).SetReadDeadline(b.startGrace()); err == nil {
		// A read that is returning the end of the body clears it: see finish.
		b.givenUp = true
	}
}

// startGrace returns when the grace of the rest of the body ends, and starts it if it has
// not been started yet.
func (b *requestBody) startGrace() time.Time {
	if b.graceEnd.IsZero() {
		b.graceEnd = time.Now().Add(unreadBodyGrace)
	}
	return b.graceEnd
}

// end records that nothing is left to read of the body.
func (b *requestBody) end() {
	if b.done {
		return
	}
	b.done = true
	if b.ended != nil {
		close(b.ended)
	}
}

// keepFlowing lets the body keep flowing to the backend while its response is sent, when
// the backend answered before the end of the body, and reports whether it does. The
// connection has to be closed after the response then.
//
// The backend may need the rest of the body to finish its response, and a deadline would
// not only end the body: the read of the http transport that forwards it would fail, and
// the transport then drops the connection to the backend, response included. Without
// full duplex, which is enabled here, the server would read the rest of the body itself
// and throw it away before it writes the response.
//
// The body first gets the grace of giveUp to come to its end, which is the usual case and
// keeps the connection. It is given up on once the response has been sent: see release.
//
// A body that nobody has read from by the end of the grace is not on its way to the
// backend, and one whose response writer does not support full duplex cannot be: they are
// given up on as in the response of an error. That is not known any earlier: the http
// transport sends the headers of the request, which a backend can answer to, before it
// reads the body.
func (b *requestBody) keepFlowing(ctx context.Context) bool {
	if b == nil || !b.http1 {
		return false
	}
	if ended := b.waitForEnd(); ended != nil {
		grace := time.NewTimer(unreadBodyGrace)
		defer grace.Stop()
		select {
		case <-ended:
		case <-grace.C:
		case <-ctx.Done():
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done || b.abandoned {
		return false
	}
	b.duplex = b.started && http.NewResponseController(b.writer).EnableFullDuplex() == nil
	if !b.duplex {
		b.giveUpLocked()
	}
	return b.duplex
}

// waitForEnd starts the grace of the body and returns the channel that is closed when the
// body ends, or nil when there is nothing to wait for.
func (b *requestBody) waitForEnd() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done || b.abandoned {
		return nil
	}
	b.startGrace()
	b.ended = make(chan struct{})
	return b.ended
}

// finish records that a read failed, so nothing is left to read, and returns the error
// the read must report.
//
// At the end of the body net/http clears the read deadline of the connection and starts
// the background read that detects a client that goes away. A deadline set after that
// makes that read fail, which cancels the request: renewReadDeadline and giveUp may have
// set one while the last read was returning, so it is cleared here. After any other error
// the deadline stays: clearing it would let net/http wait for the client without a limit.
func (b *requestBody) finish(err error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.end()
	renewed := b.renew
	b.renew = false
	if errors.Is(err, io.EOF) {
		if renewed || b.givenUp {
			_ = http.NewResponseController(b.writer).SetReadDeadline(time.Time{})
		}
		return err
	}
	if b.abandoned {
		return fmt.Errorf("%w: %w", errRequestBodyAbandoned, err)
	}
	return err
}

// release stops the body from setting read deadlines. The handler calls it before it
// returns, as the connection is not its own after that, while the http transport may
// still be reading the body and the gateway abandoning it.
//
// A body that was flowing to the backend during the response is given up on here. Closing
// it waits for the read the http transport has in progress, and the server writes the end
// of the response after that: without a deadline of its own, a client that keeps its
// request open would only see the response end when that read does.
func (b *requestBody) release() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.duplex {
		b.giveUpLocked()
	}
	b.end()
	b.givenUp = false
	b.renew = false
}

// renewReadDeadline replaces the server read timeout, a deadline for the whole request,
// by a deadline of the given timeout renewed on every read. It is called when the
// response of a streaming route is about to be sent, and it does nothing when the body
// has been read to the end by then, which is the case unless the backend answers while
// the client is still sending.
//
// On HTTP/1 the server reads the rest of the body before it writes the response, and
// throws it away: the body can only keep flowing to the backend in full duplex mode,
// which is enabled here. HTTP/2 always allows it.
//
// A response writer that does not support read deadlines keeps the server read timeout.
func (b *requestBody) renewReadDeadline(timeout time.Duration) {
	if b == nil || timeout <= 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	// An abandoned body stays unreadable: its connection is closed after the response.
	if b.done || b.abandoned {
		return
	}
	controller := http.NewResponseController(b.writer)
	// This also bounds a read that is already waiting for the client.
	if err := controller.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return
	}
	b.duplex = controller.EnableFullDuplex() == nil
	b.timeout = timeout
	b.renew = true
}
