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

func parseXReadID(s string) (StreamID, error) {
	if s == "-" || s == "+" {
		return StreamID{}, errors.New("ERR Invalid stream ID specified as stream command argument")
	}
	return parseRangeID(s, false)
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

func RespEncodeStreamEntries(entries []StreamEntry) []byte {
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

func RespEncodeXRead(res []streamResult) []byte {
	var sb strings.Builder
	fmt.Fprintf(&sb, "*%d\r\n", len(res))
	for _, r := range res {
		sb.WriteString("*2\r\n")
		fmt.Fprintf(&sb, "$%d\r\n%s\r\n", len(r.key), r.key)
		sb.Write(RespEncodeStreamEntries(r.entries))
	}
	return []byte(sb.String())
}

func (s *Store) wakeAll(key string) {

	for _, ch := range s.waiters[key] {
		//Select needed to handle buffer full
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	delete(s.waiters, key)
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
	s.wakeAll(key)
	s.touch(key)
	return id.string(), nil
}

func (s *Store) XRange(key, start, end string) ([]StreamEntry, error) {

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
		return out, nil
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

	return out, nil
}

func (s *Store) xreadLocked(keys []string, starts []StreamID) ([]streamResult, error) {
	var out []streamResult

	for i, key := range keys {

		startStream := starts[i]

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
	return out, nil
}

func (s *Store) XRead(keys, starts []string, hasBlock bool, block time.Duration) ([]streamResult, error) {

	s.mu.Lock()
	ids := make([]StreamID, len(keys))
	for i, st := range starts {
		if st == "$" {
			if e, ok := s.data[keys[i]]; ok {
				if stream, ok := e.value.(*Stream); ok {
					ids[i] = stream.lastID
				}
			}
			continue
		}
		id, err := parseXReadID(st)
		if err != nil {
			s.mu.Unlock()
			return nil, err
		}

		ids[i] = id
	}

	var timer <-chan time.Time
	if hasBlock && block > 0 {
		t := time.NewTimer(block)
		defer t.Stop()
		timer = t.C
	}

	for {
		res, err := s.xreadLocked(keys, ids)
		if err != nil || len(res) > 0 || !hasBlock {
			s.mu.Unlock()
			return res, err
		}

		ch := make(chan struct{}, 1)
		for _, k := range keys {
			s.waiters[k] = append(s.waiters[k], ch)
		}
		s.mu.Unlock()

		timedOut := false
		select {
		case <-ch:
		case <-timer:
			timedOut = true
		}

		for _, k := range keys {
			s.removeWaiter(k, ch)
		}

		s.mu.Lock()
		if timedOut {
			res, err := s.xreadLocked(keys, ids)
			s.mu.Unlock()
			return res, err
		}
	}

}
