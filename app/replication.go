package main

import (
	"bufio"
	"fmt"
	"net"
	"strconv"
	"strings"
)

func connectToMaster() (net.Conn, *bufio.Reader, error) {
	conn, err := net.Dial("tcp", net.JoinHostPort(config.masterHost, config.masterPort))

	if err != nil {
		return nil, nil, err
	}
	reader := bufio.NewReader(conn)

	send := func(parts ...string) (string, error) {
		if _, err := conn.Write(respArray(parts)); err != nil {
			return "", err
		}
		line, err := reader.ReadString('\n')
		return strings.TrimRight(line, "\r\n"), err
	}

	fail := func(err error) (net.Conn, *bufio.Reader, error) {
		conn.Close()
		return nil, nil, err
	}

	if r, err := send("PING"); err != nil {
		return fail(err)
	} else if r != "+PONG" {
		return fail(fmt.Errorf("PING: unexpected reply %q", r))
	}

	if r, err := send("REPLCONF", "listening-port", config.port); err != nil {
		return fail(err)
	} else if r != "+OK" {
		return fail(fmt.Errorf("REPLCONF listening-port: unexpected reply %q", r))
	}

	if r, err := send("REPLCONF", "capa", "psync2"); err != nil {
		return fail(err)
	} else if r != "+OK" {
		return fail(fmt.Errorf("REPLCONF capa: unexpected reply %q", r))
	}

	if r, err := send("PSYNC", "?", "-1"); err != nil {
		return fail(err)
	} else if !strings.HasPrefix(r, "+FULLRESYNC") {
		return fail(fmt.Errorf("PSYNC: unexpected reply %q", r))
	}

	line, err := reader.ReadString('\n')
	if err != nil {
		return fail(err)
	}

	n, err := strconv.Atoi(strings.TrimSpace(line[1:]))
	if err != nil {
		return fail(err)
	}
	if _, err := reader.Discard(n); err != nil {
		return fail(err)
	}

	return conn, reader, nil
}
