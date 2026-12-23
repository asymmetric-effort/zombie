// Package gossip implements the gossip protocol for zombie-cfg. Changes
// are exchanged with 3 random hosts every second using gRPC (proto/cfg)
// for inter-host communication.
package gossip

import (
	"crypto/rand"
	"encoding/binary"
	"sync"
)

// Peer represents a remote host in the cluster.
type Peer struct {
	// ID uniquely identifies this host.
	ID [16]byte

	// Address is the gRPC address (host:port) for this peer.
	Address []byte
}

// PeerList manages the set of known peers.
type PeerList struct {
	mu    sync.Mutex
	peers map[[16]byte]*Peer
}

// NewPeerList creates an empty peer list.
func NewPeerList() *PeerList {
	return &PeerList{
		peers: make(map[[16]byte]*Peer),
	}
}

// Add adds or updates a peer.
func (pl *PeerList) Add(p Peer) {
	pl.mu.Lock()
	defer pl.mu.Unlock()

	cp := p
	cp.Address = copyBytes(p.Address)
	pl.peers[p.ID] = &cp
}

// Remove removes a peer by ID.
func (pl *PeerList) Remove(id [16]byte) {
	pl.mu.Lock()
	defer pl.mu.Unlock()
	delete(pl.peers, id)
}

// Get returns a peer by ID, or nil if not found.
func (pl *PeerList) Get(id [16]byte) *Peer {
	pl.mu.Lock()
	defer pl.mu.Unlock()

	p, ok := pl.peers[id]
	if !ok {
		return nil
	}
	cp := *p
	cp.Address = copyBytes(p.Address)
	return &cp
}

// All returns all known peers.
func (pl *PeerList) All() []Peer {
	pl.mu.Lock()
	defer pl.mu.Unlock()

	out := make([]Peer, 0, len(pl.peers))
	for _, p := range pl.peers {
		cp := *p
		cp.Address = copyBytes(p.Address)
		out = append(out, cp)
	}
	return out
}

// Len returns the number of known peers.
func (pl *PeerList) Len() int {
	pl.mu.Lock()
	defer pl.mu.Unlock()
	return len(pl.peers)
}

// RandomN selects up to n random peers from the list. If the list has
// fewer than n peers, all peers are returned.
func (pl *PeerList) RandomN(n int) []Peer {
	pl.mu.Lock()
	defer pl.mu.Unlock()

	all := make([]Peer, 0, len(pl.peers))
	for _, p := range pl.peers {
		cp := *p
		cp.Address = copyBytes(p.Address)
		all = append(all, cp)
	}

	if len(all) <= n {
		return all
	}

	// Fisher-Yates shuffle, pick first n.
	for i := len(all) - 1; i > 0; i-- {
		j := randIntn(i + 1)
		all[i], all[j] = all[j], all[i]
	}
	return all[:n]
}

// copyBytes returns a copy of the given byte slice.
func copyBytes(b []byte) []byte {
	if b == nil {
		return nil
	}
	cp := make([]byte, len(b))
	copy(cp, b)
	return cp
}

// randIntn returns a random int in [0, n).
func randIntn(n int) int {
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return int(binary.BigEndian.Uint64(buf[:]) % uint64(n))
}
