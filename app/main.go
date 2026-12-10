package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/codecrafters-io/redis-starter-go/app/internal/store"
)

var rStore = store.NewStore()

type connState struct {
	inMulti    bool
	queue      [][]string
	watched    map[string]uint64
	conn       net.Conn
	masterConn net.Conn
	offset     int
	subs       map[string]struct{}
	user       string
}

type serverConfig struct {
	role           string
	masterHost     string
	masterPort     string
	port           string
	dir            string
	appendOnly     string
	appendDirName  string
	appendFileName string
	appendFsync    string
	dbfilename     string
}

const replID = "1f3859b6a510d0bb9f8532ffb5f3ef95739a1afb"
const emptyRDBHex = "524544495330303131fa0972656469732d76657205372e322e30fa0a72656469732d62697473c040fa056374696d65c26d08bc65fa08757365642d6d656dc2b0c41000fa08616f662d62617365c000fff06e3bfec0ff5aa2"

var config = serverConfig{role: "master", port: "6379"}

type replica struct {
	conn   net.Conn
	offset int
}

var (
	replicasMu   sync.Mutex
	replicas     []*replica
	masterOffset int
	ackSignal    = make(chan struct{}, 1)
)

var (
	subsMu      sync.Mutex
	subscribers = map[string][]net.Conn{}
)

func propagate(args []string) {
	data := respArray(args)
	replicasMu.Lock()
	defer replicasMu.Unlock()
	if len(replicas) == 0 {
		return
	}
	masterOffset += len(data)
	for _, r := range replicas {
		r.conn.Write(data)
	}
}

func removeFromChannel(ch string, conn net.Conn) {
	subsMu.Lock()
	defer subsMu.Unlock()
	list := subscribers[ch]
	for i, c := range list {
		if c == conn {
			subscribers[ch] = append(list[:i], list[i+1:]...)
			break
		}
	}

	if len(subscribers[ch]) == 0 {
		delete(subscribers, ch)
	}
}

var writeCmds = map[string]bool{
	"SET": true, "LPUSH": true, "RPUSH": true, "LPOP": true,
	"BLPOP": true, "XADD": true, "INCR": true, "ZADD": true,
	"ZREM": true, "SETBIT": true, "BITOP": true, "GEOADD": true,
}

func dispatch(args []string, w io.Writer) error {
	cmd := strings.ToUpper(args[0])

	if !writeCmds[cmd] {
		return run(cmd, args, w)
	}

	var buf bytes.Buffer
	err := run(cmd, args, &buf)

	if err == nil && !bytes.HasPrefix(buf.Bytes(), []byte("-")) {
		if err := appendAOF(args); err != nil {
			return err
		}
		if config.role == "master" {
			propagate(args)
		}
	}

	_, werr := w.Write(buf.Bytes())
	if err != nil {
		return err
	}
	return werr
}

func run(cmd string, args []string, w io.Writer) error {
	switch cmd {
	case "ECHO":
		return handleEcho(args, w)
	case "PING":
		return reply(w, respSimpleString("PONG"))
	case "SET":
		return handleSet(args, w)
	case "GET":
		return handleGet(args, w)
	case "LPUSH":
		return handleLpush(args, w)
	case "RPUSH":
		return handleRpush(args, w)
	case "LRANGE":
		return handleLrange(args, w)
	case "LLEN":
		return handleLlen(args, w)
	case "LPOP":
		return handleLpop(args, w)
	case "BLPOP":
		return handleBlpop(args, w)
	case "TYPE":
		return handleType(args, w)
	case "XADD":
		return handleXadd(args, w)
	case "XRANGE":
		return handleXrange(args, w)
	case "XREAD":
		return handleXread(args, w)
	case "INCR":
		return handleIncr(args, w)
	case "INFO":
		return handleInfo(args, w)
	case "REPLCONF":
		return reply(w, []byte("+OK\r\n"))
	case "WAIT":
		return handleWait(args, w)
	case "CONFIG":
		return handleConfig(args, w)
	case "KEYS":
		return handleKeys(args, w)
	case "PUBLISH":
		return handlePublish(args, w)
	case "ZADD":
		return handleZadd(args, w)
	case "ZRANK":
		return handleZrank(args, w)
	case "ZRANGE":
		return handleZrange(args, w)
	case "ZCARD":
		return handleZcard(args, w)
	case "ZSCORE":
		return handleZscore(args, w)
	case "ZREM":
		return handleZrem(args, w)
	case "SETBIT":
		return handleSetBit(args, w)
	case "GETBIT":
		return handleGetBit(args, w)
	case "STRLEN":
		return handleStrLen(args, w)
	case "BITCOUNT":
		return handleBitCount(args, w)
	case "BITOP":
		return handleBitOp(args, w)
	case "GEOADD":
		return handleGeoAdd(args, w)
	case "GEOPOS":
		return handleGeoPos(args, w)
	case "GEODIST":
		return handleGeoDist(args, w)
	case "GEOSEARCH":
		return handleGeoSearch(args, w)
	case "ACL":
		return handleACL(args, w)

	default:
		msg := fmt.Sprintf("ERR unknown command: '%s'", args[0])
		return reply(w, respErrorString(msg))
	}
}

func handleResp(reader *bufio.Reader, w io.Writer, state *connState) error {
	args, err := parseRespArray(reader)
	if err != nil {
		return err
	}

	if len(args) == 0 {
		return nil
	}
	if state.masterConn != nil {
		defer func() { state.offset += len(respArray(args)) }()
	}
	cmd := strings.ToUpper(args[0])

	if state.user == "" && cmd != "AUTH" {
		return reply(w, respErrorString("NOAUTH Authentication required."))
	}

	if len(state.subs) > 0 {
		switch cmd {
		case "SUBSCRIBE", "UNSUBSCRIBE", "PSUBSCRIBE", "PUNSUBSCRIBE", "QUIT", "RESET":
		case "PING":
			return reply(w, respArray([]string{"pong", ""}))
		default:
			return reply(w, respErrorString(fmt.Sprintf(
				"ERR Can't execute '%s': only (P|S)SUBSCRIBE / (P|S)UNSUBSCRIBE / PING / QUIT / RESET are allowed in this context",
				strings.ToLower(args[0]))))
		}
	}

	switch {
	case cmd == "MULTI":
		state.inMulti = true
		return reply(w, respSimpleString("OK"))

	case cmd == "EXEC":
		if !state.inMulti {
			return reply(w, respErrorString("ERR EXEC without MULTI"))
		}

		queued := state.queue
		watched := state.watched
		state.watched = nil

		if rStore.VersionChanged(watched) {
			state.inMulti, state.queue = false, nil
			return reply(w, []byte("*-1\r\n"))
		}

		state.inMulti, state.queue = false, nil
		var out bytes.Buffer

		fmt.Fprintf(&out, "*%d\r\n", len(queued))
		for _, q := range queued {
			dispatch(q, &out)
		}
		return reply(w, out.Bytes())

	case cmd == "DISCARD":
		if !state.inMulti {
			return reply(w, respErrorString("ERR DISCARD without MULTI"))
		}

		state.inMulti, state.queue, state.watched = false, nil, nil
		return reply(w, respSimpleString("OK"))

	case cmd == "WATCH":
		if state.inMulti {
			return reply(w, respErrorString("ERR WATCH inside MULTI is not allowed"))
		}

		if len(args) < 2 {
			return reply(w, respErrorString("ERR wrong number of arguments for 'watch' command"))
		}

		if state.watched == nil {
			state.watched = map[string]uint64{}
		}

		for _, key := range args[1:] {
			if _, already := state.watched[key]; !already {
				state.watched[key] = rStore.Version(key)
			}
		}

		return reply(w, respSimpleString("OK"))

	case cmd == "UNWATCH":
		state.watched = nil
		return reply(w, respSimpleString("OK"))

	case cmd == "PSYNC":
		rdb, _ := hex.DecodeString(emptyRDBHex)

		if err := reply(w, []byte("+FULLRESYNC "+replID+" 0\r\n")); err != nil {
			return err
		}

		header := fmt.Sprintf("$%d\r\n", len(rdb))
		if err := reply(w, append([]byte(header), rdb...)); err != nil {
			return err
		}
		replicasMu.Lock()
		replicas = append(replicas, &replica{conn: state.conn})
		replicasMu.Unlock()
		return nil

	case cmd == "SUBSCRIBE":
		if len(args) < 2 {
			return reply(w, respErrorString("ERR wrong number of arguments for 'subscribe' command"))
		}

		if state.subs == nil {
			state.subs = map[string]struct{}{}
		}

		for _, ch := range args[1:] {
			if _, already := state.subs[ch]; !already {
				state.subs[ch] = struct{}{}
				subsMu.Lock()
				subscribers[ch] = append(subscribers[ch], state.conn)
				subsMu.Unlock()
			}
			reply(w, respSubscribeReply("subscribe", ch, len(state.subs)))
		}
		return nil
	case cmd == "UNSUBSCRIBE":
		channels := args[1:]
		if len(channels) == 0 {
			for ch := range state.subs {
				channels = append(channels, ch)
			}
		}

		if len(channels) == 0 {
			return reply(w, []byte("*3\r\n$11\r\nunsubscribe\r\n$-1\r\n:0\r\n"))
		}

		for _, ch := range channels {
			if _, ok := state.subs[ch]; ok {
				delete(state.subs, ch)
				removeFromChannel(ch, state.conn)
			}

			reply(w, respSubscribeReply("unsubscribe", ch, len(state.subs)))
		}
		return nil

	case cmd == "REPLCONF" && len(args) >= 3 && strings.EqualFold(args[1], "ACK") && state.conn != nil:
		n, err := strconv.Atoi(args[2])
		if err != nil {
			return nil
		}

		replicasMu.Lock()
		for _, r := range replicas {
			if r.conn == state.conn {
				r.offset = n
			}
		}

		replicasMu.Unlock()

		select {
		case ackSignal <- struct{}{}:
		default:
		}

		return nil

	case cmd == "AUTH":
		var name, pass string
		switch len(args) {
		case 2: // AUTH <password> means the default user
			name, pass = "default", args[1]
		case 3:
			name, pass = args[1], args[2]
		default:
			return reply(w, respErrorString("ERR wrong number of arguments for 'auth' command"))
		}

		usersMu.RLock()
		u, ok := users[name]
		authed := false
		if ok {
			if len(u.passwords) == 0 { // nopass: any password works
				authed = true
			} else {
				sum := sha256.Sum256([]byte(pass))
				authed = slices.Contains(u.passwords, hex.EncodeToString(sum[:]))
			}
		}
		usersMu.RUnlock()

		if !authed {
			return reply(w, respErrorString("WRONGPASS invalid username-password pair or user is disabled."))
		}
		state.user = name
		return reply(w, []byte("+OK\r\n"))

	case cmd == "ACL" && len(args) >= 2 && strings.EqualFold(args[1], "WHOAMI"):
		return reply(w, respBulkString(state.user))

	case cmd == "REPLCONF" && len(args) >= 3 && strings.EqualFold(args[1], "GETACK") && state.masterConn != nil:
		ack := respArray([]string{"REPLCONF", "ACK", strconv.Itoa(state.offset)})
		_, err := state.masterConn.Write(ack)
		return err

	case state.inMulti:
		state.queue = append(state.queue, args)
		return reply(w, respSimpleString("QUEUED"))
	default:
		return dispatch(args, w)
	}

}

func handleConnection(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	state := &connState{conn: conn}
	if defaultIsNopass() {
		state.user = "default"
	}
	for {
		err := handleResp(reader, conn, state)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				fmt.Fprintf(os.Stderr, "connection error: %v\n", err)
			}
			return
		}
	}
}

func main() {
	parseFlags()
	if config.dir != "" && config.dbfilename != "" {
		if err := loadRDB(filepath.Join(config.dir, config.dbfilename)); err != nil {
			log.Printf("failed to load RDB: %v", err)
		}
	}

	if config.appendOnly == "yes" {
		initAOF()
	}

	listenUrl := fmt.Sprintf("0.0.0.0:%s", config.port)
	fmt.Fprintf(os.Stderr, "Listing on %s\n", listenUrl)
	l, err := net.Listen("tcp", listenUrl)
	if err != nil {
		log.Fatal(err)
	}
	defer l.Close()

	if config.role == "slave" {
		go func() {
			conn, reader, err := connectToMaster()
			if err != nil {
				log.Printf("replication handshake failed: %v", err)
			}
			defer conn.Close()

			state := &connState{masterConn: conn, user: "default"}
			for {
				if err := handleResp(reader, io.Discard, state); err != nil {
					return
				}
			}

		}()
	}

	for {
		conn, err := l.Accept()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Cannot accept connection, error: %v\n", err)
			continue
		}
		go handleConnection(conn)
	}
}

func parseFlags() {
	port := flag.Int("port", 6379, "port to listen on")
	replicaof := flag.String("replicaof", "", `"<host> <port>" of the master`)
	dir := flag.String("dir", "", "directory where the RDB file is stored")
	aofAppenOnly := flag.String("appendonly", "no", "controls whether AOF persistence is enabled or disabled")
	aofAppenddirname := flag.String("appenddirname", "appendonlydir", "the subdirectory under dir where AOF and manifest files are stored")
	aofAppendfilename := flag.String("appendfilename", "appendonly.aof", "the name of the append-only file that records write operations")
	aofAppendfsync := flag.String("appendfsync", "everysec", "how often buffered writes are flushed to the AOF file on disk")
	dbfilename := flag.String("dbfilename", "", "name of the RDB file")
	flag.Parse()

	config.port = fmt.Sprintf("%d", *port)
	if *replicaof != "" {
		host, p, ok := strings.Cut(*replicaof, " ")
		if !ok {
			log.Fatal("invalid --replicaof, expected \"<host> <port>\"")
		}

		config.role = "slave"
		config.masterHost, config.masterPort = host, p
	}
	config.dir = *dir
	config.dbfilename = *dbfilename
	config.appendDirName = *aofAppenddirname
	config.appendFileName = *aofAppendfilename
	config.appendFsync = *aofAppendfsync
	config.appendOnly = *aofAppenOnly

	if config.dir == "" {
		d, err := os.Getwd()
		if err != nil {
			log.Printf("failed to get cwd: %v", err)
		}
		config.dir = d
	}
}
