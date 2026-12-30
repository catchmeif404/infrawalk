package live

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"time"
)

// maxLine bounds one input line; a longer one is skipped and counted.
const maxLine = 16 << 10

// pollEvery is how often a followed file is checked for new lines.
const pollEvery = 500 * time.Millisecond

// lines splits a stream into lines without ever holding more than maxLine.
type lines struct {
	store *Store
	buf   []byte
	long  bool
}

// read consumes r until EOF and keeps an unfinished last line for later.
func (p *lines) read(r *bufio.Reader) error {
	for {
		part, err := r.ReadSlice('\n')
		if !p.long {
			p.buf = append(p.buf, part...)
			if len(p.buf) > maxLine {
				p.long, p.buf = true, nil
			}
		}
		if err == nil {
			p.flush()
			continue
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
}

func (p *lines) flush() {
	if p.long {
		p.store.reject()
	} else {
		p.store.Line(p.buf)
	}
	p.long, p.buf = false, p.buf[:0]
}

// Read adds every line of r until it ends, for example standard input.
func (s *Store) Read(r io.Reader) error {
	p := lines{store: s}
	err := p.read(bufio.NewReader(r))
	if len(p.buf) > 0 || p.long {
		p.flush()
	}
	s.end()
	return err
}

// Follow reads path and then the lines appended to it until ctx ends. A file
// that was truncated or replaced (log rotation) is read again from the start.
func (s *Store) Follow(ctx context.Context, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { f.Close() }()
	defer s.end()
	p, r := lines{store: s}, bufio.NewReader(f)
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	for {
		if err := p.read(r); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
		at, err := f.Seek(0, io.SeekCurrent)
		if err != nil {
			return err
		}
		open, err := f.Stat()
		if err != nil {
			return err
		}
		// Between a rotation's rename and create there is no file: keep the old one.
		current, err := os.Stat(path)
		if err != nil {
			continue
		}
		if os.SameFile(open, current) && current.Size() >= at {
			continue
		}
		next, err := os.Open(path)
		if err != nil {
			continue
		}
		// Lines written just before the rename.
		if !os.SameFile(open, current) {
			if err := p.read(r); err != nil {
				next.Close()
				return err
			}
		}
		f.Close()
		f, p, r = next, lines{store: s}, bufio.NewReader(next)
	}
}
