package executor

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/pm6422/luix-scheduler/internal/auth"
	"github.com/pm6422/luix-scheduler/internal/config"
	"golang.org/x/crypto/ssh"
)

type multiKeySSHServer struct {
	host       string
	port       int
	ed25519FP  string
	ecdsa256FP string
	rsaFP      string
}

func startMultiKeySSHServer(t *testing.T) multiKeySSHServer {
	t.Helper()

	_, edPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate ed25519 key: %v", err)
	}
	edSigner, err := ssh.NewSignerFromKey(edPriv)
	if err != nil {
		t.Fatalf("new ed25519 signer: %v", err)
	}

	ecdsaPriv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ecdsa key: %v", err)
	}
	ecdsaSigner, err := ssh.NewSignerFromKey(ecdsaPriv)
	if err != nil {
		t.Fatalf("new ecdsa signer: %v", err)
	}

	rsaPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	rsaSigner, err := ssh.NewSignerFromKey(rsaPriv)
	if err != nil {
		t.Fatalf("new rsa signer: %v", err)
	}

	serverCfg := &ssh.ServerConfig{
		PasswordCallback: func(meta ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if meta.User() == "user" && string(pass) == "pass" {
				return nil, nil
			}
			return nil, errors.New("invalid credentials")
		},
	}
	// Intentionally register ECDSA first to mimic OpenSSH servers advertising multiple host keys.
	serverCfg.AddHostKey(ecdsaSigner)
	serverCfg.AddHostKey(rsaSigner)
	serverCfg.AddHostKey(edSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	done := make(chan struct{})
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})

	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sshConn, chans, reqs, err := ssh.NewServerConn(c, serverCfg)
				if err != nil {
					return
				}
				defer sshConn.Close()
				go ssh.DiscardRequests(reqs)
				for newChan := range chans {
					_ = newChan.Reject(ssh.Prohibited, "disabled in test")
				}
			}(conn)
		}
	}()

	tcpAddr := ln.Addr().(*net.TCPAddr)
	return multiKeySSHServer{
		host:       tcpAddr.IP.String(),
		port:       tcpAddr.Port,
		ed25519FP:  ComputeSHA256Fingerprint(edSigner.PublicKey()),
		ecdsa256FP: ComputeSHA256Fingerprint(ecdsaSigner.PublicKey()),
		rsaFP:      ComputeSHA256Fingerprint(rsaSigner.PublicKey()),
	}
}

func TestSSHSessionFactoryHostKeyNegotiationAndFallback(t *testing.T) {
	srv := startMultiKeySSHServer(t)
	factory := NewSSHSessionFactory(config.Config{})

	t.Run("unpinned dial prefers ed25519", func(t *testing.T) {
		client, fp, err := factory.Dial(srv.host, srv.port, "SSH_PASSWORD", auth.CredentialConfig{
			Username: "user",
			Password: "pass",
		}, 5*time.Second)
		if err != nil {
			t.Fatalf("Dial failed: %v", err)
		}
		defer client.Close()
		if fp != srv.ed25519FP {
			t.Fatalf("expected ed25519 fingerprint %s, got %s", srv.ed25519FP, fp)
		}
	})

	t.Run("pinned ed25519 succeeds", func(t *testing.T) {
		client, fp, err := factory.Dial(srv.host, srv.port, "SSH_PASSWORD", auth.CredentialConfig{
			Username:           "user",
			Password:           "pass",
			HostKeyFingerprint: srv.ed25519FP,
		}, 5*time.Second)
		if err != nil {
			t.Fatalf("Dial failed: %v", err)
		}
		defer client.Close()
		if fp != srv.ed25519FP {
			t.Fatalf("expected %s, got %s", srv.ed25519FP, fp)
		}
	})

	t.Run("pinned ecdsa-sha2-nistp256 succeeds via fallback", func(t *testing.T) {
		client, fp, err := factory.Dial(srv.host, srv.port, "SSH_PASSWORD", auth.CredentialConfig{
			Username:           "user",
			Password:           "pass",
			HostKeyFingerprint: srv.ecdsa256FP,
		}, 5*time.Second)
		if err != nil {
			t.Fatalf("Dial failed: %v", err)
		}
		defer client.Close()
		if fp != srv.ecdsa256FP {
			t.Fatalf("expected %s, got %s", srv.ecdsa256FP, fp)
		}
	})

	t.Run("pinned ssh-rsa succeeds via fallback", func(t *testing.T) {
		client, fp, err := factory.Dial(srv.host, srv.port, "SSH_PASSWORD", auth.CredentialConfig{
			Username:           "user",
			Password:           "pass",
			HostKeyFingerprint: srv.rsaFP,
		}, 5*time.Second)
		if err != nil {
			t.Fatalf("Dial failed: %v", err)
		}
		defer client.Close()
		if fp != srv.rsaFP {
			t.Fatalf("expected %s, got %s", srv.rsaFP, fp)
		}
	})

	t.Run("wrong pinned fingerprint fails with mismatch error", func(t *testing.T) {
		wrongFP := "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
		client, _, err := factory.Dial(srv.host, srv.port, "SSH_PASSWORD", auth.CredentialConfig{
			Username:           "user",
			Password:           "pass",
			HostKeyFingerprint: wrongFP,
		}, 5*time.Second)
		if client != nil {
			_ = client.Close()
			t.Fatal("expected error for wrong fingerprint, got client")
		}
		if err == nil || !strings.Contains(err.Error(), "SSH host key fingerprint mismatch!") {
			t.Fatalf("expected fingerprint mismatch error, got: %v", err)
		}
		if !strings.Contains(err.Error(), srv.ed25519FP) || !strings.Contains(err.Error(), srv.ecdsa256FP) || !strings.Contains(err.Error(), srv.rsaFP) {
			t.Fatalf("expected error to list observed host key fingerprints, got: %v", err)
		}
	})
}
