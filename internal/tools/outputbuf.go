package tools

import (
	"bytes"
	"fmt"
	"sync"
)

// headTailBuffer keeps the beginning and the end of a stream. Compilers and
// test runners put the useful summary at the end, so a head-only buffer loses
// exactly the lines the model needs.
type headTailBuffer struct {
	mu        sync.Mutex
	head      []byte
	tail      []byte
	headLimit int
	tailLimit int
	omitted   int64
	total     int64
	all       bytes.Buffer // used when limit <= 0 (unbounded)
	unbounded bool
}

func newHeadTailBuffer(limit int) *headTailBuffer {
	if limit <= 0 {
		return &headTailBuffer{unbounded: true}
	}
	head := limit / 8
	if head < 1024 {
		head = limit / 2
	}
	if head > limit {
		head = limit
	}
	tail := limit - head
	if tail < 0 {
		tail = 0
	}
	return &headTailBuffer{
		headLimit: head,
		tailLimit: tail,
	}
}

func (b *headTailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	written := len(p)
	b.total += int64(written)

	if b.unbounded {
		_, _ = b.all.Write(p)
		return written, nil
	}

	if len(b.head) < b.headLimit {
		n := b.headLimit - len(b.head)
		if n > len(p) {
			n = len(p)
		}
		b.head = append(b.head, p[:n]...)
		p = p[n:]
	}
	if len(p) == 0 {
		return written, nil
	}

	b.tail = append(b.tail, p...)
	if len(b.tail) > b.tailLimit {
		over := len(b.tail) - b.tailLimit
		b.omitted += int64(over)
		copy(b.tail, b.tail[over:])
		b.tail = b.tail[:b.tailLimit]
	}
	return written, nil
}

func (b *headTailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.unbounded {
		return b.all.String()
	}
	if b.total <= int64(len(b.head)+len(b.tail)) {
		return string(b.head) + string(b.tail)
	}
	return string(b.head) +
		fmt.Sprintf("\n... [%d bytes omitted from the middle] ...\n", b.omitted) +
		string(b.tail)
}

func (b *headTailBuffer) Truncated() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.unbounded {
		return false
	}
	return b.total > int64(len(b.head)+len(b.tail))
}
