package gocache

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
)

const buildIDSeparator = "/"

func findAndHash(r io.Reader, id string) (matches []int64, hash [hashSize]byte, err error) {
	const bufSize = 31 * 1024
	if len(id) == 0 || len(id) > bufSize {
		return nil, hash, fmt.Errorf("gocache: build id of length %d", len(id))
	}
	zeros := make([]byte, len(id))
	idBytes := []byte(id)
	tiny := (len(id) + 127) &^ 127
	buf := make([]byte, tiny+bufSize)
	h := sha256.New()
	start := tiny
	for offset := int64(0); ; {
		n, err := io.ReadFull(r, buf[tiny:])
		if err != io.ErrUnexpectedEOF && err != io.EOF && err != nil {
			return nil, hash, err
		}
		for {
			i := bytes.Index(buf[start:tiny+n], idBytes)
			if i < 0 {
				break
			}
			matches = append(matches, offset+int64(start+i-tiny))
			h.Write(buf[start : start+i])
			h.Write(zeros)
			start += i + len(id)
		}
		if n < bufSize {
			h.Write(buf[start : tiny+n])
			break
		}
		if start < len(buf)-tiny {
			h.Write(buf[start : len(buf)-tiny])
			start = len(buf) - tiny
		}
		copy(buf[0:], buf[bufSize:])
		start -= bufSize
		offset += int64(bufSize)
	}
	h.Sum(hash[:0])
	return matches, hash, nil
}

func rewriteBuildID(w io.WriterAt, pos []int64, id string) error {
	b := []byte(id)
	for _, p := range pos {
		if _, err := w.WriteAt(b, p); err != nil {
			return err
		}
	}
	return nil
}

var errNoBuildID = errors.New("no build id")

func readBuildID(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data := make([]byte, 1024)
	n, err := io.ReadFull(f, data)
	if err != nil && n == 0 {
		return "", err
	}
	data = data[:n]
	for i := 0; ; i++ {
		j := bytes.IndexByte(data, '\n')
		if j < 0 {
			return "", errNoBuildID
		}
		line := data[:j]
		data = data[j+1:]
		switch i {
		case 0:
			if !bytes.Equal(line, []byte("!<arch>")) {
				return "", errNoBuildID
			}
		case 1:
			if !bytes.HasPrefix(line, []byte("__.PKGDEF")) {
				return "", errNoBuildID
			}
		case 2:
			if !bytes.HasPrefix(line, []byte("go object ")) {
				return "", errNoBuildID
			}
		case 3:
			if !bytes.HasPrefix(line, []byte("build id ")) {
				return "", errNoBuildID
			}
			return strconv.Unquote(string(line[len("build id "):]))
		}
	}
}

func contentID(buildID string) string {
	for i := len(buildID) - 1; i >= 0; i-- {
		if buildID[i] == buildIDSeparator[0] {
			return buildID[i+1:]
		}
	}
	return buildID
}
