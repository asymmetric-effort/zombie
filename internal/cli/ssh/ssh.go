// Package ssh provides a real SSH client implementation using
// golang.org/x/crypto/ssh for host provisioning and remote command
// execution.
package ssh

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// Errors returned by the SSH client.
var (
	// ErrRootUser is returned when the caller attempts to connect as root.
	ErrRootUser = errors.New("ssh: root user is not permitted")

	// ErrNotConnected is returned when an operation is attempted before Connect.
	ErrNotConnected = errors.New("ssh: not connected")

	// ErrAlreadyConnected is returned when Connect is called on an active connection.
	ErrAlreadyConnected = errors.New("ssh: already connected")

	// ErrFingerprintMismatch is returned when the host key fingerprint does not
	// match the expected value.
	ErrFingerprintMismatch = errors.New("ssh: host key fingerprint mismatch")
)

// DialFunc is the function signature used to dial TCP connections.
type DialFunc func(network, addr string, config *ssh.ClientConfig) (*ssh.Client, error)

// HostKeyCallback is called when Connect encounters a host key.
// Return nil to accept the key, or an error to reject it.
type HostKeyCallback func(hostname string, remote net.Addr, key ssh.PublicKey) error

// ErrUnknownHostKey is returned when Connect encounters a host key and no
// HostKeyCallback is set.
var ErrUnknownHostKey = errors.New("ssh: unknown host key (no callback set to verify)")

// Client implements the cli.SSHClient interface using golang.org/x/crypto/ssh.
type Client struct {
	mu              sync.Mutex
	client          *ssh.Client
	dial            DialFunc
	hostKeyCallback HostKeyCallback
}

// New creates a new SSH Client. Pass nil to use the default ssh.Dial.
func New(dial DialFunc) *Client {
	if dial == nil {
		dial = ssh.Dial
	}
	return &Client{dial: dial}
}

// SetHostKeyCallback sets the callback used by Connect to verify host
// keys. If not set, Connect rejects unknown keys.
func (c *Client) SetHostKeyCallback(cb HostKeyCallback) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hostKeyCallback = cb
}

// Connect establishes an SSH connection to the given host using key-based
// authentication. Root user connections are rejected before any network call.
func (c *Client) Connect(host []byte, user []byte, privateKey []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.client != nil {
		return ErrAlreadyConnected
	}

	userName := string(user)
	if userName == "root" {
		return ErrRootUser
	}

	signer, err := ssh.ParsePrivateKey(privateKey)
	if err != nil {
		return fmt.Errorf("ssh: parse private key: %w", err)
	}

	hostKeyCB := c.hostKeyCallback
	var sshHostKeyCB ssh.HostKeyCallback
	if hostKeyCB != nil {
		sshHostKeyCB = func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			return hostKeyCB(hostname, remote, key)
		}
	} else {
		sshHostKeyCB = func(_ string, _ net.Addr, _ ssh.PublicKey) error {
			return ErrUnknownHostKey
		}
	}

	config := &ssh.ClientConfig{
		User: userName,
		Auth: []ssh.AuthMethod{
			ssh.PublicKeys(signer),
		},
		HostKeyCallback: sshHostKeyCB,
		Timeout:         30 * time.Second,
	}

	conn, err := c.dial("tcp", string(host), config)
	if err != nil {
		return fmt.Errorf("ssh: dial %s: %w", string(host), err)
	}

	c.client = conn
	return nil
}

// ConnectWithFingerprint establishes an SSH connection and verifies the host
// key fingerprint against the expected value (SHA256 format).
func (c *Client) ConnectWithFingerprint(host []byte, user []byte, privateKey []byte, fingerprint []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.client != nil {
		return ErrAlreadyConnected
	}

	userName := string(user)
	if userName == "root" {
		return ErrRootUser
	}

	signer, err := ssh.ParsePrivateKey(privateKey)
	if err != nil {
		return fmt.Errorf("ssh: parse private key: %w", err)
	}

	expectedFP := string(fingerprint)
	config := &ssh.ClientConfig{
		User: userName,
		Auth: []ssh.AuthMethod{
			ssh.PublicKeys(signer),
		},
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			actual := ssh.FingerprintSHA256(key)
			if actual != expectedFP {
				return ErrFingerprintMismatch
			}
			return nil
		},
		Timeout: 30 * time.Second,
	}

	conn, err := c.dial("tcp", string(host), config)
	if err != nil {
		return fmt.Errorf("ssh: dial %s: %w", string(host), err)
	}

	c.client = conn
	return nil
}

// RunCommand executes a command on the remote host and returns its output.
func (c *Client) RunCommand(cmd []byte) ([]byte, error) {
	c.mu.Lock()
	cl := c.client
	c.mu.Unlock()

	if cl == nil {
		return nil, ErrNotConnected
	}

	session, err := cl.NewSession()
	if err != nil {
		return nil, fmt.Errorf("ssh: new session: %w", err)
	}
	defer session.Close()

	output, err := session.CombinedOutput(string(cmd))
	if err != nil {
		return output, fmt.Errorf("ssh: run command: %w", err)
	}
	return output, nil
}

// Upload sends a local file to the remote host using SCP protocol.
func (c *Client) Upload(localPath []byte, remotePath []byte) error {
	c.mu.Lock()
	cl := c.client
	c.mu.Unlock()

	if cl == nil {
		return ErrNotConnected
	}

	localFile, err := os.Open(string(localPath))
	if err != nil {
		return fmt.Errorf("ssh: open local file: %w", err)
	}
	defer localFile.Close()

	fi, err := localFile.Stat()
	if err != nil {
		return fmt.Errorf("ssh: stat local file: %w", err)
	}

	session, err := cl.NewSession()
	if err != nil {
		return fmt.Errorf("ssh: new session for upload: %w", err)
	}
	defer session.Close()

	go func() {
		w, _ := session.StdinPipe()
		defer w.Close()
		fmt.Fprintf(w, "C0644 %d %s\n", fi.Size(), remoteName(remotePath))
		io.Copy(w, localFile)
		fmt.Fprint(w, "\x00")
	}()

	err = session.Run("scp -t " + string(remotePath))
	if err != nil {
		return fmt.Errorf("ssh: scp upload: %w", err)
	}

	return nil
}

// Close closes the SSH connection.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.client == nil {
		return nil
	}

	err := c.client.Close()
	c.client = nil
	return err
}

// remoteName extracts the filename from a remote path.
func remoteName(path []byte) []byte {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[i+1:]
		}
	}
	return path
}
