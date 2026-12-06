package store

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Stream struct {
	entries []StreamEntry
	lastID  StreamID
}

type StreamEntry struct {
	id     StreamID
	fields []string
}

type StreamID struct {
	ms  int64
	seq int64
}

type XAddID struct {
	id      StreamID
	autoSeq bool // "ms-*"
	autoAll bool // "*"
}

type streamResult struct {
	key     string
	entries []StreamEntry
}

func parseRangeID(s string, isEnd bool) (StreamID, error) {
	switch s {
	case "-":
		return StreamID{0, 0}, nil
	case "+":
		return StreamID{math.MaxInt64, math.MaxInt64}, nil
	}

	msStr, seqStr, found := strings.Cut(s, "-")

	ms, err := strconv.ParseInt(msStr, 10, 64)

	if err != nil {
		return StreamID{}, errors.New("ERR Invalid stream ID specified as stream command argument")
	}

	if !found {
		if isEnd {
			return StreamID{ms, math.MaxInt64}, nil
		}
		return StreamID{ms, 0}, nil
	}

	seq, err := strconv.ParseInt(seqStr, 10, 64)

	if err != nil {
		return StreamID{}, errors.New("ERR Invalid stream ID specified as stream command argument")
	}

	return StreamID{ms, seq}, nil
}

func parseXAddID(s string) (XAddID, error) {
	if s == "*" {
		return XAddID{autoAll: true}, nil
	}

	msStr, seqStr, found := strings.Cut(s, "-")

	if !found {
		return XAddID{}, errors.New("ERR Invalid stream ID specified as stream command argument")
	}

	ms, err := strconv.ParseInt(msStr, 10, 64)

	if err != nil {
		return XAddID{}, errors.New("ERR Invalid stream ID specified as stream command argument")
	}

	if seqStr == "*" {
		return XAddID{id: StreamID{ms: ms}, autoSeq: true}, nil
	}

	seq, err := strconv.ParseInt(seqStr, 10, 64)

	if err != nil {
		return XAddID{}, errors.New("ERR Invalid stream ID specified as stream command argument")
	}

	return XAddID{id: StreamID{ms, seq}}, nil
}

func (a StreamID) compare(b StreamID) int {
	if a.ms != b.ms {
		if a.ms < b.ms {
			return -1
		}
		return 1
	}

	if a.seq != b.seq {
		if a.seq < b.seq {
			return -1
		}
		return 1
	}

	return 0
}

func (a StreamID) string() string {
	return fmt.Sprintf("%d-%d", a.ms, a.seq)
}

func respEncodeStreamEntries(entries []StreamEntry) []byte {
	var sb strings.Builder

	fmt.Fprintf(&sb, "*%d\r\n", len(entries))

	for _, en := range entries {
		sb.WriteString("*2\r\n")
		id := en.id.string()
		fmt.Fprintf(&sb, "$%d\r\n%s\r\n", len(id), id)
		fmt.Fprintf(&sb, "*%d\r\n", len(en.fields))
		for _, f := range en.fields {
			fmt.Fprintf(&sb, "$%d\r\n%s\r\n", len(f), f)
		}
	}
	return []byte(sb.String())
}

func respEncodeXRead(res []streamResult) []byte {
	var sb strings.Builder
	fmt.Fprintf(&sb, "*%d\r\n", len(res))
	for _, r := range res {
		sb.WriteString("*2\r\n")
		fmt.Fprintf(&sb, "$%d\r\n%s\r\n", len(r.key), r.key)
		sb.Write(respEncodeStreamEntries(r.entries))
	}
	return []byte(sb.String())
}

func (s *Store) XAdd(key, reqID string, fields []string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	req, err := parseXAddID(reqID)

	if err != nil {
		return "", err
	}

	e, ok := s.data[key]
	if !ok {
		e = entry{value: &Stream{}}
	}

	stream, isStream := e.value.(*Stream)

	if !isStream {
		return "", errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	if req.autoAll {
		now := time.Now().UnixMilli()
		if len(stream.entries) > 0 && now <= stream.lastID.ms {
			req.id = StreamID{ms: stream.lastID.ms, seq: stream.lastID.seq + 1}
		} else {
			req.id = StreamID{ms: now, seq: 0}
		}
	} else if req.autoSeq {
		switch {
		case req.id.ms == stream.lastID.ms && len(stream.entries) > 0:
			req.id.seq = stream.lastID.seq + 1
		case req.id.ms == 0:
			req.id.seq = 1
		default:
			req.id.seq = 0
		}
	}

	id := req.id

	if id.ms == 0 && id.seq == 0 {
		return "", errors.New("ERR The ID specified in XADD must be greater than 0-0")
	}

	if id.compare(stream.lastID) <= 0 {
		return "", errors.New("ERR The ID specified in XADD is equal or smaller than the target stream top item")
	}

	stream.entries = append(stream.entries, StreamEntry{
		id:     id,
		fields: slices.Clone(fields),
	})
	stream.lastID = id

	s.data[key] = e

	return id.string(), nil
}

func (s *Store) XRange(key, start, end string) ([]byte, error) {

	startStream, err := parseRangeID(start, false)

	if err != nil {
		return nil, err
	}

	endStream, err := parseRangeID(end, true)

	if err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	e, ok := s.data[key]
	out := []StreamEntry{}

	if !ok {
		return respEncodeStreamEntries(out), nil
	}

	stream, isStream := e.value.(*Stream)

	if !isStream {
		return nil, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

	for _, en := range stream.entries {
		if en.id.compare(startStream) >= 0 && en.id.compare(endStream) <= 0 {
			out = append(out, en)
		}
	}

	return respEncodeStreamEntries(out), nil
}

func (s *Store) XRead(keys, starts []string) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []streamResult

	for i, key := range keys {
		start := starts[i]

		if start == "-" || start == "+" {
			return nil, errors.New("ERR Invalid stream ID specified as stream command argument")
		}

		startStream, err := parseRangeID(start, false)

		if err != nil {
			return nil, err
		}

		e, ok := s.data[key]
		if !ok {
			continue
		}

		stream, isStream := e.value.(*Stream)

		if !isStream {
			return nil, errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
		}

		var entries []StreamEntry
		for _, en := range stream.entries {
			if en.id.compare(startStream) > 0 {
				entries = append(entries, en)
			}
		}

		if len(entries) > 0 {
			out = append(out, streamResult{key, entries})
		}
	}
	return respEncodeXRead(out), nil
}
