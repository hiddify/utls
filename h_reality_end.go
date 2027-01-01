package tls

import (
	"errors"
	"net"
	"syscall"
	"time"
)

// realityStrangerTimeout is how long a stranger may keep a connection that dest has ended. A
// server that has closed a connection does not hold it either.
const realityStrangerTimeout = time.Minute

// realityUnder calls f with conn and with what it wraps, until f has found what it needs.
func realityUnder(conn any, f func(conn any) bool) bool {
	for i := 0; i < 16; i++ {
		if f(conn) {
			return true
		}
		switch wrapper := conn.(type) {
		case interface{ Upstream() any }:
			conn = wrapper.Upstream()
		case interface{ NetConn() net.Conn }:
			conn = wrapper.NetConn()
		case interface{ Raw() net.Conn }:
			conn = wrapper.Raw()
		default:
			return false
		}
	}
	return false
}

// realityClose closes the connection of a stranger as dest has closed its own: with a reset if err
// says so.
func realityClose(conn net.Conn, err error) {
	if errors.Is(err, syscall.ECONNRESET) {
		realityUnder(conn, func(conn any) bool {
			lingerer, loaded := conn.(interface{ SetLinger(sec int) error })
			return loaded && lingerer.SetLinger(0) == nil
		})
	}
	_ = conn.Close()
}

// realityEnd tells a stranger that dest has nothing more to say. XTLS/REALITY calls CloseWrite here
// ("Call `underlying.CloseWrite()` once `io.Copy()` returned"); without it the connection stays open
// after dest has gone, which no web server does.
func realityEnd(conn net.Conn, err error) {
	if errors.Is(err, syscall.ECONNRESET) {
		realityClose(conn, err)
		return
	}
	ended := realityUnder(conn, func(conn any) bool {
		closer, loaded := conn.(interface{ CloseWrite() error })
		return loaded && closer.CloseWrite() == nil
	})
	if !ended {
		_ = conn.Close()
		return
	}
	_ = conn.SetReadDeadline(time.Now().Add(realityStrangerTimeout))
}
