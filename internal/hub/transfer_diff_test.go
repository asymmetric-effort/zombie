package hub

import (
	"bytes"
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"

	hubpb "github.com/asymmetric-effort/zombie/proto/hub"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// TestTransferDiffApply verifies that a host that receives a diff stores the new
// binary, and that it rejects a diff that does not give the announced binary.
func TestTransferDiffApply(t *testing.T) {
	name := []byte("orders")
	base, target := []byte("version 1 of the binary"), []byte("version 2 of the binary")
	baseHash, targetHash, otherHash := sha256.Sum256(base), sha256.Sum256(target), sha256.Sum256([]byte("other"))
	diff, err := ComputeDiff(base, target)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name         string
		base, target [32]byte
		diff         []byte
		readOnly     bool
		want         codes.Code
	}{
		{"valid", baseHash, targetHash, diff, false, codes.OK},
		{"base missing", otherHash, targetHash, diff, false, codes.NotFound},
		{"damaged diff", baseHash, targetHash, []byte("damaged"), false, codes.InvalidArgument},
		{"wrong target", baseHash, otherHash, diff, false, codes.DataLoss},
		{"cannot store", baseHash, targetHash, diff, true, codes.Internal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			storage, err := NewStorage([]byte(dir))
			if err != nil {
				t.Fatal(err)
			}
			if err := storage.Store(name, name, base, baseHash); err != nil {
				t.Fatal(err)
			}
			if tt.readOnly {
				binaries := filepath.Join(dir, string(name))
				if err := os.Chmod(binaries, 0o500); err != nil {
					t.Fatal(err)
				}
				defer func() { _ = os.Chmod(binaries, 0o700) }()
			}
			replicator := NewGossipReplicator(storage, NewVersionTracker(1), nil, GossipConfig{})
			response, err := replicator.TransferDiff(context.Background(), &hubpb.DiffTransferRequest{
				FunctionId: name, BaseHash: tt.base[:], TargetHash: tt.target[:], Data: tt.diff,
			})
			if got := status.Code(err); got != tt.want {
				t.Fatalf("TransferDiff() = %v, want code %v", err, tt.want)
			}
			stored, err := storage.Load(name, tt.target)
			if tt.want != codes.OK {
				if err == nil {
					t.Error("the rejected binary is in the storage")
				}
				return
			}
			if err != nil || !bytes.Equal(stored, target) {
				t.Errorf("stored binary = %q, %v, want %q", stored, err, target)
			}
			if !bytes.Equal(response.GetTargetHash(), targetHash[:]) || !bytes.Equal(response.GetFunctionId(), name) {
				t.Errorf("response = %v", response)
			}
		})
	}
}
