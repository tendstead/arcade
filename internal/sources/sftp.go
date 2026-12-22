package sources

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// SFTPFS implements RemoteFS over a single SSH connection. Host keys are
// verified against the operator's pinned known_hosts file; authentication
// is by key file only. No passwords are accepted anywhere.
type SFTPFS struct {
	client *sftp.Client
	ssh    *ssh.Client
}

func ConnectSFTP(ctx context.Context, p Profile) (*SFTPFS, error) {
	keyBytes, err := os.ReadFile(p.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("cannot read SSH key file: %w", err)
	}
	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err != nil {
		return nil, fmt.Errorf("invalid SSH key file: %w", err)
	}
	hostKey, err := knownhosts.New(p.KnownHostsFile)
	if err != nil {
		return nil, fmt.Errorf("cannot load known_hosts: %w", err)
	}
	dialCtx, cancel := context.WithTimeout(ctx, DialTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(dialCtx, "tcp", net.JoinHostPort(p.Host, fmt.Sprint(p.Port)))
	if err != nil {
		return nil, fmt.Errorf("cannot connect to %s: %w", p.Host, err)
	}
	cfg := &ssh.ClientConfig{
		User:            p.User,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: hostKey,
		Timeout:         DialTimeout,
	}
	sshConn, chans, reqs, err := ssh.NewClientConn(conn, net.JoinHostPort(p.Host, fmt.Sprint(p.Port)), cfg)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("SSH handshake failed (host key or auth): %w", err)
	}
	sshClient := ssh.NewClient(sshConn, chans, reqs)
	sc, err := sftp.NewClient(sshClient)
	if err != nil {
		sshClient.Close()
		return nil, fmt.Errorf("SFTP subsystem failed: %w", err)
	}
	return &SFTPFS{client: sc, ssh: sshClient}, nil
}

func (f *SFTPFS) Close() error {
	_ = f.client.Close()
	return f.ssh.Close()
}

func (f *SFTPFS) ReadDir(ctx context.Context, p string) ([]Entry, error) {
	ctx, cancel := context.WithTimeout(ctx, OpTimeout)
	defer cancel()
	infos, err := f.client.ReadDir(p)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(infos))
	for _, fi := range infos {
		out = append(out, Entry{Name: fi.Name(), IsDir: fi.IsDir(), Size: fi.Size(), Mode: fi.Mode()})
	}
	return out, nil
}

func (f *SFTPFS) Stat(ctx context.Context, p string) (Entry, error) {
	ctx, cancel := context.WithTimeout(ctx, OpTimeout)
	defer cancel()
	fi, err := f.client.Stat(p)
	if err != nil {
		return Entry{}, err
	}
	return Entry{Name: fi.Name(), IsDir: fi.IsDir(), Size: fi.Size(), Mode: fi.Mode()}, nil
}

func (f *SFTPFS) Open(ctx context.Context, p string) (io.ReadCloser, error) {
	ctx, cancel := context.WithTimeout(ctx, OpTimeout)
	defer cancel()
	rc, err := f.client.Open(p)
	if err != nil {
		return nil, err
	}
	return rc, nil
}

var _ RemoteFS = (*SFTPFS)(nil)
