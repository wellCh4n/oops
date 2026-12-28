package kubernetes

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func parseLine(raw string) port.TimestampedLogLine {
	stamp, text, _ := strings.Cut(raw, " ")
	if _, e := time.Parse(time.RFC3339Nano, stamp); e == nil {
		return port.TimestampedLogLine{Time: stamp, Text: text}
	}
	return port.TimestampedLogLine{Text: raw}
}

// A bare CR terminates progress output immediately, even if no more
// bytes arrive. Suppress a following LF across network read boundaries.
func readLines(r io.Reader, visit func(string, bool) error) error {
	b := bufio.NewReaderSize(r, 64<<10)
	var line strings.Builder
	cr := false
	for {
		ch, e := b.ReadByte()
		if e != nil {
			if line.Len() > 0 {
				if err := visit(line.String(), true); err != nil {
					return err
				}
			}
			if e == io.EOF {
				return nil
			}
			return e
		}
		if cr && ch == '\n' {
			cr = false
			continue
		}
		cr = ch == '\r'
		if cr || ch == '\n' {
			drained := b.Buffered() == 0
			if cr && b.Buffered() == 1 {
				next, _ := b.Peek(1)
				drained = next[0] == '\n'
			}
			if e = visit(line.String(), drained); e != nil {
				return e
			}
			line.Reset()
		} else {
			line.WriteByte(ch)
		}
	}
}

const maxLogBytes = 64 << 10

func streamLines(r io.Reader, resume time.Time, sink port.EventStreamSink) (string, error) {
	var lines []port.TimestampedLogLine
	var stamp, last string
	size := len(`{"lines":[]}`)
	flush := func() error {
		if len(lines) == 0 {
			return nil
		}
		id := lines[len(lines)-1].Time
		if e := sink.Send("log", id, jsonString(port.LogBatch{Lines: lines})); e != nil {
			return e
		}
		if id != "" {
			last = id
		}
		lines = nil
		size = len(`{"lines":[]}`)
		return nil
	}
	skip := false
	e := readLines(r, func(raw string, drained bool) error {
		if !sink.IsOpen() {
			return context.Canceled
		}
		line := parseLine(raw)
		if line.Time != "" {
			stamp = line.Time
			t, _ := time.Parse(time.RFC3339Nano, stamp)
			skip = !resume.IsZero() && !t.After(resume)
		}
		if skip {
			return nil
		}
		line.Time = stamp
		for {
			part := line
			n := maxLogBytes
			if len(part.Text) < maxLogBytes {
				n = len(jsonString(part))
			}
			// Split oversized lines on UTF-8 boundaries, reserving room for
			// the timestamp, JSON escaping and batch envelope.
			if n > maxLogBytes-32 {
				// One byte may expand to six bytes in a JSON string.
				const chunk = (maxLogBytes - 256) / 6
				cut := min(len(part.Text), chunk)
				for cut > chunk-utf8.UTFMax && cut < len(part.Text) && !utf8.RuneStart(part.Text[cut]) {
					cut--
				}
				part.Text = part.Text[:cut]
				n = len(jsonString(part))
			}
			if len(lines) >= 500 || size+n+1 > maxLogBytes {
				if e := flush(); e != nil {
					return e
				}
			}
			lines = append(lines, part)
			size += n + 1
			line.Text = line.Text[len(part.Text):]
			if line.Text == "" {
				break
			}
		}
		if drained {
			return flush()
		}
		return nil
	})
	if e != nil {
		return last, e
	}
	e = flush()
	return last, e
}

func logOptions(container string, since time.Time, follow bool) *v1.PodLogOptions {
	opts := &v1.PodLogOptions{Container: container, Follow: follow, Timestamps: true}
	if !since.IsZero() {
		opts.SinceTime = ptr(meta.NewTime(since))
	} else if follow && container == "" {
		opts.TailLines = ptr(int64(2000))
	}
	return opts
}

func (g *Gateway) Stream(ctx context.Context, env *domain.Environment, ns, pod, id string, sink port.EventStreamSink) (io.Closer, error) {
	return runStream(ctx, sink, true, func(ctx context.Context) error {
		c, e := g.direct(env)
		if e != nil {
			return e
		}
		defer c.Close()
		api := c.Kube.CoreV1().Pods(ns)
		if _, e = api.Get(ctx, pod, meta.GetOptions{}); e != nil {
			if apierrors.IsNotFound(e) {
				return fmt.Errorf("Pod not found: %s", pod)
			}
			return e
		}
		since, _ := time.Parse(time.RFC3339Nano, id)
		r, e := api.GetLogs(pod, logOptions("", since, true)).Stream(ctx)
		if e != nil {
			return e
		}
		defer r.Close()
		_, e = streamLines(r, since, sink)
		if e != nil && ctx.Err() == nil && sink.IsOpen() {
			if _, err := api.Get(ctx, pod, meta.GetOptions{}); apierrors.IsNotFound(err) {
				return fmt.Errorf("Pod not found: %s", pod)
			}
			// The browser reconnects with Last-Event-ID unless it receives end.
			return context.Canceled
		}
		return e
	}), nil
}

func (g *Gateway) Download(ctx context.Context, env *domain.Environment, ns, pod string, since, until time.Time, out io.Writer) error {
	c, e := g.direct(env)
	if e != nil {
		return e
	}
	defer c.Close()
	api := c.Kube.CoreV1().Pods(ns)
	if _, e = api.Get(ctx, pod, meta.GetOptions{}); e != nil {
		return e
	}
	r, e := api.GetLogs(pod, logOptions("", since, false)).Stream(ctx)
	if e != nil {
		return e
	}
	defer r.Close()
	var t time.Time
	e = readLines(r, func(raw string, _ bool) error {
		if stamp := parseLine(raw).Time; stamp != "" {
			t, _ = time.Parse(time.RFC3339Nano, stamp)
		}
		if !t.IsZero() && t.Before(since) {
			return nil
		}
		if !until.IsZero() && t.After(until) {
			return io.EOF
		}
		_, err := io.WriteString(out, raw+"\n")
		return err
	})
	if e == io.EOF {
		return nil
	}
	return e
}

func (g *Gateway) Retention(ctx context.Context, env *domain.Environment, ns, pod string) port.PodLogRetention {
	empty := port.PodLogRetention{}
	c, e := g.client(env)
	if e != nil {
		return empty
	}
	p, e := c.Kube.CoreV1().Pods(ns).Get(ctx, pod, meta.GetOptions{})
	if e != nil || p.Spec.NodeName == "" {
		return empty
	}
	raw, e := c.Kube.CoreV1().RESTClient().Get().Resource("nodes").Name(p.Spec.NodeName).SubResource("proxy", "configz").DoRaw(ctx)
	if e != nil {
		return empty
	}
	var result struct {
		KubeletConfig struct {
			ContainerLogMaxSize  string
			ContainerLogMaxFiles int
		}
	}
	if json.Unmarshal(raw, &result) != nil {
		return empty
	}
	cfg := result.KubeletConfig
	return port.PodLogRetention{
		MaxFileSize: ptr(cmp.Or(cfg.ContainerLogMaxSize, "10Mi")),
		MaxFiles:    ptr(cmp.Or(cfg.ContainerLogMaxFiles, 5)),
	}
}
