package store

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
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

func ParseStreamID(s string) (StreamID, error) {
	msStr, seqStr, found := strings.Cut(s, "-")

	if !found {
		return StreamID{}, errors.New("ERR Invalid stream ID specified as stream command argument")

	}

	ms, err1 := strconv.ParseInt(msStr, 10, 64)
	seq, err2 := strconv.ParseInt(seqStr, 10, 64)

	if err1 != nil || err2 != nil {
		return StreamID{}, errors.New("ERR Invalid stream ID specified as stream command argument")
	}

	return StreamID{ms, seq}, nil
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

func (s *Store) XAdd(key string, id StreamID, fields []string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.data[key]
	if !ok {
		e = entry{value: &Stream{}}
	}

	stream, isStream := e.value.(*Stream)

	if !isStream {
		return "", errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
	}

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
