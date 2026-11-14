package main

import (
	"fmt"
	"io"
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
