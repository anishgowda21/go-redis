package main

import (
	"fmt"
	"io"
	"strings"
)

func bulkString(msg string) []byte {
	l := len(msg)
	s := fmt.Sprintf("$%d\r\n%s\r\n", l, msg)
	return []byte(s)
}

func simpleString(msg string) []byte {
	s := fmt.Sprintf("+%s\r\n", msg)
	return []byte(s)
}

func errorString(msg string) []byte {
	s := fmt.Sprintf("-%s\r\n", msg)
	return []byte(s)
}

func respInt(num int) []byte {
	return fmt.Appendf([]byte(":"), "%d\r\n", num)
}

func respEncodeArray(items []string) []byte {
	var sb strings.Builder
	fmt.Fprintf(&sb, "*%d\r\n", len(items))

	for _, it := range items {
		fmt.Fprintf(&sb, "$%d\r\n%s\r\n", len(it), it)
	}

	return []byte(sb.String())
}

func reply(w io.Writer, b []byte) error {
	_, err := w.Write(b)
	return err
}
