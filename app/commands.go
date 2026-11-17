package main

import (
	"io"
	"strconv"
	"strings"
	"time"
)

var nullBulk = []byte("$-1\r\n")

func handleEcho(args []string, w io.Writer) error {
	if len(args) < 2 {
		return reply(w, errorString("ERR wrong number of arguments for 'echo' command"))
	}
	return reply(w, bulkString(args[1]))
}

func handleSet(args []string, w io.Writer) error {
	if len(args) < 3 {
		return reply(w, errorString("ERR wrong number of arguments for 'set' command"))
	}

	var ttl time.Duration
	for i := 3; i+1 < len(args); i += 2 {
		if i+1 >= len(args) {
			return reply(w, errorString("ERR syntax error"))
		}
		n, err := strconv.Atoi(args[i+1])
		if err != nil || n <= 0 {
			return reply(w, errorString("-ERR value is not an integer or out of range"))
		}
		switch strings.ToUpper(args[i]) {
		case "PX":
			ttl = time.Duration(n) * time.Millisecond
		case "EX":
			ttl = time.Duration(n) * time.Second
		default:
			return reply(w, errorString("-ERR value is not an integer or out of range"))
		}
	}

	store.Set(args[1], args[2], ttl)
	return reply(w, simpleString("OK"))
}

func handleGet(args []string, w io.Writer) error {
	if len(args) < 2 {
		return reply(w, errorString("ERR wrong number of arguments for 'get' command"))
	}

	key := args[1]

	val, found := store.Get(key)
	if !found {
		return reply(w, nullBulk)
	}

	return reply(w, bulkString(val))
}

func handleRpush(args []string, w io.Writer) error {
	if len(args) < 3 {
		return reply(w, errorString("ERR wrong number of arguments for 'rpush' command"))
	}

	n, err := store.Append(args[1], args[2:])
	if err != nil {
		return reply(w, errorString(err.Error()))
	}

	return reply(w, respInt(n))
}

func handleLpush(args []string, w io.Writer) error {
	if len(args) < 3 {
		return reply(w, errorString("ERR wrong number of arguments for 'lpush' command"))
	}

	n, err := store.Prepend(args[1], args[2:])
	if err != nil {
		return reply(w, errorString(err.Error()))
	}

	return reply(w, respInt(n))
}

func handleLrange(args []string, w io.Writer) error {
	if len(args) < 4 {
		return reply(w, errorString("ERR wrong number of arguments for 'lrange' command"))
	}

	start, err := strconv.Atoi(args[2])
	if err != nil {
		return reply(w, errorString("ERR value is not an integer or out of range"))
	}
	end, err := strconv.Atoi(args[3])
	if err != nil {
		return reply(w, errorString("ERR value is not an integer or out of range"))
	}

	list := store.GetList(args[1], start, end)

	return reply(w, respEncodeArray(list))
}
