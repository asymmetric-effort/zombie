package ssh

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
)

var testKey []byte

func init() {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic("failed to generate test key: " + err.Error())
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		panic("failed to marshal private key: " + err.Error())
	}
	testKey = pem.EncodeToMemory(block)
}

func startTestSSHServer(t *testing.T) (string, func()) {
	t.Helper()
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{
		PublicKeyCallback: func(c ssh.ConnMetadata, pubKey ssh.PublicKey) (*ssh.Permissions, error) {
			return &ssh.Permissions{}, nil
		},
	}
	config.AddHostKey(hostSigner)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go handleTestConn(conn, config)
		}
	}()
	return listener.Addr().String(), func() { listener.Close(); <-done }
}

func handleTestConn(nConn net.Conn, config *ssh.ServerConfig) {
	sConn, chans, reqs, err := ssh.NewServerConn(nConn, config)
	if err != nil {
		nConn.Close()
		return
	}
	defer sConn.Close()
	go ssh.DiscardRequests(reqs)
	for newChannel := range chans {
		if newChannel.ChannelType() != "session" {
			newChannel.Reject(ssh.UnknownChannelType, "unknown")
			continue
		}
		channel, requests, err := newChannel.Accept()
		if err != nil {
			continue
		}
		go func(ch ssh.Channel, reqs <-chan *ssh.Request) {
			for req := range reqs {
				if req.Type == "exec" && len(req.Payload) > 4 {
					cmdLen := int(req.Payload[0])<<24 | int(req.Payload[1])<<16 | int(req.Payload[2])<<8 | int(req.Payload[3])
					exitCode := []byte{0, 0, 0, 0}
					if cmdLen <= len(req.Payload)-4 {
						cmd := req.Payload[4 : 4+cmdLen]
						if string(cmd) == "fail" {
							exitCode = []byte{0, 0, 0, 1}
						} else {
							ch.Write([]byte(fmt.Sprintf("executed: %s", cmd)))
						}
					}
					req.Reply(true, nil)
					ch.SendRequest("exit-status", false, exitCode)
					ch.CloseWrite()
					ch.Close()
					return
				}
				if req.WantReply {
					req.Reply(false, nil)
				}
			}
			ch.Close()
		}(channel, requests)
	}
}

func mockDialError(err error) DialFunc {
	return func(network, addr string, config *ssh.ClientConfig) (*ssh.Client, error) {
		return nil, err
	}
}

func TestNewDefault(t *testing.T) {
	c := New(nil)
	if c == nil || c.dial == nil {
		t.Fatal("New returned invalid client")
	}
}

func TestNewCustomDial(t *testing.T) {
	called := false
	c := New(func(network, addr string, config *ssh.ClientConfig) (*ssh.Client, error) {
		called = true
		return nil, errors.New("test")
	})
	_ = c.Connect([]byte("host:22"), []byte("user"), testKey)
	if !called {
		t.Error("custom dial was not called")
	}
}

func TestConnectRejectsRoot(t *testing.T) {
	c := New(mockDialError(nil))
	if err := c.Connect([]byte("h:22"), []byte("root"), testKey); !errors.Is(err, ErrRootUser) {
		t.Errorf("expected ErrRootUser, got %v", err)
	}
}

func TestConnectBadKey(t *testing.T) {
	c := New(mockDialError(nil))
	if err := c.Connect([]byte("h:22"), []byte("user"), []byte("bad")); err == nil {
		t.Error("expected error")
	}
}

func TestConnectDialError(t *testing.T) {
	c := New(mockDialError(errors.New("refused")))
	if err := c.Connect([]byte("h:22"), []byte("user"), testKey); err == nil {
		t.Error("expected error")
	}
}

func TestConnectAlreadyConnected(t *testing.T) {
	c := New(nil)
	c.client = &ssh.Client{}
	if err := c.Connect([]byte("h:22"), []byte("u"), testKey); !errors.Is(err, ErrAlreadyConnected) {
		t.Errorf("expected ErrAlreadyConnected, got %v", err)
	}
}

func TestFingerprintRejectsRoot(t *testing.T) {
	c := New(nil)
	if err := c.ConnectWithFingerprint([]byte("h:22"), []byte("root"), testKey, []byte("fp")); !errors.Is(err, ErrRootUser) {
		t.Errorf("expected ErrRootUser, got %v", err)
	}
}

func TestFingerprintBadKey(t *testing.T) {
	c := New(nil)
	if err := c.ConnectWithFingerprint([]byte("h:22"), []byte("u"), []byte("bad"), []byte("fp")); err == nil {
		t.Error("expected error")
	}
}

func TestFingerprintAlreadyConnected(t *testing.T) {
	c := New(nil)
	c.client = &ssh.Client{}
	if err := c.ConnectWithFingerprint([]byte("h:22"), []byte("u"), testKey, []byte("fp")); !errors.Is(err, ErrAlreadyConnected) {
		t.Errorf("expected ErrAlreadyConnected, got %v", err)
	}
}

func TestFingerprintDialError(t *testing.T) {
	c := New(mockDialError(errors.New("refused")))
	if err := c.ConnectWithFingerprint([]byte("h:22"), []byte("u"), testKey, []byte("fp")); err == nil {
		t.Error("expected error")
	}
}

func TestRunCommandNotConnected(t *testing.T) {
	c := New(nil)
	if _, err := c.RunCommand([]byte("ls")); !errors.Is(err, ErrNotConnected) {
		t.Errorf("expected ErrNotConnected, got %v", err)
	}
}

func TestUploadNotConnected(t *testing.T) {
	c := New(nil)
	if err := c.Upload([]byte("/f"), []byte("/f")); !errors.Is(err, ErrNotConnected) {
		t.Errorf("expected ErrNotConnected, got %v", err)
	}
}

func TestUploadBadLocalPath(t *testing.T) {
	c := New(nil)
	c.client = &ssh.Client{}
	if err := c.Upload([]byte("/nonexistent/xyz"), []byte("/f")); err == nil {
		t.Error("expected error")
	}
}

func TestCloseNilClient(t *testing.T) {
	c := New(nil)
	if err := c.Close(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRemoteName(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"/tmp/file.txt", "file.txt"},
		{"file.txt", "file.txt"},
		{"/a/b/c/d", "d"},
		{"/", ""},
	} {
		if got := string(remoteName([]byte(tt.in))); got != tt.want {
			t.Errorf("remoteName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// acceptAllKeys is a HostKeyCallback that accepts any host key (tests only).
func acceptAllKeys(_ string, _ net.Addr, _ ssh.PublicKey) error { return nil }

func TestConnectAndRunCommand(t *testing.T) {
	addr, cleanup := startTestSSHServer(t)
	defer cleanup()
	c := New(nil)
	c.SetHostKeyCallback(acceptAllKeys)
	if err := c.Connect([]byte(addr), []byte("user"), testKey); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	out, err := c.RunCommand([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "executed: hello" {
		t.Errorf("unexpected: %q", out)
	}
}

func TestConnectAndClose(t *testing.T) {
	addr, cleanup := startTestSSHServer(t)
	defer cleanup()
	c := New(nil)
	c.SetHostKeyCallback(acceptAllKeys)
	if err := c.Connect([]byte(addr), []byte("user"), testKey); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestFingerprintSuccess(t *testing.T) {
	addr, cleanup := startTestSSHServer(t)
	defer cleanup()
	var fp string
	c := New(nil)
	c.SetHostKeyCallback(func(_ string, _ net.Addr, k ssh.PublicKey) error {
		fp = ssh.FingerprintSHA256(k)
		return nil
	})
	if err := c.Connect([]byte(addr), []byte("user"), testKey); err != nil {
		t.Fatal(err)
	}
	c.Close()
	c2 := New(nil)
	if err := c2.ConnectWithFingerprint([]byte(addr), []byte("user"), testKey, []byte(fp)); err != nil {
		t.Fatal(err)
	}
	c2.Close()
}

func TestFingerprintMismatch(t *testing.T) {
	addr, cleanup := startTestSSHServer(t)
	defer cleanup()
	c := New(nil)
	if err := c.ConnectWithFingerprint([]byte(addr), []byte("user"), testKey, []byte("SHA256:wrong")); err == nil {
		t.Error("expected error")
	}
}

func TestUploadWithServer(t *testing.T) {
	addr, cleanup := startTestSSHServer(t)
	defer cleanup()
	c := New(nil)
	c.SetHostKeyCallback(acceptAllKeys)
	if err := c.Connect([]byte(addr), []byte("user"), testKey); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	dir := t.TempDir()
	p := filepath.Join(dir, "test.txt")
	os.WriteFile(p, []byte("hello"), 0o644)
	_ = c.Upload([]byte(p), []byte("/tmp/test.txt"))
}

func TestRunCommandExitError(t *testing.T) {
	addr, cleanup := startTestSSHServer(t)
	defer cleanup()
	c := New(nil)
	c.SetHostKeyCallback(acceptAllKeys)
	if err := c.Connect([]byte(addr), []byte("user"), testKey); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, err := c.RunCommand([]byte("fail"))
	if err == nil {
		t.Error("expected error for failed command")
	}
}

func TestRunCommandSessionError(t *testing.T) {
	addr, cleanup := startTestSSHServer(t)
	defer cleanup()
	c := New(nil)
	c.SetHostKeyCallback(acceptAllKeys)
	if err := c.Connect([]byte(addr), []byte("user"), testKey); err != nil {
		t.Fatal(err)
	}
	c.client.Close()
	if _, err := c.RunCommand([]byte("test")); err == nil {
		t.Error("expected error")
	}
}

func TestUploadSessionError(t *testing.T) {
	addr, cleanup := startTestSSHServer(t)
	defer cleanup()
	c := New(nil)
	c.SetHostKeyCallback(acceptAllKeys)
	if err := c.Connect([]byte(addr), []byte("user"), testKey); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "test.txt")
	os.WriteFile(p, []byte("hello"), 0o644)
	c.client.Close()
	if err := c.Upload([]byte(p), []byte("/tmp/test.txt")); err == nil {
		t.Error("expected error")
	}
}
