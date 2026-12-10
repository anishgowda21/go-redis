package main

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"sync"
)

type user struct {
	passwords []string
}

var (
	usersMu sync.RWMutex
	users   = map[string]*user{"default": {}}
)

func (u *user) flags() []string {
	if len(u.passwords) == 0 {
		return []string{"nopass"}
	}
	return []string{}
}

func getUser(name string) []byte {
	usersMu.RLock()
	defer usersMu.RUnlock()
	u, ok := users[name]
	var flags, pws []string
	if ok {
		flags, pws = u.flags(), slices.Clone(u.passwords)
	}

	if !ok {
		return []byte("$-1\r\n")
	}

	out := []byte("*4\r\n")
	out = append(out, respBulkString("flags")...)
	out = append(out, respArray(flags)...)
	out = append(out, respBulkString("passwords")...)
	out = append(out, respArray(pws)...)
	return out
}

func setUser(args []string) []byte {
	usersMu.Lock()
	defer usersMu.Unlock()

	u, ok := users[args[0]]
	if !ok {
		u = &user{}
		users[args[0]] = u
	}

	for _, rule := range args[1:] {
		if strings.HasPrefix(rule, ">") {
			sum := sha256.Sum256([]byte(rule[1:]))
			h := hex.EncodeToString(sum[:])
			if !slices.Contains(u.passwords, h) {
				u.passwords = append(u.passwords, h)
			}
		}
	}
	return respSimpleString("OK")
}

func defaultIsNopass() bool {
	usersMu.RLock()
	defer usersMu.RUnlock()
	return len(users["default"].passwords) == 0
}
