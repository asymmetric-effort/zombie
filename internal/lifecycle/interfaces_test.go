package lifecycle

import "testing"

func TestServiceStateString(t *testing.T) {
	tests := []struct {
		state ServiceState
		want  string
	}{
		{ServiceRunning, "running"},
		{ServiceDraining, "draining"},
		{ServiceStopped, "stopped"},
		{ServiceState(99), "unknown"},
	}
	for _, tt := range tests {
		if got := tt.state.String(); got != tt.want {
			t.Errorf("ServiceState(%d).String() = %q, want %q", tt.state, got, tt.want)
		}
	}
}

func TestServiceNameString(t *testing.T) {
	tests := []struct {
		name ServiceName
		want string
	}{
		{ServiceEdge, "zombie-edge"},
		{ServiceCron, "zombie-cron"},
		{ServiceZombied, "zombied"},
		{ServiceHub, "zombie-hub"},
		{ServiceCfg, "zombie-cfg"},
		{ServiceLogs, "zombie-logs"},
		{ServiceStats, "zombie-stats"},
		{ServiceName(99), "unknown"},
	}
	for _, tt := range tests {
		if got := tt.name.String(); got != tt.want {
			t.Errorf("ServiceName(%d).String() = %q, want %q", tt.name, got, tt.want)
		}
	}
}
