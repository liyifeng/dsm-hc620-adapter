package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
)

// SSH peers can both write during key exchange. Buffer writes over net.Pipe
// so the test exercises the protocol without opening a network listener.
type bufferedTestConn struct {
	net.Conn
	writes chan []byte
	done   chan struct{}
	once   sync.Once
}

func bufferedPipe(c net.Conn) *bufferedTestConn {
	b := &bufferedTestConn{Conn: c, writes: make(chan []byte, 256), done: make(chan struct{})}
	go func() {
		for {
			select {
			case p := <-b.writes:
				if _, err := b.Conn.Write(p); err != nil {
					_ = b.Close()
					return
				}
			case <-b.done:
				return
			}
		}
	}()
	return b
}
func (b *bufferedTestConn) Write(p []byte) (int, error) {
	select {
	case b.writes <- append([]byte(nil), p...):
		return len(p), nil
	case <-b.done:
		return 0, net.ErrClosed
	}
}
func (b *bufferedTestConn) Close() error {
	var err error
	b.once.Do(func() { close(b.done); err = b.Conn.Close() })
	return err
}

// This server only records SSH requests. It never runs commands or writes files.
func TestSSHSetupProtocol(t *testing.T) {
	for _, tc := range []struct {
		name                                         string
		installed, failInstall, failStart, wantStart bool
	}{
		{name: "install", wantStart: true},
		{name: "resume", installed: true, wantStart: true},
		{name: "install rejected", failInstall: true},
		{name: "start rejected", failStart: true, wantStart: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, private, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			signer, err := ssh.NewSignerFromKey(private)
			if err != nil {
				t.Fatal(err)
			}
			clientPipe, serverPipe := net.Pipe()
			clientConn, serverConn := bufferedPipe(clientPipe), bufferedPipe(serverPipe)
			defer clientConn.Close()
			defer serverConn.Close()
			result := make(chan error, 1)
			go func() {
				conn := serverConn
				defer conn.Close()
				cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
					if c.User() != "admin" || string(p) != "test-password" {
						return nil, fmt.Errorf("bad credentials")
					}
					return nil, nil
				}}
				cfg.AddHostKey(signer)
				sc, chans, reqs, e := ssh.NewServerConn(conn, cfg)
				if e != nil {
					result <- e
					return
				}
				defer sc.Close()
				go ssh.DiscardRequests(reqs)
				n := 0
				for nc := range chans {
					ch, requests, e := nc.Accept()
					if e != nil {
						result <- e
						return
					}
					for req := range requests {
						if req.Type != "exec" {
							req.Reply(false, nil)
							continue
						}
						n++
						command := string(req.Payload[4:])
						req.Reply(true, nil)
						data, e := io.ReadAll(ch)
						if e != nil {
							result <- e
							return
						}
						status := uint32(0)
						if strings.Contains(command, "--defer-start") {
							if !bytes.Equal(data, []byte("test-password\narchive-bytes")) {
								result <- fmt.Errorf("wrong install stream")
								return
							}
							if tc.failInstall {
								status = 1
							}
						} else if strings.Contains(command, "systemctl start") {
							if string(data) != "test-password\n" {
								result <- fmt.Errorf("wrong start stream")
								return
							}
							if tc.failStart {
								status = 1
							}
						} else {
							result <- fmt.Errorf("unexpected command")
							return
						}
						ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
						ch.Close()
						break
					}
				}
				want := 2
				if tc.installed || tc.failInstall {
					want = 1
				}
				if n != want {
					result <- fmt.Errorf("got %d requests, want %d", n, want)
					return
				}
				result <- nil
			}()
			started := false
			err = runSSHSetup(clientConn, signer.PublicKey(), "admin", "test-password", "", []byte("archive-bytes"), func() { started = true }, tc.installed)
			clientConn.Close()
			if got := <-result; got != nil {
				t.Fatal(got)
			}
			if started != tc.wantStart {
				t.Fatalf("start callback %v", started)
			}
			if (err != nil) != (tc.failInstall || tc.failStart) {
				t.Fatalf("unexpected result %v", err)
			}
		})
	}
}
