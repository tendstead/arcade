package sources

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func testKey(t *testing.T) ssh.Signer {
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
func serveOnce(t *testing.T, l net.Listener, host ssh.Signer, allowed string) {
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
func TestManagedSFTP(t *testing.T) {
	ctx := t.Context()
	dir, root := t.TempDir(), t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "example.txt"), "fixture")
	if err := os.Symlink(dir, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenVault(dir, dir); err == nil {
		t.Fatal("exposed key directory")
	}
	v, err := OpenVault(dir, root)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	host := testKey(t)
	initial, err := v.Create(Profile{Name: "Archive", Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, User: "reader", BasePath: root, Fingerprint: ssh.FingerprintSHA256(host.PublicKey())})
	if err != nil {
		t.Fatal(err)
	}
	v, err = OpenVault(dir, root)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := v.get(initial.ID)
	if !ok || p.PublicKey != initial.PublicKey {
		t.Fatal("lost public identity")
	}
	serveOnce(t, l, host, p.PublicKey)
	fs, err := ConnectSFTP(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	loc := &Location{ctx: ctx, base: root, remote: fs}
	remoteFile, rsig, rerr := loc.Inspect("example.txt")
	localFile, lsig, lerr := (&Location{ctx: ctx, base: root}).Inspect("example.txt")
	if rerr != nil || lerr != nil || rsig == "" || rsig != lsig || *remoteFile.SizeBytes != *localFile.SizeBytes {
		t.Fatalf("cross-source comparison: %v %v", rerr, lerr)
	}
	items, err := ScanRemote(ctx, fs, root, "")
	if err != nil || len(items) != 1 {
		t.Fatalf("scan %v %v", items, err)
	}
	if _, err = fs.ReadDir(ctx, filepath.Join(root, "link")); err == nil {
		t.Fatal("followed remote symlink")
	}
	f, err := fs.Open(ctx, filepath.Join(root, "example.txt"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(f)
	f.Close()
	if err != nil || string(data) != "fixture" {
		t.Fatal("read")
	}
	changed := testKey(t)
	serveOnce(t, l, changed, p.PublicKey)
	if _, err = ConnectSFTP(ctx, p); !errors.Is(err, ErrHostKey) {
		t.Fatalf("changed key: %v", err)
	}
	p, err = v.Update(p.ID, p.Name, ssh.FingerprintSHA256(changed.PublicKey()))
	if err != nil {
		t.Fatal(err)
	}
	serveOnce(t, l, changed, "denied")
	if _, err = ConnectSFTP(ctx, p); err == nil || errors.Is(err, ErrHostKey) {
		t.Fatal("account rejection expected")
	}
	serveOnce(t, l, changed, p.PublicKey)
	again, err := ConnectSFTP(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	again.Close()
	l.Close()
	if _, err = ConnectSFTP(ctx, p); err == nil {
		t.Fatal("offline succeeded")
	}
	if err = v.Delete(p.ID); err != nil {
		t.Fatal(err)
	}
}
func TestLocalSourceBoundary(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(outside, "folder", "private"), "outside")
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"link/folder", "../", "unknown"} {
		if _, err := ScanLocal(root, sub); err == nil {
			t.Fatalf("scanned %q", sub)
		}
		if _, err := OpenLocal(root, sub, "private"); err == nil {
			t.Fatalf("opened %q", sub)
		}
	}
	if _, err := ListLocal(root, "", "link/folder"); err == nil {
		t.Fatal("escaped through parent")
	}
	if os.Geteuid() != 0 {
		if err := os.Chmod(outside, 0000); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(outside, 0700)
		if _, err := ScanLocal(outside, ""); !errors.Is(err, os.ErrPermission) {
			t.Fatalf("permission: %v", err)
		}
	}
}
