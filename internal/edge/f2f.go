package edge

import (
	"encoding/hex"
	"errors"
	"sync"
)

var (
	// ErrFunctionNotFound indicates the target function was not found.
	ErrFunctionNotFound = errors.New("edge: function not found")
	// ErrCallerNotFound indicates the caller function was not found.
	ErrCallerNotFound = errors.New("edge: caller function not found")
)

// F2FRouter handles function-to-function calls by logical name.
type F2FRouter struct {
	mu          sync.RWMutex
	nameToID    map[string][16]byte
	idToName    map[[16]byte]string
	activeCalls map[[16]byte][16]byte
}

// NewF2FRouter creates an F2FRouter.
func NewF2FRouter() *F2FRouter {
	return &F2FRouter{nameToID: make(map[string][16]byte), idToName: make(map[[16]byte]string), activeCalls: make(map[[16]byte][16]byte)}
}

// Register adds a function to the identifier mapping.
func (f *F2FRouter) Register(logicalName string, funcID [16]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nameToID[logicalName] = funcID
	f.idToName[funcID] = logicalName
}

// Unregister removes a function from the mapping.
func (f *F2FRouter) Unregister(funcID [16]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name, ok := f.idToName[funcID]; ok {
		delete(f.nameToID, name)
		delete(f.idToName, funcID)
	}
}

// Resolve looks up a function ID by its logical name.
func (f *F2FRouter) Resolve(logicalName string) ([16]byte, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	id, ok := f.nameToID[logicalName]
	if !ok {
		return [16]byte{}, ErrFunctionNotFound
	}
	return id, nil
}

// ResolveName looks up a logical name by function ID.
func (f *F2FRouter) ResolveName(funcID [16]byte) (string, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	name, ok := f.idToName[funcID]
	if !ok {
		return "", ErrFunctionNotFound
	}
	return name, nil
}

// EnrichRequest adds function-to-function metadata to a request.
func (f *F2FRouter) EnrichRequest(req *Request, callerIDHex string) *Request {
	callerBytes, err := hex.DecodeString(callerIDHex)
	if err != nil || len(callerBytes) != 16 {
		return req
	}
	var callerID [16]byte
	copy(callerID[:], callerBytes)
	f.mu.RLock()
	_, callerOk := f.idToName[callerID]
	f.mu.RUnlock()
	if !callerOk {
		return req
	}
	req.CallerFunctionID = &callerID
	f.mu.Lock()
	f.activeCalls[req.MessageID] = callerID
	f.mu.Unlock()
	return req
}

// CompleteCall marks a call as complete, returning the caller function ID.
func (f *F2FRouter) CompleteCall(messageID [16]byte) ([16]byte, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	callerID, ok := f.activeCalls[messageID]
	if ok {
		delete(f.activeCalls, messageID)
	}
	return callerID, ok
}

// ActiveCallCount returns the number of in-flight calls.
func (f *F2FRouter) ActiveCallCount() int {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return len(f.activeCalls)
}

// FunctionCount returns the number of registered functions.
func (f *F2FRouter) FunctionCount() int { f.mu.RLock(); defer f.mu.RUnlock(); return len(f.nameToID) }
