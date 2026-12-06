package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"

	"github.com/codecrafters-io/redis-starter-go/app/internal/store"
)

var rStore = store.NewStore()

type connState struct {
	inMulti bool
	queue   [][]string
	watched map[string]uint64
}

type serverConfig struct {
	role       string
	masterHost string
	masterPort string
	port       string
}

const replID = "1f3859b6a510d0bb9f8532ffb5f3ef95739a1afb"
const emptyRDBHex = "524544495330303131fa0972656469732d76657205372e322e30fa0a72656469732d62697473c040fa056374696d65c26d08bc65fa08757365642d6d656dc2b0c41000fa08616f662d62617365c000fff06e3bfec0ff5aa2"

var config = serverConfig{role: "master", port: "6379"}

func dispatch(args []string, w io.Writer) error {
	switch strings.ToUpper(args[0]) {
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
	case "PSYNC":
		rdb, _ := hex.DecodeString(emptyRDBHex)

		if err := reply(w, []byte("+FULLRESYNC "+replID+" 0\r\n")); err != nil {
			return err
		}

		header := fmt.Sprintf("$%d\r\n", len(rdb))
		return reply(w, append([]byte(header), rdb...))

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
	cmd := strings.ToUpper(args[0])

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
	state := &connState{}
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
	port := flag.Int("port", 6379, "port to listen on")
	replicaof := flag.String("replicaof", "", `"<host> <port>" of the master`)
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

	listenUrl := fmt.Sprintf("0.0.0.0:%s", config.port)
	fmt.Fprintf(os.Stderr, "Listing on %s\n", listenUrl)
	l, err := net.Listen("tcp", listenUrl)
	if err != nil {
		log.Fatal(err)
	}
	defer l.Close()

	if config.role == "slave" {
		go func() {
			if _, _, err := connectToMaster(); err != nil {
				log.Printf("replication handshake failed: %v", err)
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
