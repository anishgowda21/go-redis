package main

import (
	"io"
	"strconv"
	"strings"
	"time"
)

func handleEcho(args []string, w io.Writer) error {
	if len(args) < 2 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'echo' command"))
	}
	return reply(w, respBulkString(args[1]))
}

func handleSet(args []string, w io.Writer) error {
	if len(args) < 3 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'set' command"))
	}

	var ttl time.Duration
	for i := 3; i+1 < len(args); i += 2 {
		if i+1 >= len(args) {
			return reply(w, respErrorString("ERR syntax error"))
		}
		n, err := strconv.Atoi(args[i+1])
		if err != nil || n <= 0 {
			return reply(w, respErrorString("-ERR value is not an integer or out of range"))
		}
		switch strings.ToUpper(args[i]) {
		case "PX":
			ttl = time.Duration(n) * time.Millisecond
		case "EX":
			ttl = time.Duration(n) * time.Second
		default:
			return reply(w, respErrorString("-ERR value is not an integer or out of range"))
		}
	}

	rStore.Set(args[1], args[2], ttl)
	return reply(w, respSimpleString("OK"))
}

func handleGet(args []string, w io.Writer) error {
	if len(args) < 2 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'get' command"))
	}

	key := args[1]

	val, found, err := rStore.Get(key)
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}
	if !found {
		return reply(w, respNullBulkString)
	}

	return reply(w, respBulkString(val))
}

func handleRpush(args []string, w io.Writer) error {
	if len(args) < 3 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'rpush' command"))
	}

	n, err := rStore.Append(args[1], args[2:])
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	return reply(w, respInt(n))
}

func handleLpush(args []string, w io.Writer) error {
	if len(args) < 3 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'lpush' command"))
	}

	n, err := rStore.Prepend(args[1], args[2:])
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	return reply(w, respInt(n))
}

func handleLrange(args []string, w io.Writer) error {
	if len(args) < 4 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'lrange' command"))
	}

	start, err := strconv.Atoi(args[2])
	if err != nil {
		return reply(w, respErrorString("ERR value is not an integer or out of range"))
	}
	end, err := strconv.Atoi(args[3])
	if err != nil {
		return reply(w, respErrorString("ERR value is not an integer or out of range"))
	}

	list := rStore.GetList(args[1], start, end)

	return reply(w, respArray(list))
}

func handleLlen(args []string, w io.Writer) error {
	if len(args) < 2 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'llen' command"))
	}

	n, err := rStore.ListLen(args[1])
	if err != nil {
		return reply(w, respErrorString("ERR value is not an integer or out of range"))
	}

	return reply(w, respInt(n))
}

func handleLpop(args []string, w io.Writer) error {
	if len(args) < 2 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'lpop' command"))
	}

	popCount := 1

	if len(args) == 3 {
		n, err := strconv.Atoi(args[2])
		if err != nil {
			return reply(w, respErrorString("ERR value is not an integer or out of range"))
		}
		if n < 0 {
			return reply(w, respErrorString("ERR value is out of range, must be positive"))
		}

		popCount = n
	}

	s, ok, err := rStore.ListPop(args[1], popCount)
	if err != nil {
		return reply(w, respErrorString("ERR value is not an integer or out of range"))
	}

	if !ok {
		return reply(w, respNullBulkString)
	}

	if len(s) > 1 {
		return reply(w, respArray(s))
	}

	return reply(w, respBulkString(s[0]))
}

func handleBlpop(args []string, w io.Writer) error {
	if len(args) < 3 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'blpop' command"))
	}

	timerVal, err := strconv.ParseFloat(args[2], 64)
	if err != nil || timerVal < 0 {
		return reply(w, respErrorString("ERR value is not an float or out of range"))
	}

	timer := time.Duration(timerVal * float64(time.Second))

	s, ok := rStore.BPop(args[1], timer)

	if !ok {
		return reply(w, respNullArray)
	}

	return reply(w, respArray([]string{args[1], s}))
}

func handleType(args []string, w io.Writer) error {
	if len(args) < 2 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'type' command"))
	}

	keyType := rStore.Type(args[1])

	return reply(w, respSimpleString(keyType))
}

func handleXadd(args []string, w io.Writer) error {
	if len(args) < 5 || len(args)%2 == 0 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'xadd' command"))
	}

	key := args[1]
	id := args[2]

	fields := args[3:]

	sId, err := rStore.XAdd(key, id, fields)
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	return reply(w, respBulkString(sId))

}

func handleXrange(args []string, w io.Writer) error {
	if len(args) < 4 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'xrange' command"))
	}

	key := args[1]
	start := args[2]
	end := args[3]

	out, err := rStore.XRange(key, start, end)
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	return reply(w, out)

}

func handleXread(args []string, w io.Writer) error {
	if len(args) < 4 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'xread' command"))
	}

	keysEnd := (len(args) - 2) / 2
	keys := args[2 : keysEnd+2]
	starts := args[keysEnd+2:]

	if len(keys) != len(starts) {
		return reply(w, respErrorString("ERR wrong number of arguments for 'xread' command"))
	}

	out, err := rStore.XRead(keys, starts)
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	return reply(w, out)

}
