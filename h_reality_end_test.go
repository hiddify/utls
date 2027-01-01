package tls

import (
	"context"
	"errors"
	"io"
	"net"
	"syscall"
	"testing"
	"time"
)

// wrappedConn is a connection as sing-box wraps them: without CloseWrite, with Upstream.
type wrappedConn struct{ net.Conn }

func (c wrappedConn) Upstream() any { return c.Conn }

// A stranger has to see the end of dest as dest made it: an end of the data, or a reset.
func TestRealityServerStrangerSeesTheEnd(t *testing.T) {
	for _, wrapped := range []bool{false, true} {
		for _, test := range []struct {
			name   string
			answer string
			reset  bool
		}{
			{"answer and close", "HTTP/1.1 400 Bad Request\r\n\r\n", false},
			{"answer and reset", "HTTP/1.1 400 Bad Request\r\n\r\n", true},
			{"only close", "", false},
			{"only reset", "", true},
		} {
			test, wrapped := test, wrapped
			name := test.name
			if wrapped {
				name += ", wrapped"
			}
			t.Run(name, func(t *testing.T) {
				dest, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				defer dest.Close()
				go func() {
					conn, err := dest.Accept()
					if err != nil {
						return
					}
					_, _ = conn.Read(make([]byte, 1024))
					_, _ = conn.Write([]byte(test.answer))
					if test.reset {
						// Let the answer arrive: a reset may overtake it.
						time.Sleep(50 * time.Millisecond)
						_ = conn.(*net.TCPConn).SetLinger(0)
					}
					_ = conn.Close()
				}()
				front, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				defer front.Close()
				ended := make(chan struct{})
				go func() {
					defer close(ended)
					conn, err := front.Accept()
					if err != nil {
						return
					}
					if wrapped {
						conn = wrappedConn{conn}
					}
					_, err = RealityServer(context.Background(), conn, &RealityConfig{
						DialContext: (&net.Dialer{}).DialContext,
						Type:        "tcp",
						Dest:        dest.Addr().String(),
						ServerNames: map[string]bool{"example.com": true},
						PrivateKey:  make([]byte, 32),
						ShortIds:    map[[8]byte]bool{},
					})
					if err == nil {
						t.Error("a stranger was accepted")
					}
				}()
				stranger, err := net.Dial("tcp", front.Addr().String())
				if err != nil {
					t.Fatal(err)
				}
				if _, err = stranger.Write([]byte("GET / HTTP/1.1\r\n\r\n")); err != nil {
					t.Fatal(err)
				}
				_ = stranger.SetReadDeadline(time.Now().Add(3 * time.Second))
				answer, err := io.ReadAll(stranger)
				if string(answer) != test.answer {
					t.Errorf("answer %q", answer)
				}
				if test.reset && !errors.Is(err, syscall.ECONNRESET) {
					t.Errorf("dest reset the connection, the stranger saw: %v", err)
				}
				if !test.reset && err != nil {
					t.Errorf("dest ended the connection, the stranger saw: %v", err)
				}
				_ = stranger.Close()
				select {
				case <-ended:
				case <-time.After(3 * time.Second):
					t.Error("the connection is still held after both sides have gone")
				}
			})
		}
	}
}
