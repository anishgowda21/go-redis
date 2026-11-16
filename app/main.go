package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
)

var store = NewStore()

func handleResp(reader *bufio.Reader, w io.Writer) error {
	args, err := parseRespArray(reader)
	if err != nil {
		return err
	}

	if len(args) == 0 {
		return nil
	}

	switch strings.ToUpper(args[0]) {
	case "ECHO":
		handleEcho(args, w)
	case "PING":
		return reply(w, []byte("+PONG\r\n"))
	case "SET":
		handleSet(args, w)
	case "GET":
		handleGet(args, w)
	default:
		msg := fmt.Sprintf("-ERR unknown command: '%s'\r\n", args[0])
		return reply(w, []byte(msg))
	}
	return nil
}

func handleConnection(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	for {
		err := handleResp(reader, conn)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				fmt.Fprintf(os.Stderr, "connection error: %v\n", err)
			}
			return
		}
	}
}

func main() {
	l, err := net.Listen("tcp", "0.0.0.0:6379")
	if err != nil {
		log.Fatal(err)
	}
	defer l.Close()

	for {
		conn, err := l.Accept()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Cannot accept connection, error: %v\n", err)
			continue
		}
		go handleConnection(conn)
	}
}
