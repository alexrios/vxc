package build

import (
	"bytes"
	"io"
	"os"
	"sync"
)

var buildIDs sync.Map

type buildIDEntry struct {
	once sync.Once
	id   string
}

func archiveActionID(archive string) (string, bool) {
	e, _ := buildIDs.LoadOrStore(archive, &buildIDEntry{})
	b := e.(*buildIDEntry)
	b.once.Do(func() { b.id = readActionID(archive) })
	return b.id, b.id != ""
}

func readActionID(archive string) string {
	f, err := openFile(archive, os.O_RDONLY)
	if err != nil {
		return ""
	}
	defer f.Close()
	head := make([]byte, 1024)
	n, err := io.ReadFull(f, head)
	if n == 0 || err != nil && err != io.ErrUnexpectedEOF {
		return ""
	}
	head = head[:n]
	if i := bytes.Index(head, []byte("\n$$B\n")); i >= 0 {
		head = head[:i]
	}
	_, rest, ok := bytes.Cut(head, []byte("\nbuild id \""))
	if !ok {
		return ""
	}
	id, _, ok := bytes.Cut(rest, []byte("\""))
	if !ok {
		return ""
	}
	action, _, ok := bytes.Cut(id, []byte("/"))
	if !ok || len(action) == 0 {
		return ""
	}
	return string(action)
}
