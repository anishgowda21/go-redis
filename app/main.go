package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
)

var (
	ErrInvalidBulkString = errors.New("invalid bulk string")
	ErrInvalidArray      = errors.New("invalid bulk string")
)

func toSend(msg string) []byte {
	l := len(msg)
	s := fmt.Sprintf("$%d\r\n%s\r\n", l, msg)
	return []byte(s)
}

func reply(w io.Writer, b []byte) error {
	_, err := w.Write(b)
	return err
}

func parseRespBulkString(reader *bufio.Reader) (string, error) {
	sizeLine, err := reader.ReadString('\n')

	if err != nil {
		return "", err
	}

	if !strings.HasPrefix(sizeLine, "$") {
		return "", fmt.Errorf("bad prefix, got line %q", sizeLine)
	}

	sizeLine = strings.TrimPrefix(sizeLine, "$")
	sizeLine = strings.TrimSuffix(sizeLine, "\r\n")

	size, err := strconv.Atoi(sizeLine)
	if err != nil {
		return "", err
	}

	if size < 0 {
		return "", ErrInvalidBulkString
	}
	buf := make([]byte, size)

	if _, err := io.ReadFull(reader, buf); err != nil {
		return "", err
	}

	resBuf := make([]byte, 2)
	if _, err := io.ReadFull(reader, resBuf); err != nil {
		return "", err
	}

	if string(resBuf) != "\r\n" {
		return "", fmt.Errorf("bad terminator, got %q after payload %q", resBuf, buf)
	}
	return string(buf), nil
}

func parseRespArray(reader *bufio.Reader) ([]string, error) {
	sizeLine, err := reader.ReadString('\n')

	if err != nil {
		return nil, err
	}

	if !strings.HasPrefix(sizeLine, "*") {
		return nil, ErrInvalidArray
	}

	sizeLine = strings.TrimPrefix(sizeLine, "*")
	sizeLine = strings.TrimSuffix(sizeLine, "\r\n")

	size, err := strconv.Atoi(sizeLine)
	if err != nil {
		return nil, err
	}

	if size < 0 {
		return nil, ErrInvalidArray
	}

	strList := make([]string, 0)
	for range size {
		str, err := parseRespBulkString(reader)
		if err != nil {
			return nil, err
		}
		strList = append(strList, str)
	}

	return strList, nil
}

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
		if len(args) < 2 {
			return reply(w, []byte("-ERR wrong number of arguments for 'echo' command\r\n"))
		}
		return reply(w, toSend(args[1]))
	case "PING":
		return reply(w, []byte("+PONG\r\n"))
	default:
		msg := fmt.Sprintf("-ERR unknown command: '%s'\r\n", args[0])
		return reply(w, []byte(msg))
	}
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
