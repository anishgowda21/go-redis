package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

var respNullBulkString = []byte("$-1\r\n")
var respNullArray = []byte("*-1\r\n")

func fmtFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func respBulkString(msg string) []byte {
	l := len(msg)
	s := fmt.Sprintf("$%d\r\n%s\r\n", l, msg)
	return []byte(s)
}

func respSimpleString(msg string) []byte {
	s := fmt.Sprintf("+%s\r\n", msg)
	return []byte(s)
}

func respErrorString(msg string) []byte {
	s := fmt.Sprintf("-%s\r\n", msg)
	return []byte(s)
}

func respInt[T ~int | ~int64](num T) []byte {
	return fmt.Appendf([]byte(":"), "%d\r\n", num)
}

func respArray(items []string) []byte {
	var sb strings.Builder
	fmt.Fprintf(&sb, "*%d\r\n", len(items))

	for _, it := range items {
		fmt.Fprintf(&sb, "$%d\r\n%s\r\n", len(it), it)
	}

	return []byte(sb.String())
}

func respSubscribeReply(kind, ch string, count int) []byte {
	return fmt.Appendf(nil, "*3\r\n$%d\r\n%s\r\n$%d\r\n%s\r\n:%d\r\n",
		len(kind), kind, len(ch), ch, count)
}

func reply(w io.Writer, b []byte) error {
	_, err := w.Write(b)
	return err
}
