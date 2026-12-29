package kubernetes

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"k8s.io/client-go/tools/remotecommand"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/domain"
)

const listScript = `set -e
target=$1
if [ -z "$target" ]; then target=/; fi
if [ ! -e "$target" ] && [ ! -L "$target" ]; then echo __OOPS_NOT_FOUND__; exit 0; fi
if [ ! -d "$target/" ]; then echo __OOPS_NOT_DIR__; exit 0; fi
cd "$target" 2>/dev/null || { echo __OOPS_DENIED__; exit 0; }
for entry in .* *; do
  [ "$entry" = "." ] && continue
  [ "$entry" = ".." ] && continue
  [ "$entry" = "*" ] && continue
  [ "$entry" = ".*" ] && continue
  [ ! -e "$entry" ] && [ ! -L "$entry" ] && continue
  if [ -L "$entry" ]; then
    if [ -d "$entry/" ]; then
      kind=LD; size=0
    elif [ -f "$entry" ]; then
      kind=LF
      size=$(wc -c < "$entry" 2>/dev/null | tr -d ' ' || echo 0)
    else
      kind=O; size=0
    fi
  elif [ -d "$entry" ]; then
    kind=D; size=0
  elif [ -f "$entry" ]; then
    kind=F
    size=$(wc -c < "$entry" 2>/dev/null | tr -d ' ' || echo 0)
  else
    kind=O; size=0
  fi
  printf '%s\t%s\t%s\n' "$kind" "$size" "$entry"
done
`
const sizeScript = `target=$1
if [ ! -f "$target" ]; then echo __OOPS_NOT_FILE__ >&2; exit 1; fi
wc -c < "$target" 2>/dev/null | tr -d ' '
`
const catScript = `target=$1
if [ ! -f "$target" ]; then echo __OOPS_NOT_FILE__ >&2; exit 1; fi
cat -- "$target"
`
const deleteScript = `target=$1
if [ -z "$target" ] || [ "$target" = "/" ]; then echo __OOPS_REFUSED__ >&2; exit 1; fi
if [ ! -e "$target" ] && [ ! -L "$target" ]; then echo __OOPS_NOT_FOUND__ >&2; exit 1; fi
rm -rf -- "$target" 2>&1 || { echo __OOPS_DELETE_FAILED__ >&2; exit 1; }
`
const mkdirScript = `target=$1
if [ -z "$target" ] || [ "$target" = "/" ]; then echo __OOPS_REFUSED__ >&2; exit 1; fi
if [ -e "$target" ] || [ -L "$target" ]; then echo __OOPS_TARGET_EXISTS__ >&2; exit 1; fi
mkdir -p -- "$target" || { echo __OOPS_MKDIR_FAILED__ >&2; exit 1; }
`
const renameScript = `from=$1
to=$2
if [ -z "$from" ] || [ -z "$to" ] || [ "$from" = "/" ] || [ "$to" = "/" ]; then echo __OOPS_REFUSED__ >&2; exit 1; fi
if [ ! -e "$from" ] && [ ! -L "$from" ]; then echo __OOPS_NOT_FOUND__ >&2; exit 1; fi
if [ -e "$to" ] || [ -L "$to" ]; then echo __OOPS_TARGET_EXISTS__ >&2; exit 1; fi
mv -- "$from" "$to" 2>&1 || { echo __OOPS_RENAME_FAILED__ >&2; exit 1; }
`

type limitedBuffer struct {
	buf      bytes.Buffer
	limit    int
	overflow bool
}

func (b *limitedBuffer) String() string { return b.buf.String() }

func (b *limitedBuffer) Write(data []byte) (int, error) {
	n := len(data)
	if remaining := b.limit - b.buf.Len(); n > remaining {
		b.overflow = true
		data = data[:remaining]
	}
	b.buf.Write(data)
	return n, nil
}

func validatePath(p string) error {
	if strings.TrimSpace(p) == "" {
		return apperr.New("Path is required")
	}
	if strings.ContainsAny(p, "\x00\n") {
		return apperr.New("Invalid path")
	}
	return nil
}

func (g *Gateway) fileExec(ctx context.Context, env *domain.Environment, ns, pod, container, script string, stdin io.Reader, stdout io.Writer, paths ...string) error {
	for _, p := range paths {
		if e := validatePath(p); e != nil {
			return e
		}
	}
	timeout := 15 * time.Second
	action := "Operation"
	switch script {
	case listScript:
		action = "Listing directory"
	case sizeScript:
		action = "Get file size"
	case catScript:
		timeout = 120 * time.Second
		action = "Download"
	case uploadScript:
		timeout = 600 * time.Second
		action = "Upload"
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	c, e := g.direct(env)
	if e != nil {
		return e
	}
	defer c.Close()
	stderr := &limitedBuffer{limit: 1 << 16}
	command := append([]string{"sh", "-c", script, "sh"}, paths...)
	e = execPod(ctx, c, ns, pod, container, command, remotecommand.StreamOptions{Stdin: stdin, Stdout: stdout, Stderr: stderr})
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return apperr.New(action + " timed out")
	}
	msg := stderr.String()
	switch {
	case strings.Contains(msg, "__OOPS_NOT_FILE__"):
		if script == catScript {
			return apperr.New("File not found")
		}
		return apperr.New("Not a file")
	case strings.Contains(msg, "__OOPS_NOT_FOUND__"):
		if script == renameScript {
			return apperr.New("Source path not found")
		}
		return apperr.New("Path not found")
	case strings.Contains(msg, "__OOPS_TARGET_EXISTS__"):
		if script == renameScript {
			return apperr.New("Target path already exists")
		}
		return apperr.New("Path already exists")
	case strings.Contains(msg, "__OOPS_DELETE_FAILED__"):
		return apperr.New("Delete failed")
	case strings.Contains(msg, "__OOPS_RENAME_FAILED__"):
		return apperr.New("Rename failed")
	case strings.Contains(msg, "__OOPS_MKDIR_FAILED__"):
		detail := strings.TrimSpace(strings.ReplaceAll(msg, "__OOPS_MKDIR_FAILED__", ""))
		if detail != "" {
			return apperr.New("Create directory failed: " + detail)
		}
		return apperr.New("Create directory failed")
	}
	if e != nil {
		return apperr.Wrap(action+" failed", e)
	}
	return nil
}

func (g *Gateway) ListDirectory(ctx context.Context, env *domain.Environment, ns, pod, container, p string) ([]domain.PodFileEntry, error) {
	if strings.TrimSpace(p) == "" {
		p = "/"
	}
	buf := &limitedBuffer{limit: 1 << 20}
	if e := g.fileExec(ctx, env, ns, pod, container, listScript, nil, buf, p); e != nil {
		return nil, e
	}
	if buf.overflow {
		return nil, apperr.New("Directory listing too large")
	}
	return parseDirectory(p, buf.String())
}

func parseDirectory(base, output string) ([]domain.PodFileEntry, error) {
	kinds := map[string]domain.PodFileType{
		"D":  domain.PodFileTypeDirectory,
		"F":  domain.PodFileTypeFile,
		"LD": domain.PodFileTypeSymlinkDirectory,
		"LF": domain.PodFileTypeSymlinkFile,
	}
	entries := []domain.PodFileEntry{}
	for line := range strings.SplitSeq(output, "\n") {
		switch line {
		case "__OOPS_NOT_FOUND__":
			return nil, apperr.New("Path not found")
		case "__OOPS_NOT_DIR__":
			return nil, apperr.New("Not a directory")
		case "__OOPS_DENIED__":
			return nil, apperr.New("Permission denied")
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		entry := domain.PodFileEntry{
			Name: parts[2],
			Path: strings.TrimSuffix(base, "/") + "/" + parts[2],
			Type: cmp.Or(kinds[parts[0]], domain.PodFileTypeOther),
		}
		if n, e := strconv.ParseInt(parts[1], 10, 64); e == nil {
			entry.Size = &n
		}
		entries = append(entries, entry)
	}
	dir := func(p domain.PodFileEntry) bool {
		return p.Type == domain.PodFileTypeDirectory || p.Type == domain.PodFileTypeSymlinkDirectory
	}
	slices.SortStableFunc(entries, func(a, b domain.PodFileEntry) int {
		if dir(a) != dir(b) {
			if dir(a) {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return entries, nil
}

func (g *Gateway) GetFileSize(ctx context.Context, env *domain.Environment, ns, pod, container, p string) (int64, error) {
	var out bytes.Buffer
	if e := g.fileExec(ctx, env, ns, pod, container, sizeScript, nil, &out, p); e != nil {
		return 0, e
	}
	n, e := strconv.ParseInt(strings.TrimSpace(out.String()), 10, 64)
	if e != nil {
		return 0, apperr.New("Failed to parse file size")
	}
	return n, nil
}

func (g *Gateway) StreamFile(ctx context.Context, env *domain.Environment, ns, pod, container, p string, out io.Writer) error {
	return g.fileExec(ctx, env, ns, pod, container, catScript, nil, out, p)
}

const uploadScript = `mkdir -p "$(dirname "$1")" && cat > "$1"`

func (g *Gateway) UploadFile(ctx context.Context, env *domain.Environment, ns, pod, container, p string, input io.Reader) error {
	if e := validatePath(p); e != nil {
		return e
	}
	if path.Clean(p) == "/" {
		return apperr.New("Refusing to upload to root path")
	}
	if limit := g.Config.PodFilesystem.MaxUploadSizeBytes; limit > 0 {
		input = io.LimitReader(input, limit+1)
	}
	data, e := io.ReadAll(input)
	if e != nil {
		return apperr.Wrap("Upload failed", e)
	}
	if limit := g.Config.PodFilesystem.MaxUploadSizeBytes; limit > 0 && int64(len(data)) > limit {
		return apperr.New("File too large")
	}
	for i := range 3 {
		if i > 0 {
			if err := waitFor(ctx, time.Duration(i)*500*time.Millisecond); err != nil {
				return err
			}
		}
		e = g.fileExec(ctx, env, ns, pod, container, uploadScript, bytes.NewReader(data), io.Discard, p)
		if e == nil {
			return nil
		}
	}
	return e
}

func (g *Gateway) DeletePath(ctx context.Context, env *domain.Environment, ns, pod, container, p string) error {
	if path.Clean(p) == "/" {
		return apperr.New("Refusing to delete root path")
	}
	return g.fileExec(ctx, env, ns, pod, container, deleteScript, nil, io.Discard, p)
}

func (g *Gateway) CreateDirectory(ctx context.Context, env *domain.Environment, ns, pod, container, p string) error {
	if path.Clean(p) == "/" {
		return apperr.New("Refusing to create root path")
	}
	return g.fileExec(ctx, env, ns, pod, container, mkdirScript, nil, io.Discard, p)
}

func (g *Gateway) RenamePath(ctx context.Context, env *domain.Environment, ns, pod, container, from, to string) error {
	if path.Clean(from) == "/" || path.Clean(to) == "/" {
		return apperr.New("Refusing to rename root path")
	}
	return g.fileExec(ctx, env, ns, pod, container, renameScript, nil, io.Discard, from, to)
}
