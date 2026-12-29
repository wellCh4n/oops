package domain

// EventStreamSink is a transport-neutral one-way named SSE event channel.
type EventStreamSink interface {
	IsOpen() bool
	Send(event, id, data string) error
	Close() error
}

// StreamSink is a transport-neutral bidirectional terminal stream output sink.
type StreamSink interface {
	IsOpen() bool
	SendText(text string) error
	SendBinary(data []byte) error
	Close() error
	CloseWithError() error
}

// TerminalSession represents an attached interactive TTY exec session.
type TerminalSession interface {
	Write(data []byte) error
	Resize(cols, rows uint16) error
	Close() error
}
