package hub

import (
	"crypto/sha256"
	"testing"
)

// TestVersionTrackerQuorumSwitch verifies that a version becomes active
// when quorum is reached.
func TestVersionTrackerQuorumSwitch(t *testing.T) {
	vt := NewVersionTracker(3)

	name := []byte("myFunc")
	hash := sha256.Sum256([]byte("v1"))

	// Not active before quorum.
	vt.RecordVersion(name, hash, []byte("host-1"))
	vt.RecordVersion(name, hash, []byte("host-2"))
	if vt.IsActive(name, hash) {
		t.Error("should not be active before quorum")
	}

	// Reaches quorum.
	vt.RecordVersion(name, hash, []byte("host-3"))
	if !vt.IsActive(name, hash) {
		t.Error("should be active after quorum")
	}

	activeHash, ok := vt.ActiveVersion(name)
	if !ok || activeHash != hash {
		t.Error("ActiveVersion mismatch")
	}
}

// TestVersionTrackerNewVersionSupersedesOld verifies that a new version
// reaching quorum supersedes the old.
func TestVersionTrackerNewVersionSupersedesOld(t *testing.T) {
	vt := NewVersionTracker(2)

	name := []byte("myFunc")
	h1 := sha256.Sum256([]byte("v1"))
	h2 := sha256.Sum256([]byte("v2"))

	// v1 reaches quorum.
	vt.RecordVersion(name, h1, []byte("host-1"))
	vt.RecordVersion(name, h1, []byte("host-2"))
	if !vt.IsActive(name, h1) {
		t.Error("v1 should be active")
	}

	// v2 reaches quorum.
	vt.RecordVersion(name, h2, []byte("host-1"))
	vt.RecordVersion(name, h2, []byte("host-2"))
	if !vt.IsActive(name, h2) {
		t.Error("v2 should be active")
	}
	if vt.IsActive(name, h1) {
		t.Error("v1 should no longer be active")
	}

	// Check old version is superseded.
	versions := vt.VersionsFor(name)
	for _, v := range versions {
		if v.Hash == h1 && v.State != VersionSuperseded {
			t.Errorf("v1 state = %d, want %d (superseded)", v.State, VersionSuperseded)
		}
	}
}

// TestVersionTrackerPendingNotInvokable verifies that pending versions
// are not invokable.
func TestVersionTrackerPendingNotInvokable(t *testing.T) {
	vt := NewVersionTracker(3)

	name := []byte("fn")
	hash := sha256.Sum256([]byte("v1"))

	vt.RecordVersion(name, hash, []byte("host-1"))

	_, ok := vt.ActiveVersion(name)
	if ok {
		t.Error("no version should be active before quorum")
	}
}

// TestVersionTrackerHostsWithVersion verifies host listing.
func TestVersionTrackerHostsWithVersion(t *testing.T) {
	vt := NewVersionTracker(3)

	name := []byte("fn")
	hash := sha256.Sum256([]byte("v1"))

	vt.RecordVersion(name, hash, []byte("host-1"))
	vt.RecordVersion(name, hash, []byte("host-2"))

	hosts := vt.HostsWithVersion(name, hash)
	if len(hosts) != 2 {
		t.Fatalf("got %d hosts, want 2", len(hosts))
	}
}

// TestVersionTrackerAllLogicalNames verifies name listing.
func TestVersionTrackerAllLogicalNames(t *testing.T) {
	vt := NewVersionTracker(1)

	h1 := sha256.Sum256([]byte("a"))
	h2 := sha256.Sum256([]byte("b"))

	vt.RecordVersion([]byte("fn1"), h1, []byte("h1"))
	vt.RecordVersion([]byte("fn2"), h2, []byte("h1"))

	names := vt.AllLogicalNames()
	if len(names) != 2 {
		t.Fatalf("got %d names, want 2", len(names))
	}
}

// TestVersionTrackerSetQuorum verifies dynamic quorum changes.
func TestVersionTrackerSetQuorum(t *testing.T) {
	vt := NewVersionTracker(5)

	name := []byte("fn")
	hash := sha256.Sum256([]byte("v1"))

	vt.RecordVersion(name, hash, []byte("host-1"))
	vt.RecordVersion(name, hash, []byte("host-2"))
	vt.RecordVersion(name, hash, []byte("host-3"))

	if vt.IsActive(name, hash) {
		t.Error("should not be active with quorum=5")
	}

	// Lower quorum; version should now be active.
	vt.SetQuorum(3)
	if !vt.IsActive(name, hash) {
		t.Error("should be active after lowering quorum to 3")
	}
}

// TestVersionTrackerQuorum verifies Quorum() accessor.
func TestVersionTrackerQuorum(t *testing.T) {
	vt := NewVersionTracker(7)
	if vt.Quorum() != 7 {
		t.Errorf("Quorum() = %d, want 7", vt.Quorum())
	}
}

// TestVersionTrackerMinQuorum verifies minimum quorum of 1.
func TestVersionTrackerMinQuorum(t *testing.T) {
	vt := NewVersionTracker(0)
	if vt.Quorum() != 1 {
		t.Errorf("Quorum() = %d, want 1", vt.Quorum())
	}
}

// TestVersionTrackerDuplicateHostRecord verifies that recording the same
// host twice doesn't double-count.
func TestVersionTrackerDuplicateHostRecord(t *testing.T) {
	vt := NewVersionTracker(2)

	name := []byte("fn")
	hash := sha256.Sum256([]byte("v1"))

	vt.RecordVersion(name, hash, []byte("host-1"))
	vt.RecordVersion(name, hash, []byte("host-1"))

	hosts := vt.HostsWithVersion(name, hash)
	if len(hosts) != 1 {
		t.Fatalf("got %d hosts, want 1 (duplicate should not count)", len(hosts))
	}
	if vt.IsActive(name, hash) {
		t.Error("should not be active with only 1 unique host")
	}
}

// TestVersionTrackerHostsWithVersionMissing verifies nil for unknown version.
func TestVersionTrackerHostsWithVersionMissing(t *testing.T) {
	vt := NewVersionTracker(1)
	var hash [32]byte
	hosts := vt.HostsWithVersion([]byte("missing"), hash)
	if hosts != nil {
		t.Errorf("expected nil, got %v", hosts)
	}
}
