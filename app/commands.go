package main

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/codecrafters-io/redis-starter-go/app/internal/store"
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

	return reply(w, store.RespEncodeStreamEntries(out))

}

func handleXread(args []string, w io.Writer) error {
	var block time.Duration
	hasBlock := false
	i := 1

	for ; i < len(args); i++ {
		opt := strings.ToUpper(args[i])
		if opt == "STREAMS" {
			break
		}

		switch opt {
		case "BLOCK":
			if i+1 >= len(args) {
				return reply(w, respErrorString("ERR syntax error"))
			}

			ms, err := strconv.Atoi(args[i+1])
			if err != nil || ms < 0 {
				return reply(w, respErrorString("ERR timeout is not an integer or out of range"))
			}

			block = time.Duration(ms) * time.Millisecond
			hasBlock = true
			i++
		default:
			return reply(w, respErrorString("ERR syntax error"))
		}
	}

	if i >= len(args) {
		return reply(w, respErrorString("ERR syntax error"))
	}
	rest := args[i+1:]

	if len(rest) == 0 || len(rest)%2 != 0 {
		return reply(w, respErrorString("ERR Unbalanced 'xread' list of streams: for each stream key an ID  must be specified."))
	}

	half := len(rest) / 2
	keys, starts := rest[:half], rest[half:]

	out, err := rStore.XRead(keys, starts, hasBlock, block)
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	if len(out) == 0 {
		return reply(w, respNullArray)
	}

	return reply(w, store.RespEncodeXRead(out))

}

func handleIncr(args []string, w io.Writer) error {
	if len(args) < 2 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'incr' command"))
	}

	key := args[1]
	n, err := rStore.Incr(key)
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	return reply(w, respInt(n))
}

func handleInfo(_ []string, w io.Writer) error {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# Replication\r\n")
	fmt.Fprintf(&sb, "role:%s\r\n", config.role)
	if config.role == "master" {
		fmt.Fprintf(&sb, "master_replid:%s\r\n", replID)
		fmt.Fprintf(&sb, "master_repl_offset:0\r\n")
	}

	return reply(w, respBulkString(sb.String()))
}

func handleWait(args []string, w io.Writer) error {
	if len(args) != 3 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'wait' command"))
	}
	need, err1 := strconv.Atoi(args[1])
	ms, err2 := strconv.Atoi(args[2])

	if err1 != nil || err2 != nil {
		return reply(w, respErrorString("ERR value is not an integer or out of range"))
	}

	replicasMu.Lock()
	target := masterOffset

	if target == 0 {
		n := len(replicas)
		replicasMu.Unlock()
		return reply(w, respInt(n))
	}

	getack := respArray([]string{"REPLCONF", "GETACK", "*"})
	for _, r := range replicas {
		r.conn.Write(getack)
	}

	masterOffset += len(getack)
	replicasMu.Unlock()

	count := func() int {
		replicasMu.Lock()
		defer replicasMu.Unlock()
		c := 0
		for _, r := range replicas {
			if r.offset >= target {
				c++
			}
		}
		return c
	}

	var timer <-chan time.Time

	if ms > 0 {
		t := time.NewTimer(time.Duration(ms) * time.Millisecond)
		defer t.Stop()
		timer = t.C
	}

	for {
		if c := count(); c >= need {
			return reply(w, respInt(c))
		}

		select {
		case <-ackSignal:
		case <-timer:
			return reply(w, respInt(count()))
		}
	}
}

func handleConfigGet(k string) string {
	var res string
	switch k {
	case "dir":
		res = config.dir
	case "dbfilename":
		res = config.dbfilename
	case "appendonly":
		res = config.appendOnly
	case "appenddirname":
		res = config.appendDirName
	case "appendfilename":
		res = config.appendFileName
	case "appendfsync":
		res = config.appendFsync
	default:
		res = ""
	}

	return res
}

func handleConfig(args []string, w io.Writer) error {
	if len(args) < 3 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'config' command"))
	}

	switch args[1] {
	case "GET":
		k := args[2]
		res := handleConfigGet(k)
		return reply(w, respArray([]string{k, res}))
	default:
		return reply(w, respErrorString("ERR unknown config command"))
	}

}

func handleKeys(args []string, w io.Writer) error {
	if len(args) < 2 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'keys' command"))
	}

	k := rStore.Keys(args[1])

	return reply(w, respArray(k))
}

func handlePublish(args []string, w io.Writer) error {
	if len(args) != 3 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'publish' command"))
	}

	ch, msg := args[1], args[2]

	subsMu.Lock()
	conns := slices.Clone(subscribers[ch])
	subsMu.Unlock()

	payload := respArray([]string{"message", ch, msg})

	for _, c := range conns {
		c.Write(payload)
	}

	return reply(w, respInt(len(conns)))
}

func handleZadd(args []string, w io.Writer) error {
	if len(args) != 4 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'zadd' command"))
	}
	score, err := strconv.ParseFloat(args[2], 64)
	if err != nil {
		return reply(w, respErrorString("ERR value is not a valid float"))
	}
	n, err := rStore.ZAdd(args[1], score, args[3])
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}
	return reply(w, respInt(n))
}

func handleZrank(args []string, w io.Writer) error {
	if len(args) != 3 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'zrank' command"))
	}
	n, err := rStore.ZRank(args[1], args[2])
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}
	if n == -1 {
		return reply(w, respNullBulkString)
	}
	return reply(w, respInt(n))
}

func handleZrange(args []string, w io.Writer) error {
	if len(args) != 4 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'zrange' command"))
	}

	key := args[1]
	start, err := strconv.Atoi(args[2])
	if err != nil {
		return reply(w, respErrorString("ERR value is not an integer or out of range"))
	}

	end, err := strconv.Atoi(args[3])
	if err != nil {
		return reply(w, respErrorString("ERR value is not an integer or out of range"))
	}

	res, err := rStore.ZRange(key, start, end)

	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	return reply(w, respArray(res))
}

func handleZcard(args []string, w io.Writer) error {
	if len(args) != 2 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'zcard' command"))
	}
	n, err := rStore.ZCard(args[1])
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}
	return reply(w, respInt(n))
}

func handleZscore(args []string, w io.Writer) error {
	if len(args) != 3 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'zscore' command"))
	}

	score, found, err := rStore.ZScore(args[1], args[2])
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	if !found {
		return reply(w, respNullBulkString)
	}

	return reply(w, respBulkString(score))
}

func handleZrem(args []string, w io.Writer) error {
	if len(args) != 3 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'zrem' command"))
	}

	n, err := rStore.ZRem(args[1], args[2])
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}
	return reply(w, respInt(n))
}

func handleSetBit(args []string, w io.Writer) error {
	if len(args) != 4 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'setbit' command"))
	}

	offset, err := strconv.Atoi(args[2])
	if err != nil {
		return reply(w, respErrorString("ERR value is not an integer or out of range"))
	}
	value, err := strconv.Atoi(args[3])
	if err != nil || (value != 0 && value != 1) {
		return reply(w, respErrorString("ERR value is not an integer or out of range"))
	}

	n, err := rStore.SetBit(args[1], offset, value)

	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	return reply(w, respInt(n))
}

func handleGetBit(args []string, w io.Writer) error {
	if len(args) != 3 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'getbit' command"))
	}

	offset, err := strconv.Atoi(args[2])
	if err != nil {
		return reply(w, respErrorString("ERR value is not an integer or out of range"))
	}

	n, err := rStore.GetBit(args[1], offset)

	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	return reply(w, respInt(n))
}

func handleStrLen(args []string, w io.Writer) error {
	if len(args) != 2 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'strlen' command"))
	}

	n, err := rStore.StrLen(args[1])

	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	return reply(w, respInt(n))
}

func handleBitCount(args []string, w io.Writer) error {
	if len(args) < 2 || len(args) > 5 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'bitcount' command"))
	}

	if len(args) == 3 {
		return reply(w, respErrorString("ERR syntax error"))
	}

	start, end, unit := 0, -1, "BYTE"
	var err error

	if len(args) >= 4 {
		if start, err = strconv.Atoi(args[2]); err != nil {
			return reply(w, respErrorString("ERR value is not an integer or out of range"))
		}
		if end, err = strconv.Atoi(args[3]); err != nil {
			return reply(w, respErrorString("ERR value is not an integer or out of range"))
		}
	}

	if len(args) == 5 {
		unit = strings.ToUpper(args[4])
		if unit != "BIT" && unit != "BYTE" {
			return reply(w, respErrorString("ERR syntax error"))
		}
	}

	n, err := rStore.BitCount(args[1], start, end, unit)

	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	return reply(w, respInt(n))
}

func handleBitOp(args []string, w io.Writer) error {
	if len(args) < 4 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'strlen' command"))
	}

	op := strings.ToUpper(args[1])
	switch op {
	case "AND", "OR", "XOR":
	case "NOT":
		if len(args) != 4 {
			return reply(w, respErrorString("ERR BITOP NOT must be called with a single source key."))
		}
	default:
		return reply(w, respErrorString("ERR syntax error"))
	}

	keys := args[3:]
	n, err := rStore.BitOp(op, args[2], keys)

	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	return reply(w, respInt(n))
}

func handleGeoAdd(args []string, w io.Writer) error {
	if len(args) < 5 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'geoadd' command"))
	}

	var long, lat float64
	var err error

	if long, err = strconv.ParseFloat(args[2], 64); err != nil {
		return reply(w, respErrorString("ERR value is not an float or out of range"))
	}
	if lat, err = strconv.ParseFloat(args[3], 64); err != nil {
		return reply(w, respErrorString("ERR value is not an float or out of range"))
	}

	if err = validateGeo(long, lat); err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	hash := geoEncode(long, lat)

	n, err := rStore.ZAdd(args[1], float64(hash), args[4])

	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	return reply(w, respInt(n))
}

func handleGeoPos(args []string, w io.Writer) error {
	if len(args) < 3 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'geopos' command"))
	}

	var out bytes.Buffer
	fmt.Fprintf(&out, "*%d\r\n", len(args)-2)

	for _, m := range args[2:] {
		score, found, err := rStore.ZScoreRaw(args[1], m)
		if err != nil {
			return reply(w, respErrorString(err.Error()))
		}

		if !found {
			out.WriteString("*-1\r\n")
			continue
		}

		coords := geoDecode(uint64(score))

		out.Write(respArray([]string{fmtFloat(coords.Longitude), fmtFloat(coords.Latitude)}))
	}

	return reply(w, out.Bytes())
}

func handleGeoDist(args []string, w io.Writer) error {
	if len(args) < 4 || len(args) > 5 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'geodist' command"))
	}

	s1, found1, err := rStore.ZScoreRaw(args[1], args[2])
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}
	s2, found2, err := rStore.ZScoreRaw(args[1], args[3])
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}
	if !found1 || !found2 {
		return reply(w, respNullBulkString)
	}

	c1 := geoDecode(uint64(s1))
	c2 := geoDecode(uint64(s2))

	dist := geoDist(c1, c2)

	return reply(w, respBulkString(fmtFloat(dist)))
}

func handleGeoSearch(args []string, w io.Writer) error {
	if len(args) != 8 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'geosearch' command"))
	}

	lon, err1 := strconv.ParseFloat(args[3], 64)
	lat, err2 := strconv.ParseFloat(args[4], 64)
	radius, err3 := strconv.ParseFloat(args[6], 64)

	if err1 != nil || err2 != nil || err3 != nil {
		return reply(w, respErrorString("ERR value is not a valid float"))
	}

	if err := validateGeo(lon, lat); err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	snapshot, err := rStore.ZSnapshot(args[1])
	if err != nil {
		return reply(w, respErrorString(err.Error()))
	}

	res := geoSearchRadius(lat, lon, radius, snapshot)

	return reply(w, respArray(res))
}

func handleACL(args []string, w io.Writer) error {
	if len(args) < 2 {
		return reply(w, respErrorString("ERR wrong number of arguments for 'acl|getuser' command"))
	}

	switch strings.ToUpper(args[1]) {
	case "WHOAMI":
		return reply(w, respBulkString("default"))
	case "GETUSER":
		if len(args) != 3 {
			return reply(w, respErrorString("ERR wrong number of arguments for 'acl|getuser' command"))
		}
		return reply(w, getUser(args[2]))
	case "SETUSER":
		if len(args) < 3 {
			return reply(w, respErrorString("ERR wrong number of arguments for 'acl|setuser' command"))
		}
		return reply(w, setUser(args[2:]))

	default:
		return reply(w, respErrorString("ERR unknown subcommand '"+args[1]+"'"))
	}

}
