package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

func loadRDB(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {

		return nil
	}

	if err != nil {
		return err
	}

	defer f.Close()
	r := bufio.NewReader(f)

	if _, err := r.Discard(9); err != nil { //9 bytes of magic string + version no
		return err
	}

	var expiresAt time.Time
	for {
		op, err := r.ReadByte()
		if err != nil {
			return err
		}

		switch op {
		case 0xFA: // metadata: name, value
			if _, err := readString(r); err != nil {
				return err
			}
			if _, err := readString(r); err != nil {
				return err
			}
		case 0xFE: // db index
			if _, _, err := readSize(r); err != nil {
				return err
			}
		case 0xFB: // hash table sizes
			if _, _, err := readSize(r); err != nil {
				return err
			}
			if _, _, err := readSize(r); err != nil {
				return err
			}
		case 0xFC: // expiry in ms, 8 bytes LE
			buf := make([]byte, 8)
			if _, err := io.ReadFull(r, buf); err != nil {
				return err
			}
			expiresAt = time.UnixMilli(int64(binary.LittleEndian.Uint64(buf))) //Read in parser.go
		case 0xFD: // expiry in seconds, 4 bytes LE
			buf := make([]byte, 4)
			if _, err := io.ReadFull(r, buf); err != nil {
				return err
			}
			expiresAt = time.Unix(int64(binary.LittleEndian.Uint64(buf)), 0)
		case 0xFF:
			return nil
		case 0x00: // string key-value
			key, err := readString(r)
			if err != nil {
				return err
			}
			val, err := readString(r)
			if err != nil {
				return err
			}

			rStore.LoadString(key, val, expiresAt)
			expiresAt = time.Time{}
		default:
			return fmt.Errorf("unsupported RDB opcode 0x%X", op)
		}
	}

}
