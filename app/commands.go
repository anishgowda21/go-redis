package main

import "io"

var nullBulk = []byte("$-1\r\n")

func handleEcho(args []string, w io.Writer) {
	if len(args) < 2 {
		reply(w, []byte("-ERR wrong number of arguments for 'echo' command\r\n"))
		return
	}
	reply(w, toSend(args[1]))
}

func handleSet(args []string, w io.Writer) {
	if len(args) < 3 {
		reply(w, []byte("-ERR wrong number of arguments for 'set' command\r\n"))
		return
	}

	key, val := args[1], args[2]

	store.Set(key, val)
	reply(w, toSend("OK"))
}

func handleGet(args []string, w io.Writer) {
	if len(args) < 2 {
		reply(w, []byte("-ERR wrong number of arguments for 'get' command\r\n"))
		return
	}

	key := args[1]

	val, found := store.Get(key)
	if !found {
		reply(w, nullBulk)
		return
	}

	reply(w, toSend(val))
}
