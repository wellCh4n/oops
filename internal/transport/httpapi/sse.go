package httpapi

import (
	"io"
	"net/http"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/transport/sse"
)

func serveSSE(w http.ResponseWriter, r *http.Request, start func(sink domain.EventStreamSink) (io.Closer, error)) {
	stream, err := sse.NewStream(w, r)
	if err != nil {
		writeError(w, err)
		return
	}
	closer, err := start(stream)
	if err != nil {
		_ = stream.Send("error", "", err.Error())
		_ = stream.Send("end", "", "")
		_ = stream.Close()
		return
	}
	if closer != nil {
		stream.Attach(closer)
	}
	stream.Wait()
}

func serveSSENoCloser(w http.ResponseWriter, r *http.Request, start func(sink domain.EventStreamSink) error) {
	serveSSE(w, r, func(sink domain.EventStreamSink) (io.Closer, error) {
		return nil, start(sink)
	})
}
