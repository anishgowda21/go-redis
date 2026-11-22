package store

import (
	"errors"
	"fmt"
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

func ParseXAddID(s string) (XAddID, error) {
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

func (a StreamID) Compare(b StreamID) int {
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

func (a StreamID) String() string {
	return fmt.Sprintf("%d-%d", a.ms, a.seq)
}

func (s *Store) XAdd(key, reqID string, fields []string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	req, err := ParseXAddID(reqID)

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

	if id.Compare(stream.lastID) <= 0 {
		return "", errors.New("ERR The ID specified in XADD is equal or smaller than the target stream top item")
	}

	stream.entries = append(stream.entries, StreamEntry{
		id:     id,
		fields: slices.Clone(fields),
	})
	stream.lastID = id

	s.data[key] = e

	return id.String(), nil
}
