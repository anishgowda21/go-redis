package main

import "io"

func handleEcho(args []string, w io.Writer) {
	if len(args) < 2 {
		reply(w, []byte("-ERR wrong number of arguments for 'echo' command\r\n"))
		return
	}
	reply(w, toSend(args[1]))
}
