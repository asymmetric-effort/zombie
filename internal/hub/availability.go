package hub

// BinaryAvailability describes a binary's availability across the cluster.
type BinaryAvailability struct {
	// LogicalName is the function's logical name.
	LogicalName []byte
	// ActiveHash is the hash of the currently active version, if any.
	ActiveHash [32]byte
	// HasActive is true if there is an active version.
	HasActive bool
	// HostCount is the number of hosts that have the active version.
	HostCount int
	// Hosts lists the host IDs that have the active version.
	Hosts [][]byte
}

// AvailabilityReporter reports which hosts have which binaries. It is
// queried by zombie-edge and zombie-cron to determine where functions
// can be invoked.
type AvailabilityReporter struct {
	storage *Storage
	version *VersionTracker
}

// NewAvailabilityReporter creates a reporter backed by the given storage
// and version tracker.
func NewAvailabilityReporter(storage *Storage, vt *VersionTracker) *AvailabilityReporter {
	return &AvailabilityReporter{
		storage: storage,
		version: vt,
	}
}

// Report returns availability information for all known binaries.
func (ar *AvailabilityReporter) Report() []BinaryAvailability {
	names := ar.version.AllLogicalNames()
	out := make([]BinaryAvailability, 0, len(names))
	for _, name := range names {
		ba := BinaryAvailability{
			LogicalName: append([]byte(nil), name...),
		}
		activeHash, ok := ar.version.ActiveVersion(name)
		if ok {
			ba.ActiveHash = activeHash
			ba.HasActive = true
			hosts := ar.version.HostsWithVersion(name, activeHash)
			ba.HostCount = len(hosts)
			ba.Hosts = hosts
		}
		out = append(out, ba)
	}
	return out
}

// ReportForFunction returns availability for a specific function.
func (ar *AvailabilityReporter) ReportForFunction(logicalName []byte) BinaryAvailability {
	ba := BinaryAvailability{
		LogicalName: append([]byte(nil), logicalName...),
	}
	activeHash, ok := ar.version.ActiveVersion(logicalName)
	if ok {
		ba.ActiveHash = activeHash
		ba.HasActive = true
		hosts := ar.version.HostsWithVersion(logicalName, activeHash)
		ba.HostCount = len(hosts)
		ba.Hosts = hosts
	}
	return ba
}

// IsAvailable reports whether a function has an active version with at
// least one host.
func (ar *AvailabilityReporter) IsAvailable(logicalName []byte) bool {
	ba := ar.ReportForFunction(logicalName)
	return ba.HasActive && ba.HostCount > 0
}
