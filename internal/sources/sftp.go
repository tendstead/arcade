package sources

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// SFTPFS implements RemoteFS over a single SSH connection. Host keys are
// verified against a pinned fingerprint or legacy known_hosts file. Authentication
// is by key file only. No passwords are accepted anywhere.
type SFTPFS struct {
	stop   func() bool
	client *sftp.Client
	ssh    *ssh.Client
}

var ErrHostKey = errors.New("host key mismatch")

func ConnectSFTP(ctx context.Context, p Profile) (*SFTPFS, error) {
	signer := p.signer
	var hostKey ssh.HostKeyCallback
	if p.Managed {
		hostKey = func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if ssh.FingerprintSHA256(key) != p.Fingerprint {
				return ErrHostKey
			}
			return nil
		}
	} else {
		keyBytes, err := os.ReadFile(p.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("cannot read SSH key file: %w", err)
		}
		signer, err = ssh.ParsePrivateKey(keyBytes)
		if err != nil {
			return nil, fmt.Errorf("invalid SSH key file: %w", err)
		}
		hostKey, err = knownhosts.New(p.KnownHostsFile)
		if err != nil {
			return nil, fmt.Errorf("cannot load known_hosts: %w", err)
		}
	}
	dialCtx, cancel := context.WithTimeout(ctx, DialTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(dialCtx, "tcp", net.JoinHostPort(p.Host, fmt.Sprint(p.Port)))
	if err != nil {
		return nil, fmt.Errorf("cannot connect to %s: %w", p.Host, err)
	}
	conn.SetDeadline(time.Now().Add(DialTimeout))
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	cfg := &ssh.ClientConfig{
		User:            p.User,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: hostKey,
		Timeout:         DialTimeout,
	}
	sshConn, chans, reqs, err := ssh.NewClientConn(conn, net.JoinHostPort(p.Host, fmt.Sprint(p.Port)), cfg)
	if err != nil {
		stop()
		conn.Close()
		return nil, fmt.Errorf("SSH handshake failed (host key or auth): %w", err)
	}
	sshClient := ssh.NewClient(sshConn, chans, reqs)
	sc, err := sftp.NewClient(sshClient)
	if err != nil {
		stop()
		sshClient.Close()
		return nil, fmt.Errorf("SFTP subsystem failed: %w", err)
	}
	conn.SetDeadline(time.Time{})
	return &SFTPFS{stop: stop, client: sc, ssh: sshClient}, nil
}

func (f *SFTPFS) Close() error {
	f.stop()
	return f.ssh.Close()
}

func (f *SFTPFS) ReadDir(ctx context.Context, p string) ([]Entry, error) {
	ctx, cancel := context.WithTimeout(ctx, OpTimeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { f.ssh.Close() })
	defer stop()
	if _, err := f.Stat(ctx, p); err != nil {
		return nil, err
	}
	infos, err := f.client.ReadDirContext(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(infos))
	for _, fi := range infos {
		out = append(out, Entry{Mtime: fi.ModTime().UnixNano(), Name: fi.Name(), IsDir: fi.IsDir(), Size: fi.Size(), Mode: fi.Mode()})
	}
	return out, nil
}

func (f *SFTPFS) Stat(ctx context.Context, p string) (Entry, error) {
	ctx, cancel := context.WithTimeout(ctx, OpTimeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { f.ssh.Close() })
	defer stop()
	name := "/"
	var fi os.FileInfo
	var err error
	for _, part := range strings.Split(strings.TrimPrefix(path.Clean(p), "/"), "/") {
		name = path.Join(name, part)
		fi, err = f.client.Lstat(name)
		if err != nil {
			return Entry{}, err
		}
		if !fi.IsDir() && !fi.Mode().IsRegular() {
			return Entry{}, errors.New("unsupported remote file type")
		}
	}

	if err != nil {
		return Entry{}, err
	}
	return Entry{Mtime: fi.ModTime().UnixNano(), Name: fi.Name(), IsDir: fi.IsDir(), Size: fi.Size(), Mode: fi.Mode()}, nil
}

func (f *SFTPFS) Open(ctx context.Context, p string) (io.ReadCloser, error) {
	return f.openFile(ctx, p)
}
func (f *SFTPFS) openFile(ctx context.Context, p string) (*sftp.File, error) {
	ctx, cancel := context.WithTimeout(ctx, OpTimeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { f.ssh.Close() })
	defer stop()
	info, err := f.Stat(ctx, p)
	if err != nil {
		return nil, err
	}
	if info.IsDir {
		return nil, errors.New("expected file")
	}
	rc, err := f.client.Open(p)
	if err != nil {
		return nil, err
	}
	return rc, nil
}

var _ RemoteFS = (*SFTPFS)(nil)
