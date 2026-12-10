# Redis Server in Go

A simple Redis-compatible server written in Go. It was built while following the
["Build Your Own Redis" challenge](https://codecrafters.io/challenges/redis) by
[CodeCrafters](https://codecrafters.io).

## Features
- RESP protocol parsing and encoding
- Strings with expiry: `SET` (`PX`/`EX`), `GET`, `INCR`, `STRLEN`
- Lists: `RPUSH`, `LPUSH`, `LRANGE`, `LLEN`, `LPOP`, `BLPOP`
- Streams: `XADD` (with auto-generated IDs), `XRANGE`, `XREAD` (with `BLOCK`)
- Sorted sets: `ZADD`, `ZRANK`, `ZRANGE`, `ZCARD`, `ZSCORE`, `ZREM`
- Geospatial: `GEOADD`, `GEOPOS`, `GEODIST`, `GEOSEARCH`
- Transactions: `MULTI`, `EXEC`, `DISCARD`, `WATCH`, `UNWATCH`
- Pub/Sub: `SUBSCRIBE`, `UNSUBSCRIBE`, `PUBLISH`
- Replication: handshake, command propagation, `REPLCONF GETACK`, `WAIT`
- Persistence: RDB loading on startup (`KEYS`, `CONFIG GET`) and an append-only file
- ACL basics: `ACL WHOAMI`, `ACL GETUSER`, `ACL SETUSER`, `AUTH`
- Bitmaps: `SETBIT`, `GETBIT`, `BITCOUNT`, `BITOP`

## Notes
This is a learning project, not a production Redis replacement. It implements
only a subset of Redis commands and behavior.