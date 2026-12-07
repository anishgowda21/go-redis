package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	aofMu   sync.Mutex
	aofFile *os.File
)

func initAOF() {
	aofDir := filepath.Join(config.dir, config.appendDirName)
	if err := os.MkdirAll(aofDir, 0o755); err != nil {
		log.Fatalf("failed to create aofDir: %v", err)
	}
	manifestFile := filepath.Join(aofDir, config.appendFileName+".manifest")
	name := config.appendFileName + ".1.incr.aof"

	if data, err := os.ReadFile(manifestFile); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			f := strings.Fields(line)
			if len(f) >= 6 && f[4] == "type" && f[5] == "i" {
				name = f[1]
			}
		}
	} else {
		content := fmt.Sprintf("file %s seq 1 type i", name)
		if err := os.WriteFile(manifestFile, []byte(content), 0o644); err != nil {
			log.Fatalf("failed to create manifest: %v", err)
		}
	}

	var err error
	aofFile, err = os.OpenFile(filepath.Join(aofDir, name),
		os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		log.Fatalf("failed to open aofFile: %v", err)
	}

	aofPath := filepath.Join(aofDir, name)
	if err := replayAOF(aofPath); err != nil {
		log.Fatalf("failed to replay aof: %v", err)
	}
}

func appendAOF(args []string) error {
	if aofFile == nil {
		return nil
	}

	data := respArray(args)
	aofMu.Lock()
	defer aofMu.Unlock()

	if _, err := aofFile.Write(data); err != nil {
		return err
	}

	if config.appendFsync == "always" {
		return aofFile.Sync()
	}
	return nil
}

func replayAOF(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	defer f.Close()

	r := bufio.NewReader(f)

	for {
		args, err := parseRespArray(r)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil
		}

		if err != nil {
			return err
		}

		if len(args) == 0 {
			continue
		}

		run(strings.ToUpper(args[0]), args, io.Discard)
	}
}
