package main

import (
	"bufio"
	"encoding/binary"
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

func readSize(r *bufio.Reader) (n int, special bool, err error) {
	b, err := r.ReadByte()
	if err != nil {
		return 0, false, err
	}

	switch b >> 6 { //bitwise right shift of the size (which will be in 8 bit form so badically nuke last 6 bits and run switch on first 2)
	case 0:
		/*
			this is when the size is less then 63 byts as 63 is 00 11 1111(maxes out last 6 bits)
			so anything having other then 00 in start is more then 63

			so here 0x3F is hex for 63 we will just send back the last 6 bits int value ignoring the first 2
		*/
		return int(b & 0x3F), false, nil
	case 1: //Top bits are 01 (Byte value 64 to 127)

		/*
			00 means the size is in the remaining 6 bits, so it's at most 63.
			01 means the size is too big for 6 bits, so this byte's 6 bits are only the
			upper part of the size and the next byte has the lower part.

			next byte will be of 8 bytes giving total of 6 + 8 = 14 bytes
		*/

		b2, err := r.ReadByte()
		/*
			The 14-bit number is split across two bytes:
			first byte:  01 aaaaaa      second byte: bbbbbbbb
			size = aaaaaabbbbbbbbb

			The aaaaaa bits are the high bits of the size,so they have to sit to the left of the 8 bits
			The second byte takes up 8 bit positions, so the high part has to move left by 8 to make room:

			b & 0x3F strips the label and leaves aaaaaa
			<< 8 gives aaaaaa00000000
			| int(b2) puts the second byte into the empty 8 bits on the right

		*/
		return int(b&0x3F)<<8 | int(b2), false, err

	case 2:
		/*
			which means the size is too big even for 14 bits, so the size is stored in the next 4 bytes.

			The first byte is now only a label. Its low 6 bits are ignored, and the code never looks at them.
			The real size comes from the 4 bytes after it, which is 32 bits, so the max is 2^32 - 1, about 4.29 billion.

			binary.BigEndian.Uint32(buf) combines the 4 bytes into one number.

			same as buf[0]<<24 | buf[1]<<16 | buf[2]<<8 | buf[3]

			"Big endian" means the first byte is the biggest part, so it gets shifted the most,
			just like the 6 bits in case 1 were shifted by 8 to sit on the left.
		*/

		buf := make([]byte, 4)
		_, err := io.ReadFull(r, buf)
		return int(binary.BigEndian.Uint32(buf)), false, err

	default:
		//this is not a size at all. so strip first 2 bits then send the rest back as speacil
		return int(b & 0x3F), true, nil
	}
}

func readString(r *bufio.Reader) (string, error) {
	/*
		00 / 01 / 10  ->  header is a size, so read that many bytes of text
		11            ->  header is a type tag, so read the value in a special way

		anything other then 0,1,2 treat it as speacil in the first part of lable in header

		what retured special no means
		0 means read 1 byte and treat it as an integer
		1 means read 2 bytes and treat it as an integer
		2 means read 4 bytes and treat it as an integer
		3 means read a compressed block and decompress it
	*/
	n, special, err := readSize(r)

	if err != nil {
		return "", err
	}

	if special {
		switch n {
		case 0:
			b, err := r.ReadByte()
			return strconv.Itoa(int(int8(b))), err
		case 1:
			buf := make([]byte, 2)
			_, err := io.ReadFull(r, buf)
			/*
				Little endian: the smallest part comes first
				Redis writes the size header in big endian,
				but it writes the integer values (the special encodings) in little endian

				same as buf[0] | buf[1]<<8
			*/
			return strconv.Itoa(int(int16(binary.LittleEndian.Uint16(buf)))), err
		case 2:
			buf := make([]byte, 4)
			_, err := io.ReadFull(r, buf)
			return strconv.Itoa(int(int16(binary.LittleEndian.Uint32(buf)))), err
		default:
			return "", fmt.Errorf("unsupported string encoding %d", n)
		}
	}

	buf := make([]byte, n)
	_, err = io.ReadFull(r, buf)
	return string(buf), err
}
