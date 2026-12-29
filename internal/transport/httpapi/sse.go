package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/transport/sse"
)

func (h *Handler) serveSSE(w http.ResponseWriter, r *http.Request, start func(ctx context.Context, sink domain.EventStreamSink) (io.Closer, error)) {
	stream, err := sse.NewStream(w, r, h.deps.ShutdownCtx)
	if err != nil {
		writeError(w, err)
		return
	}
	closer, err := start(stream.Context(), stream)
	if err != nil {
		if !stream.Started() {
			stream.Abort()
			writeError(w, err)
			return
		}
		encoded, _ := json.Marshal(err.Error())
		_ = stream.Send("error", "", string(encoded))
		_ = stream.Send("end", "", "{}")
		_ = stream.Close()
		return
	}
	stream.Start()
	if closer != nil {
		stream.Attach(closer)
	}
	stream.Wait()
}

func (h *Handler) serveSSENoCloser(w http.ResponseWriter, r *http.Request, start func(ctx context.Context, sink domain.EventStreamSink) error) {
	h.serveSSE(w, r, func(ctx context.Context, sink domain.EventStreamSink) (io.Closer, error) {
		return nil, start(ctx, sink)
	})
}
