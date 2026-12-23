// Package sftptest provides a disposable single-session read-only test service.
package sftptest

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func Host(t *testing.T) ssh.Signer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

// Serve just one SFTP session with a disposable host identity.
func ServeOnce(t *testing.T, l net.Listener, host ssh.Signer, allowed string) {
	t.Helper()
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if meta.User() != "reader" || !bytes.Equal(bytes.TrimSpace(ssh.MarshalAuthorizedKey(key)), []byte(allowed)) {
			return nil, os.ErrPermission
		}
		return nil, nil
	}}
	cfg.AddHostKey(host)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		conn, chans, requests, err := ssh.NewServerConn(c, cfg)
		if err != nil {
			return
		}
		defer conn.Close()
		go ssh.DiscardRequests(requests)
		ch, ok := <-chans
		if !ok || ch.ChannelType() != "session" {
			return
		}
		stream, reqs, err := ch.Accept()
		if err != nil {
			return
		}
		defer stream.Close()
		req, ok := <-reqs
		if !ok || req.Type != "subsystem" {
			return
		}
		server, err := sftp.NewServer(stream, sftp.ReadOnly())
		if err != nil {
			return
		}
		defer server.Close()
		req.Reply(true, nil)
		_ = server.Serve()
	}()
}
