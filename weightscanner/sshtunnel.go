package main

import (
	"context"
	"net"
	"os"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// sshTunnel dials TCP connections from the SSH server's side.
// Only the post-quantum hybrid key exchange (ML-KEM-768 + X25519) is allowed,
// and the server's ed25519 host key must be in the known_hosts file.
type sshTunnel struct {
	addr   string
	config *ssh.ClientConfig

	mu     sync.Mutex
	client *ssh.Client
}

func newSSHTunnel(addr, user, keyFile, knownHostsFile string) (*sshTunnel, error) {
	keyBytes, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, err
	}
	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err != nil {
		return nil, err
	}
	hostKeyCallback, err := knownhosts.New(knownHostsFile)
	if err != nil {
		return nil, err
	}
	return &sshTunnel{
		addr: addr,
		config: &ssh.ClientConfig{
			User:            user,
			Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
			HostKeyCallback: hostKeyCallback,
			// known_hosts holds the server's ed25519 key: without this, Go may ask for another
			// key type first, which knownhosts reports as "key mismatch".
			HostKeyAlgorithms: []string{ssh.KeyAlgoED25519},
			Config:            ssh.Config{KeyExchanges: []string{ssh.KeyExchangeMLKEM768X25519}},
			Timeout:           10 * time.Second,
		},
	}, nil
}

// DialContext reuses the SSH connection, re-creating it if it has died.
func (t *sshTunnel) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.client != nil {
		if conn, err := t.client.DialContext(ctx, network, addr); err == nil {
			return conn, nil
		}
		t.client.Close()
	}
	client, err := ssh.Dial("tcp", t.addr, t.config)
	if err != nil {
		t.client = nil
		return nil, err
	}
	t.client = client
	return client.DialContext(ctx, network, addr)
}
