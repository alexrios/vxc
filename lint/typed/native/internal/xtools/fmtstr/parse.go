// Code generated from golang.org/x/tools@v0.52.0/internal/fmtstr/parse.go; DO NOT EDIT.

// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fmtstr

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Operation struct {
	Text  string
	Verb  Verb
	Range Range
	Flags string
	Width Size
	Prec  Size
}

type Size struct {
	Fixed   int
	Dynamic int

	Index int
	Range Range
}

type Verb struct {
	Verb     rune
	Range    Range
	Index    int
	ArgIndex int
}

type Range struct {
	Start, End int
}

func Parse(format string, idx int) ([]*Operation, error) {
	if !strings.Contains(format, "%") {
		return nil, fmt.Errorf("call has arguments but no formatting directives")
	}

	firstArg := idx + 1
	argNum := firstArg
	var operations []*Operation
	for i, w := 0, 0; i < len(format); i += w {
		w = 1
		if format[i] != '%' {
			continue
		}
		state, err := parseOperation(format[i:], firstArg, argNum)
		if err != nil {
			return nil, err
		}

		state.operation.addOffset(i)
		operations = append(operations, state.operation)

		w = len(state.operation.Text)
		if state.operation.Verb.Verb != '%' {
			argNum = state.argNum + 1
		}
	}
	return operations, nil
}

type state struct {
	operation    *Operation
	firstArg     int
	argNum       int
	hasIndex     bool
	index        int
	indexPos     int
	indexPending bool
	nbytes       int
}

func parseOperation(format string, firstArg, argNum int) (*state, error) {
	state := &state{
		operation: &Operation{
			Text: format,
			Width: Size{
				Fixed:   -1,
				Dynamic: -1,
				Index:   -1,
			},
			Prec: Size{
				Fixed:   -1,
				Dynamic: -1,
				Index:   -1,
			},
		},
		firstArg:     firstArg,
		argNum:       argNum,
		hasIndex:     false,
		index:        0,
		indexPos:     0,
		indexPending: false,
		nbytes:       len("%"),
	}
	state.parseFlags()
	if err := state.parseIndex(); err != nil {
		return nil, err
	}
	state.parseSize(Width)
	if err := state.parsePrecision(); err != nil {
		return nil, err
	}
	if !state.indexPending {
		if err := state.parseIndex(); err != nil {
			return nil, err
		}
	}
	if state.nbytes == len(state.operation.Text) {
		return nil, fmt.Errorf("format %s is missing verb at end of string", state.operation.Text)
	}
	verb, w := utf8.DecodeRuneInString(state.operation.Text[state.nbytes:])

	if state.indexPending {
		state.operation.Verb = Verb{
			Verb: verb,
			Range: Range{
				Start: state.indexPos,
				End:   state.nbytes + w,
			},
			Index:    state.index,
			ArgIndex: state.argNum,
		}
	} else {
		state.operation.Verb = Verb{
			Verb: verb,
			Range: Range{
				Start: state.nbytes,
				End:   state.nbytes + w,
			},
			Index:    -1,
			ArgIndex: state.argNum,
		}
	}

	state.nbytes += w
	state.operation.Text = state.operation.Text[:state.nbytes]
	return state, nil
}

func (s *Operation) addOffset(parsedLen int) {
	s.Verb.Range.Start += parsedLen
	s.Verb.Range.End += parsedLen

	s.Range.Start = parsedLen
	s.Range.End = s.Verb.Range.End

	if s.Prec.Fixed != -1 || s.Prec.Dynamic != -1 {
		s.Prec.Range.Start += parsedLen
		s.Prec.Range.End += parsedLen
	}
	if s.Width.Fixed != -1 || s.Width.Dynamic != -1 {
		s.Width.Range.Start += parsedLen
		s.Width.Range.End += parsedLen
	}
}

func (s *state) parseFlags() {
	s.operation.Flags = prefixOf(s.operation.Text[s.nbytes:], "#0+- ")
	s.nbytes += len(s.operation.Flags)
}

func prefixOf(s, set string) string {
	rest := strings.TrimLeft(s, set)
	return s[:len(s)-len(rest)]
}

func (s *state) parseIndex() error {
	if s.nbytes == len(s.operation.Text) || s.operation.Text[s.nbytes] != '[' {
		return nil
	}
	s.nbytes++
	start := s.nbytes
	if num, ok := s.scanNum(); ok {
		s.index = num
		s.indexPos = start - 1
	}

	ok := true
	if s.nbytes == len(s.operation.Text) || s.nbytes == start || s.operation.Text[s.nbytes] != ']' {
		ok = false
		s.nbytes = strings.Index(s.operation.Text[start:], "]")
		if s.nbytes < 0 {
			return fmt.Errorf("format %s is missing closing ]", s.operation.Text)
		}
		s.nbytes = s.nbytes + start
	}
	arg32, err := strconv.ParseInt(s.operation.Text[start:s.nbytes], 10, 32)
	if err != nil || !ok || arg32 <= 0 {
		return fmt.Errorf("format has invalid argument index [%s]", s.operation.Text[start:s.nbytes])
	}

	s.nbytes++
	arg := int(arg32)
	arg += s.firstArg - 1
	s.argNum = arg
	s.hasIndex = true
	s.indexPending = true
	return nil
}

func (s *state) scanNum() (int, bool) {
	start := s.nbytes
	for ; s.nbytes < len(s.operation.Text); s.nbytes++ {
		c := s.operation.Text[s.nbytes]
		if c < '0' || '9' < c {
			if start < s.nbytes {
				num, _ := strconv.ParseInt(s.operation.Text[start:s.nbytes], 10, 32)
				return int(num), true
			} else {
				return 0, false
			}
		}
	}
	return 0, false
}

type sizeType int

const (
	Width sizeType = iota
	Precision
)

func (s *state) parseSize(kind sizeType) {
	if s.nbytes < len(s.operation.Text) && s.operation.Text[s.nbytes] == '*' {
		s.nbytes++
		if s.indexPending {
			s.indexPending = false
			size := Size{
				Fixed:   -1,
				Dynamic: s.argNum,
				Index:   s.index,
				Range: Range{
					Start: s.indexPos,
					End:   s.nbytes,
				},
			}
			switch kind {
			case Width:
				s.operation.Width = size
			case Precision:
				size.Range.Start -= len(".")
				s.operation.Prec = size
			default:
				panic(kind)
			}
		} else {
			size := Size{
				Dynamic: s.argNum,
				Index:   -1,
				Fixed:   -1,
				Range: Range{
					Start: s.nbytes - 1,
					End:   s.nbytes,
				},
			}
			switch kind {
			case Width:
				s.operation.Width = size
			case Precision:
				size.Range.Start -= 1
				s.operation.Prec = size
			default:
				panic(kind)
			}
		}
		s.argNum++
	} else {
		start := s.nbytes
		if num, ok := s.scanNum(); ok {
			size := Size{
				Fixed:   num,
				Index:   -1,
				Dynamic: -1,
				Range: Range{
					Start: start,
					End:   s.nbytes,
				},
			}
			switch kind {
			case Width:
				s.operation.Width = size
			case Precision:
				size.Range.Start -= 1
				s.operation.Prec = size
			default:
				panic(kind)
			}
		}
	}
}

func (s *state) parsePrecision() error {
	if s.nbytes < len(s.operation.Text) && s.operation.Text[s.nbytes] == '.' {
		s.nbytes++
		if err := s.parseIndex(); err != nil {
			return err
		}
		s.parseSize(Precision)
	}
	return nil
}
