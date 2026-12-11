package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pb "example.edu/6cc545/cw1/api/files/v1"
	"example.edu/6cc545/cw1/internal/config"
	"example.edu/6cc545/cw1/internal/httpapi"
	"example.edu/6cc545/cw1/internal/membership"
	"example.edu/6cc545/cw1/internal/model"
	"example.edu/6cc545/cw1/internal/rpcfiles"
	"example.edu/6cc545/cw1/internal/security"
	"example.edu/6cc545/cw1/internal/state"
	"example.edu/6cc545/cw1/internal/storage"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

func writeReconcileTLSFixtures(t *testing.T) (
	nodeACert, nodeAKey, remoteCert, remoteKey, caPath string,
) {
	t.Helper()

	dir := t.TempDir()
	now := time.Now()

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	caTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "CW2 reconciliation test CA"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}

	caDER, err := x509.CreateCertificate(
		rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey,
	)
	if err != nil {
		t.Fatal(err)
	}

	caPath = filepath.Join(dir, "ca.crt")
	if err := os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Bytes: caDER,
	}), 0600); err != nil {
		t.Fatal(err)
	}

	writeNode := func(id string, serial int64, dnsNames []string) (string, string) {
		t.Helper()

		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}

		identityURI, err := url.Parse("spiffe://cw2.local/" + id)
		if err != nil {
			t.Fatal(err)
		}

		template := &x509.Certificate{
			SerialNumber: big.NewInt(serial),
			Subject:      pkix.Name{CommonName: id},
			DNSNames:     dnsNames,
			URIs:         []*url.URL{identityURI},
			NotBefore:    now.Add(-time.Hour),
			NotAfter:     now.Add(time.Hour),
			KeyUsage:     x509.KeyUsageDigitalSignature,
			ExtKeyUsage: []x509.ExtKeyUsage{
				x509.ExtKeyUsageServerAuth,
				x509.ExtKeyUsageClientAuth,
			},
		}

		certDER, err := x509.CreateCertificate(
			rand.Reader, template, caTemplate, &key.PublicKey, caKey,
		)
		if err != nil {
			t.Fatal(err)
		}

		certPath := filepath.Join(dir, id+".crt")
		if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{
			Type: "CERTIFICATE", Bytes: certDER,
		}), 0600); err != nil {
			t.Fatal(err)
		}

		keyDER, err := x509.MarshalECPrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}

		keyPath := filepath.Join(dir, id+".key")
		if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{
			Type: "EC PRIVATE KEY", Bytes: keyDER,
		}), 0600); err != nil {
			t.Fatal(err)
		}

		return certPath, keyPath
	}

	nodeACert, nodeAKey = writeNode("node-a", 2, []string{"node-a"})
	remoteCert, remoteKey = writeNode("localhost", 3, []string{"localhost"})

	return
}

func TestReconcileOnceDownloadsNewerRemoteVersion(t *testing.T) {
	ctx := context.Background()

	// Prepare the local node's recovered, versioned store.
	localStore, registry, table := newReconcileTestState(t, true, true)

	localContent := "local version one"
	localDigest := sha256.Sum256([]byte(localContent))

	localMetadata, err := localStore.PutLocalVersioned(
		ctx,
		"reconcile-test.txt",
		strings.NewReader(localContent),
		int64(len(localContent)),
		hex.EncodeToString(localDigest[:]),
	)
	if err != nil {
		t.Fatal(err)
	}

	// Prepare the remote node's recovered, versioned store.
	remoteStore, err := storage.New(t.TempDir(), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if err := remoteStore.EnableVersioning("node-b"); err != nil {
		t.Fatal(err)
	}
	if err := remoteStore.Recover(ctx); err != nil {
		t.Fatal(err)
	}

	remoteContent := "remote version two"
	remoteDigest := sha256.Sum256([]byte(remoteContent))
	remoteMetadata := storage.Metadata{
		Name:         "reconcile-test.txt",
		Size:         int64(len(remoteContent)),
		SHA256:       hex.EncodeToString(remoteDigest[:]),
		ModifiedUnix: time.Now().Unix(),
		Version:      2,
		WriterID:     "node-b",
	}

	if _, err := remoteStore.PutVersioned(
		ctx,
		remoteMetadata.Name,
		strings.NewReader(remoteContent),
		remoteMetadata,
	); err != nil {
		t.Fatalf("seed remote version: %v", err)
	}

	// Generate a shared test CA and node-specific certificates.
	nodeACert, nodeAKey, remoteCert, remoteKey, caPath :=
		writeReconcileTLSFixtures(t)

	// The remote HTTPS handler must recognise node-a as a registered peer.
	remoteRegistry := state.NewRegistry()
	if err := remoteRegistry.Add(model.Peer{
		ID:          "node-a",
		HTTPAddress: "https://node-a:9444",
		GRPCAddress: "node-a:9091",
		Status:      "online",
	}); err != nil {
		t.Fatal(err)
	}

	httpTLS, err := security.ServerTLS(remoteCert, remoteKey, caPath, true)
	if err != nil {
		t.Fatal(err)
	}

	httpServer := httptest.NewUnstartedServer(
		httpapi.PeerFiles(remoteStore, remoteRegistry, 1<<20),
	)
	httpServer.TLS = httpTLS
	httpServer.StartTLS()
	defer httpServer.Close()

	_, httpPort, err := net.SplitHostPort(httpServer.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	peerHTTPAddress := fmt.Sprintf("https://localhost:%s", httpPort)

	// Start the authenticated gRPC catalogue service on the remote node.
	grpcTLS, err := security.ServerTLS(remoteCert, remoteKey, caPath, true)
	if err != nil {
		t.Fatal(err)
	}

	grpcListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	validator := security.TokenValidator{
		Key:      []byte("01234567890123456789012345678901"),
		Issuer:   "cw2-test",
		Audience: "cw2-test-peers",
	}

	catalog, err := rpcfiles.NewStorageCatalog(remoteStore)
	if err != nil {
		t.Fatal(err)
	}

	grpcServer := grpc.NewServer(
		grpc.Creds(credentials.NewTLS(grpcTLS)),
		grpc.UnaryInterceptor(security.GRPCUnary(validator, "reader")),
		grpc.MaxRecvMsgSize(4096),
		grpc.MaxSendMsgSize(65536),
	)

	pb.RegisterFileServiceServer(grpcServer, &rpcfiles.Service{
		NodeID:              "localhost",
		Catalog:             catalog,
		RequirePeerIdentity: true,
	})

	grpcDone := make(chan struct{})
	go func() {
		defer close(grpcDone)
		_ = grpcServer.Serve(grpcListener)
	}()
	defer func() {
		grpcServer.Stop()
		_ = grpcListener.Close()
		<-grpcDone
	}()

	// Register the remote peer and accept its active membership announcement.
	peer := model.Peer{
		ID:          "localhost",
		HTTPAddress: peerHTTPAddress,
		GRPCAddress: grpcListener.Addr().String(),
		Status:      "online",
	}
	if err := registry.Add(peer); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	if err := table.Accept(membership.Announcement{
		ID:          peer.ID,
		Address:     peer.HTTPAddress,
		Incarnation: 1,
		Sequence:    1,
	}, peer.ID, now); err != nil {
		t.Fatalf("accept remote membership: %v", err)
	}

	// Reconciliation uses node-a's certificate to authenticate to both
	// the remote gRPC and HTTPS services.
	clientConfig := config.Config{
		ID:           "node-a",
		SecurityMode: "required",
		Timeout:      3 * time.Second,
		TLSCertFile:  nodeACert,
		TLSKeyFile:   nodeAKey,
		CAFile:       caPath,
	}

	if err := reconcileOnce(
		ctx,
		clientConfig,
		localStore,
		registry,
		table,
		validator,
	); err != nil {
		t.Fatalf("reconciliation failed: %v", err)
	}

	// Confirm that the remote version replaced the older local version.
	content, actualMetadata, err := localStore.Open("reconcile-test.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer content.Close()

	actualContent, err := io.ReadAll(content)
	if err != nil {
		t.Fatal(err)
	}

	if string(actualContent) != remoteContent {
		t.Fatalf("local content = %q, want %q", actualContent, remoteContent)
	}

	if actualMetadata.Version != remoteMetadata.Version ||
		actualMetadata.WriterID != remoteMetadata.WriterID ||
		actualMetadata.SHA256 != remoteMetadata.SHA256 {
		t.Fatalf(
			"local metadata = %+v, want remote metadata %+v",
			actualMetadata,
			remoteMetadata,
		)
	}

	if actualMetadata.Version <= localMetadata.Version {
		t.Fatalf(
			"reconciled version %d did not exceed original local version %d",
			actualMetadata.Version,
			localMetadata.Version,
		)
	}
}
