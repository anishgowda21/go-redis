package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

var (
	ErrInvalidBulkString = errors.New("invalid bulk string")
	ErrInvalidArray      = errors.New("invalid bulk string")
)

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
