package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var errMock = errors.New("mock error")

// --- Mock implementations ---

type mockSSH struct {
	connectErr error
	runOut     []byte
	runErr     error
	uploadErr  error
	closed     bool
}

func (m *mockSSH) Connect(host, user, fp []byte) error   { return m.connectErr }
func (m *mockSSH) RunCommand(cmd []byte) ([]byte, error) { return m.runOut, m.runErr }
func (m *mockSSH) Upload(local, remote []byte) error     { return m.uploadErr }
func (m *mockSSH) Close() error                          { m.closed = true; return nil }

type mockSSHMulti struct {
	outputs [][]byte
	errs    []error
	idx     int
	closed  bool
}

func (m *mockSSHMulti) Connect(host, user, fp []byte) error { return nil }
func (m *mockSSHMulti) RunCommand(cmd []byte) ([]byte, error) {
	i := m.idx
	m.idx++
	var out []byte
	var err error
	if i < len(m.outputs) {
		out = m.outputs[i]
	}
	if i < len(m.errs) {
		err = m.errs[i]
	}
	return out, err
}
func (m *mockSSHMulti) Upload(local, remote []byte) error { return nil }
func (m *mockSSHMulti) Close() error                      { m.closed = true; return nil }

type mockCIS struct {
	hardenErr, repairErr error
	verifyOK             bool
	verifyErr            error
}

func (m *mockCIS) Harden(ssh SSHClient) error         { return m.hardenErr }
func (m *mockCIS) Verify(ssh SSHClient) (bool, error) { return m.verifyOK, m.verifyErr }
func (m *mockCIS) Repair(ssh SSHClient) error         { return m.repairErr }

type mockTimeSync struct {
	osOut      []byte
	osErr      error
	installErr error
	verifyOK   bool
	verifyErr  error
}

func (m *mockTimeSync) DetectOS(ssh SSHClient) ([]byte, error) { return m.osOut, m.osErr }
func (m *mockTimeSync) Install(ssh SSHClient, os []byte) error { return m.installErr }
func (m *mockTimeSync) Verify(ssh SSHClient) (bool, error)     { return m.verifyOK, m.verifyErr }

type mockCluster struct {
	version                                  []byte
	versionErr                               error
	health                                   []ServiceHealth
	healthErr                                error
	applyErr                                 error
	rollbackErr                              error
	history                                  []ApplyRecord
	historyErr                               error
	lockErr, unlockErr, fLockErr, fUnlockErr error
	lockedRes                                bool
	lockedErr                                error
	fLockedRes                               bool
	fLockedErr                               error
	setSecErr                                error
	getSecVal                                []byte
	getSecErr                                error
	backupData                               []byte
	backupErr                                error
	restoreErr                               error
	joinErr                                  error
	waitErr                                  error
	tombstoned                               [][]byte
	tombstoneErr                             error
	missingSecrets                           [][]byte
	missingSecretsErr                        error
	closeErr                                 error
}

func (m *mockCluster) Connect(h, c, k []byte) error       { return nil }
func (m *mockCluster) GetClusterVersion() ([]byte, error) { return m.version, m.versionErr }
func (m *mockCluster) GetHealthStatus(h []byte) ([]ServiceHealth, error) {
	return m.health, m.healthErr
}
func (m *mockCluster) ApplyChanges(c []Change) error           { return m.applyErr }
func (m *mockCluster) Rollback() error                         { return m.rollbackErr }
func (m *mockCluster) GetApplyHistory() ([]ApplyRecord, error) { return m.history, m.historyErr }
func (m *mockCluster) Lock() error                             { return m.lockErr }
func (m *mockCluster) Unlock() error                           { return m.unlockErr }
func (m *mockCluster) FunctionLock() error                     { return m.fLockErr }
func (m *mockCluster) FunctionUnlock() error                   { return m.fUnlockErr }
func (m *mockCluster) IsLocked() (bool, error)                 { return m.lockedRes, m.lockedErr }
func (m *mockCluster) IsFunctionLocked() (bool, error)         { return m.fLockedRes, m.fLockedErr }
func (m *mockCluster) SetSecret(t, n, v []byte, e bool) error  { return m.setSecErr }
func (m *mockCluster) GetSecret(t, n []byte) ([]byte, error)   { return m.getSecVal, m.getSecErr }
func (m *mockCluster) Backup(k []byte) ([]byte, error)         { return m.backupData, m.backupErr }
func (m *mockCluster) Restore(sk, ed []byte) error             { return m.restoreErr }
func (m *mockCluster) JoinHost(h, c []byte) error              { return m.joinErr }
func (m *mockCluster) WaitHealthy() error                      { return m.waitErr }
func (m *mockCluster) CheckTombstones(hosts [][]byte) ([][]byte, error) {
	return m.tombstoned, m.tombstoneErr
}
func (m *mockCluster) CheckSecrets(functions [][]byte) ([][]byte, error) {
	return m.missingSecrets, m.missingSecretsErr
}
func (m *mockCluster) Close() error { return m.closeErr }

type mockGPG struct {
	keyData, sessData []byte
	keyErr, sessErr   error
	zeroized          bool
}

func (m *mockGPG) ExportPublicKey(id []byte) ([]byte, error)  { return m.keyData, m.keyErr }
func (m *mockGPG) ExtractSessionKey(d []byte) ([]byte, error) { return m.sessData, m.sessErr }
func (m *mockGPG) Zeroize(d []byte) {
	m.zeroized = true
	for i := range d {
		d[i] = 0
	}
}

type mockSigning struct {
	skData, ckData, certData []byte
	skErr, ckErr, certErr    error
	loadErr                  error
}

func (m *mockSigning) CreateSigningKey() ([]byte, error) { return m.skData, m.skErr }
func (m *mockSigning) CreateClusterKey() ([]byte, error) { return m.ckData, m.ckErr }
func (m *mockSigning) SignCertificate(csr []byte, d int) ([]byte, error) {
	return m.certData, m.certErr
}
func (m *mockSigning) LoadSigningKey(p []byte) error { return m.loadErr }

type mockSystemd struct {
	installErr, startErr, stopErr, enableErr error
	activeOK                                 bool
	activeErr                                error
}

func (m *mockSystemd) InstallUnit(s SSHClient, u []byte) error      { return m.installErr }
func (m *mockSystemd) StartUnit(s SSHClient, u []byte) error        { return m.startErr }
func (m *mockSystemd) StopUnit(s SSHClient, u []byte) error         { return m.stopErr }
func (m *mockSystemd) EnableUnit(s SSHClient, u []byte) error       { return m.enableErr }
func (m *mockSystemd) IsActive(s SSHClient, u []byte) (bool, error) { return m.activeOK, m.activeErr }

type mockLint struct{ err error }

func (m *mockLint) Run() error { return m.err }

type mockBuild struct {
	funcData, mainData, callsData []byte
	funcErr, mainErr, callsErr    error
}

func (m *mockBuild) BuildFunction(n, s, e, p []byte) ([]byte, error) { return m.funcData, m.funcErr }
func (m *mockBuild) GenerateMain(n, e []byte) ([]byte, error)        { return m.mainData, m.mainErr }
func (m *mockBuild) GenerateTypedCalls(p []byte) ([]byte, error)     { return m.callsData, m.callsErr }

type mockTestR struct{ unitErr, e2eErr error }

func (m *mockTestR) RunUnit() error { return m.unitErr }
func (m *mockTestR) RunE2E() error  { return m.e2eErr }

type mockLocalEnv struct{ startErr, stopErr, resetErr, logsErr error }

func (m *mockLocalEnv) Start() error                   { return m.startErr }
func (m *mockLocalEnv) Stop() error                    { return m.stopErr }
func (m *mockLocalEnv) Reset() error                   { return m.resetErr }
func (m *mockLocalEnv) Logs(f bool, w io.Writer) error { return m.logsErr }

type mockYAML struct {
	config *ClusterConfig
	err    error
}

func (m *mockYAML) Parse(p []byte) (*ClusterConfig, error) { return m.config, m.err }

type errReader struct{}

func (e *errReader) Read(p []byte) (int, error) { return 0, errors.New("read error") }

func newDeps() (*Deps, *bytes.Buffer, *bytes.Buffer) {
	out, err := &bytes.Buffer{}, &bytes.Buffer{}
	return &Deps{
		SSH: &mockSSH{}, CIS: &mockCIS{verifyOK: true},
		TimeSync:   &mockTimeSync{osOut: []byte("rhel"), verifyOK: true},
		Cluster:    &mockCluster{version: []byte("v1")},
		GPG:        &mockGPG{keyData: []byte("key"), sessData: []byte("sess")},
		SigningKey: &mockSigning{skData: []byte("sk"), ckData: []byte("ck"), certData: []byte("cert")},
		Systemd:    &mockSystemd{}, Lint: &mockLint{},
		Build: &mockBuild{mainData: []byte("m"), funcData: []byte("b")},
		Test:  &mockTestR{}, LocalEnv: &mockLocalEnv{},
		YAML: &mockYAML{config: &ClusterConfig{
			Version: []byte("1"), Platform: PlatformConfig{ZombieVersion: []byte("0.1.0")},
			Functions: []FunctionConfig{{Name: []byte("sendReceipt"), Source: []byte("./fn"), EntryPoint: []byte("Run")}},
		}},
		Stdout: out, Stderr: err, Stdin: bytes.NewReader([]byte("secret\n")),
	}, out, err
}

func healthy(n int) []ServiceHealth {
	names := []string{"zombie-edge", "zombie-cron", "zombie-cfg", "zombie-hub", "zombie-logs", "zombie-stats", "zombied"}
	r := make([]ServiceHealth, n)
	for i := 0; i < n; i++ {
		nm := "unknown"
		if i < len(names) {
			nm = names[i]
		}
		r[i] = ServiceHealth{Name: []byte(nm), Healthy: true}
	}
	return r
}

// === Root tests ===

func TestNewRootCmd(t *testing.T) {
	d, _, _ := newDeps()
	cmd := NewRootCmd(d)
	if cmd.Use != "zombie" {
		t.Fatalf("got %s", cmd.Use)
	}
	expected := map[string]bool{"init": true, "join": true, "plan": true, "apply": true,
		"lock": true, "unlock": true, "function": true, "secret": true,
		"backup": true, "restore": true, "dev": true}
	for _, c := range cmd.Commands() {
		p := strings.Fields(c.Use)[0]
		delete(expected, p)
	}
	for k := range expected {
		t.Errorf("missing: %s", k)
	}
}

func TestHelp(t *testing.T) {
	d, out, _ := newDeps()
	cmd := NewRootCmd(d)
	cmd.SetOut(out)
	cmd.SetArgs([]string{"help"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

func TestHelpInit(t *testing.T) {
	d, out, _ := newDeps()
	cmd := NewRootCmd(d)
	cmd.SetOut(out)
	cmd.SetArgs([]string{"help", "init"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

// === Init tests ===

func TestInitSuccess(t *testing.T) {
	d, out, _ := newDeps()
	if err := runInit(d, []byte("10.0.0.1"), nil, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Cluster initialized") {
		t.Error("missing message")
	}
}

func TestInitEmptyIP(t *testing.T) {
	d, _, _ := newDeps()
	if err := runInit(d, []byte(""), nil, nil); !errors.Is(err, ErrInitNoIP) {
		t.Fatal(err)
	}
}

func TestInitSSHFail(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).connectErr = errMock
	if err := runInit(d, []byte("1"), nil, nil); err == nil {
		t.Fatal(err)
	}
}

func TestInitDetectOSFail(t *testing.T) {
	d, _, _ := newDeps()
	d.TimeSync.(*mockTimeSync).osErr = errMock
	if err := runInit(d, []byte("1"), nil, nil); !errors.Is(err, ErrInitTimeSync) {
		t.Fatal(err)
	}
}

func TestInitInstallFail(t *testing.T) {
	d, _, _ := newDeps()
	d.TimeSync.(*mockTimeSync).installErr = errMock
	if err := runInit(d, []byte("1"), nil, nil); !errors.Is(err, ErrInitTimeSync) {
		t.Fatal(err)
	}
}

func TestInitHardenFail(t *testing.T) {
	d, _, _ := newDeps()
	d.CIS.(*mockCIS).hardenErr = errMock
	if err := runInit(d, []byte("1"), nil, nil); !errors.Is(err, ErrInitHarden) {
		t.Fatal(err)
	}
}

func TestInitSignKeyFail(t *testing.T) {
	d, _, _ := newDeps()
	d.SigningKey.(*mockSigning).skErr = errMock
	if err := runInit(d, []byte("1"), nil, nil); !errors.Is(err, ErrInitSigningKey) {
		t.Fatal(err)
	}
}

func TestInitClusterKeyFail(t *testing.T) {
	d, _, _ := newDeps()
	d.SigningKey.(*mockSigning).ckErr = errMock
	if err := runInit(d, []byte("1"), nil, nil); !errors.Is(err, ErrInitClusterKey) {
		t.Fatal(err)
	}
}

func TestInitCmd(t *testing.T) {
	d, _, _ := newDeps()
	cmd := NewRootCmd(d)
	cmd.SetArgs([]string{"init", "10.0.0.1", "--fingerprint", "abc"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

// === Join tests ===

func TestJoinSuccess(t *testing.T) {
	d, out, _ := newDeps()
	d.SSH.(*mockSSH).runOut = []byte("ok")
	d.Cluster.(*mockCluster).health = healthy(7)
	if err := runJoin(d, []byte("10.0.0.1"), nil, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "bitten by a zombie") {
		t.Error("missing message")
	}
}

func TestJoinEmptyIP(t *testing.T) {
	d, _, _ := newDeps()
	if !errors.Is(runJoin(d, nil, nil, nil), ErrJoinNoIP) {
		t.Fatal("expected ErrJoinNoIP")
	}
}

func TestJoinSSHFail(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).connectErr = errMock
	if runJoin(d, []byte("1"), nil, nil) == nil {
		t.Fatal("expected error")
	}
}

func TestJoinDetectOSFail(t *testing.T) {
	d, _, _ := newDeps()
	d.TimeSync.(*mockTimeSync).osErr = errMock
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinTimeSync) {
		t.Fatal("wrong error")
	}
}

func TestJoinInstallFail(t *testing.T) {
	d, _, _ := newDeps()
	d.TimeSync.(*mockTimeSync).installErr = errMock
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinTimeSync) {
		t.Fatal("wrong error")
	}
}

func TestJoinVerifyErr(t *testing.T) {
	d, _, _ := newDeps()
	d.TimeSync.(*mockTimeSync).verifyErr = errMock
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinTimeSyncVerify) {
		t.Fatal("wrong error")
	}
}

func TestJoinNotSynced(t *testing.T) {
	d, _, _ := newDeps()
	d.TimeSync.(*mockTimeSync).verifyOK = false
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinTimeSyncVerify) {
		t.Fatal("wrong error")
	}
}

func TestJoinHardenFail(t *testing.T) {
	d, _, _ := newDeps()
	d.CIS.(*mockCIS).hardenErr = errMock
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinHarden) {
		t.Fatal("wrong error")
	}
}

func TestJoinCgroupFail(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).runOut = []byte("no")
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinCgroupV2) {
		t.Fatal("wrong error")
	}
}

func TestJoinCgroupErr(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).runErr = errMock
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinCgroupV2) {
		t.Fatal("wrong error")
	}
}

func TestJoinUserNSZero(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH = &mockSSHMulti{outputs: [][]byte{[]byte("ok"), []byte("0")}}
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinUserNS) {
		t.Fatal("wrong error")
	}
}

func TestJoinUserNSErr(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH = &mockSSHMulti{outputs: [][]byte{[]byte("ok")}, errs: []error{nil, errMock}}
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinUserNS) {
		t.Fatal("wrong error")
	}
}

func TestJoinCertFail(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).runOut = []byte("ok")
	d.SigningKey.(*mockSigning).certErr = errMock
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinCert) {
		t.Fatal("wrong error")
	}
}

func TestJoinUploadFail(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).runOut = []byte("ok")
	d.SSH.(*mockSSH).uploadErr = errMock
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinCert) {
		t.Fatal("wrong error")
	}
}

func TestJoinEnableFail(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).runOut = []byte("ok")
	d.Systemd.(*mockSystemd).enableErr = errMock
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinSystemd) {
		t.Fatal("wrong error")
	}
}

func TestJoinStartFail(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).runOut = []byte("ok")
	d.Systemd.(*mockSystemd).startErr = errMock
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinSystemd) {
		t.Fatal("wrong error")
	}
}

func TestJoinClusterFail(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).runOut = []byte("ok")
	d.Cluster.(*mockCluster).joinErr = errMock
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinCluster) {
		t.Fatal("wrong error")
	}
}

func TestJoinHealthErr(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).runOut = []byte("ok")
	d.Cluster.(*mockCluster).healthErr = errMock
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinHealth) {
		t.Fatal("wrong error")
	}
}

func TestJoinTooFew(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).runOut = []byte("ok")
	d.Cluster.(*mockCluster).health = healthy(3)
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinHealth) {
		t.Fatal("wrong error")
	}
}

func TestJoinUnhealthy(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).runOut = []byte("ok")
	h := healthy(7)
	h[2].Healthy = false
	h[2].Message = []byte("fail")
	d.Cluster.(*mockCluster).health = h
	if !errors.Is(runJoin(d, []byte("1"), nil, nil), ErrJoinHealth) {
		t.Fatal("wrong error")
	}
}

func TestJoinCmd(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).runOut = []byte("ok")
	d.Cluster.(*mockCluster).health = healthy(7)
	cmd := NewRootCmd(d)
	cmd.SetArgs([]string{"join", "10.0.0.1", "--fingerprint", "fp"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

func TestConstants(t *testing.T) {
	if CertValidityDays != 3650 {
		t.Fatal("wrong")
	}
	if RequiredServiceCount != 7 {
		t.Fatal("wrong")
	}
}

// === Plan tests ===

func TestPlanSuccess(t *testing.T) {
	d, out, _ := newDeps()
	if err := runPlan(d, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "planned") {
		t.Error("missing output")
	}
}

func TestPlanNoChanges(t *testing.T) {
	d, out, _ := newDeps()
	d.YAML.(*mockYAML).config = &ClusterConfig{Version: []byte("1"), Platform: PlatformConfig{ZombieVersion: []byte("0.1.0")}}
	if err := runPlan(d, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No changes") {
		t.Error("missing output")
	}
}

func TestPlanLintFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Lint.(*mockLint).err = errMock
	if !errors.Is(runPlan(d, false), ErrPlanLint) {
		t.Fatal("wrong error")
	}
}

func TestPlanYAMLFail(t *testing.T) {
	d, _, _ := newDeps()
	d.YAML.(*mockYAML).err = errMock
	if !errors.Is(runPlan(d, false), ErrPlanCluster) {
		t.Fatal("wrong error")
	}
}

func TestPlanVersionFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).versionErr = errMock
	if !errors.Is(runPlan(d, false), ErrPlanCluster) {
		t.Fatal("wrong error")
	}
}

func TestPlanForce(t *testing.T) {
	d, _, _ := newDeps()
	if err := runPlan(d, true); err != nil {
		t.Fatal(err)
	}
}

func TestPlanCmd(t *testing.T) {
	d, _, _ := newDeps()
	cmd := NewRootCmd(d)
	cmd.SetArgs([]string{"plan", "--force"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

func TestComputeConfigHash(t *testing.T) {
	c := &ClusterConfig{
		Version: []byte("1"), Platform: PlatformConfig{ZombieVersion: []byte("v"), Hosts: []HostConfig{{IP: []byte("1")}}},
		Functions: []FunctionConfig{{Name: []byte("fn"), Source: []byte("s")}},
	}
	h := computeConfigHash(c)
	if len(h) != 32 {
		t.Fatal("bad hash length")
	}
}

func TestCompareConfigs(t *testing.T) {
	c := &ClusterConfig{Functions: []FunctionConfig{{Name: []byte("fn1")}}}
	ch := compareConfigs(c, nil, false)
	if len(ch) != 1 {
		t.Fatal("wrong count")
	}
}

func TestWritePlanFile(t *testing.T) {
	d, out, _ := newDeps()
	if err := writePlanFile(d, &PlanFile{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Plan file") {
		t.Error("missing output")
	}
}

// === Apply tests ===

func TestApplySuccess(t *testing.T) {
	d, out, _ := newDeps()
	d.Cluster.(*mockCluster).version = computeConfigHash(d.YAML.(*mockYAML).config)
	if err := runApply(d, nil, false, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Apply complete") {
		t.Error("missing output")
	}
}

func TestApplyWithPlan(t *testing.T) {
	d, _, _ := newDeps()
	hash := []byte("plan-hash")
	d.Cluster.(*mockCluster).version = hash
	oldLoader := loadPlanFileFunc
	defer func() { loadPlanFileFunc = oldLoader }()
	loadPlanFileFunc = func(path []byte) (*PlanFile, error) {
		return &PlanFile{ClusterHash: hash}, nil
	}
	if err := runApply(d, []byte("p.yaml"), false, false); err != nil {
		t.Fatal(err)
	}
}

func TestApplyYAMLFail(t *testing.T) {
	d, _, _ := newDeps()
	d.YAML.(*mockYAML).err = errMock
	if runApply(d, nil, false, false) == nil {
		t.Fatal("expected error")
	}
}

func TestApplyLintFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Lint.(*mockLint).err = errMock
	if runApply(d, nil, false, false) == nil {
		t.Fatal("expected error")
	}
}

func TestApplyVersionFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).versionErr = errMock
	if runApply(d, nil, false, false) == nil {
		t.Fatal("expected error")
	}
}

func TestApplyConflict(t *testing.T) {
	d, _, _ := newDeps()
	p := &PlanFile{ClusterHash: []byte("old")}
	d.Cluster.(*mockCluster).version = []byte("new")
	if !errors.Is(preApplyChecks(d, p, false, false), ErrApplyConflict) {
		t.Fatal("wrong error")
	}
}

func TestApplyRemovalNoForce(t *testing.T) {
	d, _, _ := newDeps()
	h := []byte("h")
	d.Cluster.(*mockCluster).version = h
	p := &PlanFile{Changes: []Change{{Type: []byte("remove")}}, ClusterHash: h}
	if !errors.Is(preApplyChecks(d, p, false, false), ErrApplyRemovalRequiresForce) {
		t.Fatal("wrong error")
	}
}

func TestApplyRemovalForce(t *testing.T) {
	d, _, _ := newDeps()
	h := []byte("h")
	d.Cluster.(*mockCluster).version = h
	p := &PlanFile{Changes: []Change{{Type: []byte("remove")}}, ClusterHash: h}
	if err := preApplyChecks(d, p, true, false); err != nil {
		t.Fatal(err)
	}
}

func TestApplyCISVerifyFail(t *testing.T) {
	d, _, _ := newDeps()
	d.CIS.(*mockCIS).verifyErr = errMock
	d.Cluster.(*mockCluster).version = computeConfigHash(d.YAML.(*mockYAML).config)
	if !errors.Is(runApply(d, nil, false, false), ErrApplyCIS) {
		t.Fatal("wrong error")
	}
}

func TestApplyCISRepairFail(t *testing.T) {
	d, _, _ := newDeps()
	d.CIS.(*mockCIS).verifyOK = false
	d.CIS.(*mockCIS).repairErr = errMock
	d.Cluster.(*mockCluster).version = computeConfigHash(d.YAML.(*mockYAML).config)
	if !errors.Is(runApply(d, nil, false, false), ErrApplyCIS) {
		t.Fatal("wrong error")
	}
}

func TestApplyCISRepairOK(t *testing.T) {
	d, _, _ := newDeps()
	d.CIS.(*mockCIS).verifyOK = false
	d.Cluster.(*mockCluster).version = computeConfigHash(d.YAML.(*mockYAML).config)
	if err := runApply(d, nil, false, false); err != nil {
		t.Fatal(err)
	}
}

func TestApplyOtherChangesFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).version = computeConfigHash(d.YAML.(*mockYAML).config)
	d.Cluster.(*mockCluster).applyErr = errMock
	if !errors.Is(runApply(d, nil, false, false), ErrApplyRollback) {
		t.Fatal("wrong error")
	}
}

func TestApplyFunctionLock(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).version = computeConfigHash(d.YAML.(*mockYAML).config)
	if err := runApply(d, nil, false, true); err != nil {
		t.Fatal(err)
	}
}

func TestApplyFunctionLockFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).version = computeConfigHash(d.YAML.(*mockYAML).config)
	d.Cluster.(*mockCluster).fLockErr = errMock
	if runApply(d, nil, false, true) == nil {
		t.Fatal("expected error")
	}
}

func TestApplyCmd(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).version = computeConfigHash(d.YAML.(*mockYAML).config)
	cmd := NewRootCmd(d)
	cmd.SetArgs([]string{"apply", "--force", "--function-lock"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

func TestApplyPlanCmd(t *testing.T) {
	d, _, _ := newDeps()
	hash := []byte("cmd-hash")
	d.Cluster.(*mockCluster).version = hash
	oldLoader := loadPlanFileFunc
	defer func() { loadPlanFileFunc = oldLoader }()
	loadPlanFileFunc = func(path []byte) (*PlanFile, error) {
		return &PlanFile{ClusterHash: hash}, nil
	}
	cmd := NewRootCmd(d)
	cmd.SetArgs([]string{"apply", "x.yaml"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyCIS(t *testing.T) {
	d, _, _ := newDeps()
	if err := verifyCISAllHosts(d); err != nil {
		t.Fatal(err)
	}
}

func TestLoadPlanFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t.yaml")
	content := []byte("version: 1\nyaml_hash: h1\ncluster_hash: h2\n")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := loadPlanFile([]byte(path))
	if err != nil || p == nil {
		t.Fatalf("failed: %v", err)
	}
}

func TestPreApplyVersionErr(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).versionErr = errMock
	if preApplyChecks(d, &PlanFile{}, false, false) == nil {
		t.Fatal("expected error")
	}
}

func TestApplyJoinHostFlow(t *testing.T) {
	d, _, _ := newDeps()
	hash := []byte("join-hash")
	d.Cluster.(*mockCluster).version = hash
	oldLoader := loadPlanFileFunc
	defer func() { loadPlanFileFunc = oldLoader }()
	loadPlanFileFunc = func(path []byte) (*PlanFile, error) {
		return &PlanFile{ClusterHash: hash}, nil
	}
	cmd := NewRootCmd(d)
	cmd.SetArgs([]string{"apply", "join.yaml"})
	_ = cmd.Execute()
}

// === Apply Logs tests ===

func TestApplyLogsEmpty(t *testing.T) {
	d, out, _ := newDeps()
	if err := runApplyLogs(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No apply history") {
		t.Error("missing output")
	}
}

func TestApplyLogsWithRecords(t *testing.T) {
	d, out, _ := newDeps()
	d.Cluster.(*mockCluster).history = []ApplyRecord{
		{Timestamp: []byte("T"), Status: []byte("success"), Changes: []Change{{Type: []byte("add"), Resource: []byte("fn"), Name: []byte("x")}}},
		{Timestamp: []byte("T2"), Status: []byte("fail"), Error: []byte("oops")},
	}
	if err := runApplyLogs(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "success") || !strings.Contains(out.String(), "oops") {
		t.Error("missing output")
	}
}

func TestApplyLogsFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).historyErr = errMock
	if !errors.Is(runApplyLogs(d), ErrApplyLogsCluster) {
		t.Fatal("wrong error")
	}
}

func TestApplyLogsCmd(t *testing.T) {
	d, _, _ := newDeps()
	cmd := NewRootCmd(d)
	cmd.SetArgs([]string{"apply", "logs"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

// === Lock tests ===

func TestLockSuccess(t *testing.T) {
	d, out, _ := newDeps()
	if err := runLock(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "acquired") {
		t.Error("missing output")
	}
}

func TestLockFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).lockErr = errMock
	if !errors.Is(runLock(d), ErrLockFailed) {
		t.Fatal("wrong error")
	}
}

func TestUnlockSuccess(t *testing.T) {
	d, out, _ := newDeps()
	if err := runUnlock(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "released") {
		t.Error("missing output")
	}
}

func TestUnlockFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).unlockErr = errMock
	if !errors.Is(runUnlock(d), ErrUnlockFailed) {
		t.Fatal("wrong error")
	}
}

func TestFunctionLockOK(t *testing.T) {
	d, out, _ := newDeps()
	if err := runFunctionLock(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Function lock acquired") {
		t.Error("missing output")
	}
}

func TestFunctionLockFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).fLockErr = errMock
	if !errors.Is(runFunctionLock(d), ErrFunctionLockFailed) {
		t.Fatal("wrong error")
	}
}

func TestFunctionUnlockOK(t *testing.T) {
	d, out, _ := newDeps()
	if err := runFunctionUnlock(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Functions can start") {
		t.Error("missing output")
	}
}

func TestFunctionUnlockFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).fUnlockErr = errMock
	if !errors.Is(runFunctionUnlock(d), ErrFunctionUnlockFailed) {
		t.Fatal("wrong error")
	}
}

func TestLockCmds(t *testing.T) {
	d, _, _ := newDeps()
	for _, args := range [][]string{{"lock"}, {"unlock"}, {"function", "lock"}, {"function", "unlock"}} {
		cmd := NewRootCmd(d)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
}

// === Secret tests ===

func TestCamelCase(t *testing.T) {
	for _, tc := range []struct {
		in   []byte
		want bool
	}{
		{[]byte("dbPassword"), true}, {[]byte("x"), true}, {[]byte("a1"), true},
		{nil, false}, {[]byte(""), false}, {[]byte("X"), false}, {[]byte("1a"), false},
		{[]byte("a_b"), false}, {[]byte("a-b"), false}, {[]byte("a b"), false},
	} {
		if isValidCamelCase(tc.in) != tc.want {
			t.Errorf("isValidCamelCase(%q) = %v", tc.in, !tc.want)
		}
	}
}

func TestSecretSetOK(t *testing.T) {
	d, out, _ := newDeps()
	d.Stdin = bytes.NewReader([]byte("val\n"))
	if err := runSecretSet(d, []byte("fn"), []byte("dbKey"), false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Secret dbKey set") {
		t.Error("missing output")
	}
}

func TestSecretSetEncrypt(t *testing.T) {
	d, _, _ := newDeps()
	d.Stdin = bytes.NewReader([]byte("v"))
	if err := runSecretSet(d, []byte("fn"), []byte("k"), true); err != nil {
		t.Fatal(err)
	}
}

func TestSecretSetBadName(t *testing.T) {
	d, _, _ := newDeps()
	if !errors.Is(runSecretSet(d, []byte("fn"), []byte("BAD"), false), ErrSecretInvalidName) {
		t.Fatal("wrong error")
	}
}

func TestSecretSetReadErr(t *testing.T) {
	d, _, _ := newDeps()
	d.Stdin = &errReader{}
	if !errors.Is(runSecretSet(d, []byte("fn"), []byte("key"), false), ErrSecretReadStdin) {
		t.Fatal("wrong error")
	}
}

func TestSecretSetClusterErr(t *testing.T) {
	d, _, _ := newDeps()
	d.Stdin = bytes.NewReader([]byte("v"))
	d.Cluster.(*mockCluster).setSecErr = errMock
	if !errors.Is(runSecretSet(d, []byte("fn"), []byte("key"), false), ErrSecretSet) {
		t.Fatal("wrong error")
	}
}

func TestSecretSetTrim(t *testing.T) {
	d, _, _ := newDeps()
	d.Stdin = bytes.NewReader([]byte("val\r\n"))
	if err := runSecretSet(d, []byte("fn"), []byte("key"), false); err != nil {
		t.Fatal(err)
	}
}

func TestSecretGetOK(t *testing.T) {
	d, out, _ := newDeps()
	d.Cluster.(*mockCluster).getSecVal = []byte("s123")
	if err := runSecretGet(d, []byte("fn"), []byte("key")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "s123") {
		t.Error("missing output")
	}
}

func TestSecretGetBadName(t *testing.T) {
	d, _, _ := newDeps()
	if !errors.Is(runSecretGet(d, []byte("fn"), []byte("BAD")), ErrSecretInvalidName) {
		t.Fatal("wrong error")
	}
}

func TestSecretGetErr(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).getSecErr = errMock
	if !errors.Is(runSecretGet(d, []byte("fn"), []byte("key")), ErrSecretGet) {
		t.Fatal("wrong error")
	}
}

func TestSecretCmds(t *testing.T) {
	d, _, _ := newDeps()
	d.Stdin = bytes.NewReader([]byte("v"))
	cmd := NewRootCmd(d)
	cmd.SetArgs([]string{"secret", "set", "fn", "myKey", "--encrypt"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}

	d2, _, _ := newDeps()
	d2.Cluster.(*mockCluster).getSecVal = []byte("v")
	cmd2 := NewRootCmd(d2)
	cmd2.SetArgs([]string{"secret", "get", "fn", "myKey"})
	if err := cmd2.Execute(); err != nil {
		t.Fatal(err)
	}
}

func TestSecretForService(t *testing.T) {
	d, out, _ := newDeps()
	d.Stdin = bytes.NewReader([]byte("v"))
	if err := runSecretSet(d, []byte("zombie-edge"), []byte("tlsKey"), false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "zombie-edge") {
		t.Error("missing output")
	}
}

// === Backup tests ===

func TestBackupOK(t *testing.T) {
	d, out, se := newDeps()
	d.Cluster.(*mockCluster).backupData = []byte("enc")
	tmpFile := filepath.Join(t.TempDir(), "backup.gpg")
	if err := runBackup(d, []byte(tmpFile), []byte("KEY")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Backup written") {
		t.Error("missing output")
	}
	if !strings.Contains(se.String(), "Warning") {
		t.Error("missing warning")
	}
}

func TestBackupNoFile(t *testing.T) {
	d, _, _ := newDeps()
	if !errors.Is(runBackup(d, nil, []byte("K")), ErrBackupNoFile) {
		t.Fatal("wrong error")
	}
}

func TestBackupNoKey(t *testing.T) {
	d, _, _ := newDeps()
	if !errors.Is(runBackup(d, []byte("f"), nil), ErrBackupNoKey) {
		t.Fatal("wrong error")
	}
}

func TestBackupLockedErr(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).lockedErr = errMock
	if runBackup(d, []byte("f"), []byte("k")) == nil {
		t.Fatal("expected error")
	}
}

func TestBackupLockFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).lockErr = errMock
	if !errors.Is(runBackup(d, []byte("f"), []byte("k")), ErrBackupLock) {
		t.Fatal("wrong error")
	}
}

func TestBackupAlreadyLocked(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).lockedRes = true
	d.Cluster.(*mockCluster).backupData = []byte("e")
	tmpFile := filepath.Join(t.TempDir(), "backup.gpg")
	if err := runBackup(d, []byte(tmpFile), []byte("k")); err != nil {
		t.Fatal(err)
	}
}

func TestBackupGPGFail(t *testing.T) {
	d, _, _ := newDeps()
	d.GPG.(*mockGPG).keyErr = errMock
	if !errors.Is(runBackup(d, []byte("f"), []byte("k")), ErrBackupGPG) {
		t.Fatal("wrong error")
	}
}

func TestBackupDownloadFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).backupErr = errMock
	if !errors.Is(runBackup(d, []byte("f"), []byte("k")), ErrBackupDownload) {
		t.Fatal("wrong error")
	}
}

func TestBackupCmd(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).backupData = []byte("e")
	tmpFile := filepath.Join(t.TempDir(), "backup.gpg")
	cmd := NewRootCmd(d)
	cmd.SetArgs([]string{"backup", "-f", tmpFile, "--key", "K"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

// === Restore tests ===

func TestRestoreOK(t *testing.T) {
	d, out, _ := newDeps()
	if err := runRestore(d, []byte("/tmp/b")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Restore complete") {
		t.Error("missing output")
	}
	if !d.GPG.(*mockGPG).zeroized {
		t.Error("not zeroized")
	}
}

func TestRestoreNoFile(t *testing.T) {
	d, _, _ := newDeps()
	if !errors.Is(runRestore(d, nil), ErrRestoreNoFile) {
		t.Fatal("wrong error")
	}
}

func TestRestoreLockedErr(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).lockedErr = errMock
	if runRestore(d, []byte("f")) == nil {
		t.Fatal("expected error")
	}
}

func TestRestoreFLockFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).fLockErr = errMock
	if !errors.Is(runRestore(d, []byte("f")), ErrRestoreLock) {
		t.Fatal("wrong error")
	}
}

func TestRestoreGPGFail(t *testing.T) {
	d, _, _ := newDeps()
	d.GPG.(*mockGPG).sessErr = errMock
	if !errors.Is(runRestore(d, []byte("f")), ErrRestoreGPG) {
		t.Fatal("wrong error")
	}
}

func TestRestoreSendFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).restoreErr = errMock
	if !errors.Is(runRestore(d, []byte("f")), ErrRestoreSend) {
		t.Fatal("wrong error")
	}
	if !d.GPG.(*mockGPG).zeroized {
		t.Error("not zeroized on failure")
	}
}

func TestRestoreUnlockFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).fUnlockErr = errMock
	if runRestore(d, []byte("f")) == nil {
		t.Fatal("expected error")
	}
}

func TestRestorePreLocked(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).lockedRes = true
	if err := runRestore(d, []byte("f")); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreCmd(t *testing.T) {
	d, _, _ := newDeps()
	cmd := NewRootCmd(d)
	cmd.SetArgs([]string{"restore", "-f", "/tmp/b"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

// === Dev Build tests ===

func TestCamelToHyphen(t *testing.T) {
	for _, tc := range []struct {
		in   []byte
		want string
	}{
		{[]byte("resizeImage"), "resize-image"},
		{[]byte("sendReceipt"), "send-receipt"},
		{[]byte("hello"), "hello"},
		{[]byte("a"), "a"},
		{nil, ""},
	} {
		got := string(camelToHyphen(tc.in))
		if got != tc.want {
			t.Errorf("camelToHyphen(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDevBuildOK(t *testing.T) {
	d, out, _ := newDeps()
	if err := runDevBuild(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Build complete") {
		t.Error("missing output")
	}
}

func TestDevBuildWithProto(t *testing.T) {
	d, out, _ := newDeps()
	d.YAML.(*mockYAML).config.Functions[0].ProtoFile = []byte("fn.proto")
	if err := runDevBuild(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "typed calls") {
		t.Error("missing output")
	}
}

func TestDevBuildYAMLFail(t *testing.T) {
	d, _, _ := newDeps()
	d.YAML.(*mockYAML).err = errMock
	if !errors.Is(runDevBuild(d), ErrDevBuildYAML) {
		t.Fatal("wrong error")
	}
}

func TestDevBuildMainFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Build.(*mockBuild).mainErr = errMock
	if !errors.Is(runDevBuild(d), ErrDevBuildGenerate) {
		t.Fatal("wrong error")
	}
}

func TestDevBuildCallsFail(t *testing.T) {
	d, _, _ := newDeps()
	d.YAML.(*mockYAML).config.Functions[0].ProtoFile = []byte("p")
	d.Build.(*mockBuild).callsErr = errMock
	if !errors.Is(runDevBuild(d), ErrDevBuildGenerate) {
		t.Fatal("wrong error")
	}
}

func TestDevBuildCompileFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Build.(*mockBuild).funcErr = errMock
	if !errors.Is(runDevBuild(d), ErrDevBuildCompile) {
		t.Fatal("wrong error")
	}
}

func TestDevBuildNoFuncs(t *testing.T) {
	d, out, _ := newDeps()
	d.YAML.(*mockYAML).config.Functions = nil
	if err := runDevBuild(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Build complete") {
		t.Error("missing output")
	}
}

func TestDevBuildCmd(t *testing.T) {
	d, _, _ := newDeps()
	cmd := NewRootCmd(d)
	cmd.SetArgs([]string{"dev", "build"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
}

// === Dev Tools tests ===

func TestDevLintOK(t *testing.T) {
	d, out, _ := newDeps()
	if err := runDevLint(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Lint passed") {
		t.Error("missing output")
	}
}

func TestDevLintFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Lint.(*mockLint).err = errMock
	if !errors.Is(runDevLint(d), ErrDevLint) {
		t.Fatal("wrong error")
	}
}

func TestDevTestOK(t *testing.T) {
	d, out, _ := newDeps()
	if err := runDevTest(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "All tests passed") {
		t.Error("missing output")
	}
}

func TestDevTestUnitFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Test.(*mockTestR).unitErr = errMock
	if !errors.Is(runDevTest(d), ErrDevTest) {
		t.Fatal("wrong error")
	}
}

func TestDevTestE2EFail(t *testing.T) {
	d, _, _ := newDeps()
	d.Test.(*mockTestR).e2eErr = errMock
	if !errors.Is(runDevTest(d), ErrDevTest) {
		t.Fatal("wrong error")
	}
}

func TestDevLocalStartOK(t *testing.T) {
	d, out, _ := newDeps()
	if err := runDevLocalStart(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "started") {
		t.Error("missing output")
	}
}

func TestDevLocalStartFail(t *testing.T) {
	d, _, _ := newDeps()
	d.LocalEnv.(*mockLocalEnv).startErr = errMock
	if !errors.Is(runDevLocalStart(d), ErrDevLocalStart) {
		t.Fatal("wrong error")
	}
}

func TestDevLocalStopOK(t *testing.T) {
	d, out, _ := newDeps()
	if err := runDevLocalStop(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "stopped") {
		t.Error("missing output")
	}
}

func TestDevLocalStopFail(t *testing.T) {
	d, _, _ := newDeps()
	d.LocalEnv.(*mockLocalEnv).stopErr = errMock
	if !errors.Is(runDevLocalStop(d), ErrDevLocalStop) {
		t.Fatal("wrong error")
	}
}

func TestDevLocalResetOK(t *testing.T) {
	d, out, _ := newDeps()
	if err := runDevLocalReset(d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "factory defaults") {
		t.Error("missing output")
	}
}

func TestDevLocalResetFail(t *testing.T) {
	d, _, _ := newDeps()
	d.LocalEnv.(*mockLocalEnv).resetErr = errMock
	if !errors.Is(runDevLocalReset(d), ErrDevLocalReset) {
		t.Fatal("wrong error")
	}
}

func TestDevLocalLogsOK(t *testing.T) {
	d, _, _ := newDeps()
	if err := runDevLocalLogs(d, false); err != nil {
		t.Fatal(err)
	}
}

func TestDevLocalLogsFollow(t *testing.T) {
	d, _, _ := newDeps()
	if err := runDevLocalLogs(d, true); err != nil {
		t.Fatal(err)
	}
}

func TestDevLocalLogsFail(t *testing.T) {
	d, _, _ := newDeps()
	d.LocalEnv.(*mockLocalEnv).logsErr = errMock
	if !errors.Is(runDevLocalLogs(d, false), ErrDevLocalLogs) {
		t.Fatal("wrong error")
	}
}

func TestDevCmds(t *testing.T) {
	for _, args := range [][]string{
		{"dev", "lint"}, {"dev", "test"}, {"dev", "build"},
		{"dev", "local", "start"}, {"dev", "local", "stop"},
		{"dev", "local", "reset"}, {"dev", "local", "logs"},
		{"dev", "local", "logs", "-f"},
	} {
		d, _, _ := newDeps()
		cmd := NewRootCmd(d)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
}

// === Join host flow in apply ===

func TestApplyWithHostJoinChanges(t *testing.T) {
	d, out, _ := newDeps()
	hash := []byte("join-test")
	d.Cluster.(*mockCluster).version = hash
	oldLoader := loadPlanFileFunc
	defer func() { loadPlanFileFunc = oldLoader }()
	loadPlanFileFunc = func(path []byte) (*PlanFile, error) {
		return &PlanFile{
			Changes: []Change{
				{Type: []byte("add"), Resource: []byte("host"), Name: []byte("10.0.0.2")},
				{Type: []byte("add"), Resource: []byte("function"), Name: []byte("fn1")},
			},
			ClusterHash: hash,
		}, nil
	}
	if err := runApply(d, []byte("plan.yaml"), false, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Apply complete") {
		t.Error("missing output")
	}
}

func TestApplyJoinApplyFail(t *testing.T) {
	d, _, _ := newDeps()
	hash := []byte("join-fail")
	d.Cluster.(*mockCluster).version = hash
	d.Cluster.(*mockCluster).applyErr = errMock
	oldLoader := loadPlanFileFunc
	defer func() { loadPlanFileFunc = oldLoader }()
	loadPlanFileFunc = func(path []byte) (*PlanFile, error) {
		return &PlanFile{
			Changes:     []Change{{Type: []byte("add"), Resource: []byte("host"), Name: []byte("h")}},
			ClusterHash: hash,
		}, nil
	}
	err := runApply(d, []byte("plan.yaml"), false, false)
	if !errors.Is(err, ErrApplyRollback) {
		t.Fatalf("expected ErrApplyRollback, got: %v", err)
	}
}

func TestApplyJoinWaitHealthFail(t *testing.T) {
	d, _, _ := newDeps()
	hash := []byte("wait-fail")
	d.Cluster.(*mockCluster).version = hash
	d.Cluster.(*mockCluster).waitErr = errMock
	oldLoader := loadPlanFileFunc
	defer func() { loadPlanFileFunc = oldLoader }()
	loadPlanFileFunc = func(path []byte) (*PlanFile, error) {
		return &PlanFile{
			Changes:     []Change{{Type: []byte("add"), Resource: []byte("host"), Name: []byte("h")}},
			ClusterHash: hash,
		}, nil
	}
	err := runApply(d, []byte("plan.yaml"), false, false)
	if !errors.Is(err, ErrApplyHealth) {
		t.Fatalf("expected ErrApplyHealth, got: %v", err)
	}
}

func TestApplyLoadPlanConflict(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).version = []byte("current")
	oldLoader := loadPlanFileFunc
	defer func() { loadPlanFileFunc = oldLoader }()
	loadPlanFileFunc = func(path []byte) (*PlanFile, error) {
		return &PlanFile{ClusterHash: []byte("old")}, nil
	}
	err := runApply(d, []byte("plan.yaml"), false, false)
	if !errors.Is(err, ErrApplyConflict) {
		t.Fatalf("expected ErrApplyConflict, got: %v", err)
	}
}

func TestApplyLoadPlanError(t *testing.T) {
	d, _, _ := newDeps()
	oldLoader := loadPlanFileFunc
	defer func() { loadPlanFileFunc = oldLoader }()
	loadPlanFileFunc = func(path []byte) (*PlanFile, error) {
		return nil, errMock
	}
	err := runApply(d, []byte("plan.yaml"), false, false)
	if err == nil {
		t.Fatal("expected error")
	}
}

// TestBackupWritesFile verifies that runBackup actually writes the encrypted
// data to the specified file path.
func TestBackupWritesFile(t *testing.T) {
	d, _, _ := newDeps()
	expected := []byte("encrypted-backup-data")
	d.Cluster.(*mockCluster).backupData = expected

	tmpDir := t.TempDir()
	filePath := tmpDir + "/backup.gpg"

	if err := runBackup(d, []byte(filePath), []byte("KEY")); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("backup file not written: %v", err)
	}
	if !bytes.Equal(data, expected) {
		t.Errorf("backup file content = %q, want %q", data, expected)
	}
}

func TestBackupUnlockError(t *testing.T) {
	d, _, _ := newDeps()
	d.Cluster.(*mockCluster).backupData = []byte("e")
	d.Cluster.(*mockCluster).unlockErr = errMock
	tmpFile := filepath.Join(t.TempDir(), "backup.gpg")
	err := runBackup(d, []byte(tmpFile), []byte("k"))
	_ = err
}

func TestDefaultLoadPlanFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plan.yaml")
	content := []byte("version: 1\nyaml_hash: abc\ncluster_hash: def\n")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := defaultLoadPlanFile([]byte(path))
	if err != nil || p == nil {
		t.Fatalf("failed: %v", err)
	}
	if string(p.YAMLHash) != "abc" {
		t.Errorf("yaml_hash = %q, want abc", p.YAMLHash)
	}
	if string(p.ClusterHash) != "def" {
		t.Errorf("cluster_hash = %q, want def", p.ClusterHash)
	}
}

// === Structural tests for interface/config types ===

func TestInterfaceTypes(t *testing.T) {
	// Verify structural types compile and are usable.
	_ = ServiceHealth{Name: []byte("x"), Healthy: true, Message: []byte("ok")}
	_ = Change{Type: []byte("add"), Resource: []byte("fn"), Name: []byte("x"), Details: []byte("d")}
	_ = ApplyRecord{Timestamp: []byte("t"), Changes: nil, Status: []byte("ok"), Error: nil}
	_ = PlanFile{Changes: nil, YAMLHash: nil, ClusterHash: nil}
	_ = ClusterConfig{Version: nil, Platform: PlatformConfig{}, Functions: nil}
	_ = PlatformConfig{ZombieVersion: nil, Hosts: nil}
	_ = HostConfig{IP: nil, SSHUser: nil, SSHFingerprint: nil, Available: true}
	_ = FunctionConfig{Name: nil, Source: nil, EntryPoint: nil, ProtoFile: nil, Secrets: nil}
}

// === Gap 2: Tombstone check regression tests ===

func TestApplyDeadHostTombstone(t *testing.T) {
	d, _, _ := newDeps()
	h := []byte("h")
	d.Cluster.(*mockCluster).version = h
	d.Cluster.(*mockCluster).tombstoned = [][]byte{[]byte("10.0.0.99")}
	p := &PlanFile{
		Changes:     []Change{{Type: []byte("add"), Resource: []byte("host"), Name: []byte("10.0.0.99")}},
		ClusterHash: h,
	}
	err := preApplyChecks(d, p, false, false)
	if !errors.Is(err, ErrApplyDeadHost) {
		t.Fatalf("expected ErrApplyDeadHost, got: %v", err)
	}
}

func TestApplyDeadHostTombstoneErr(t *testing.T) {
	d, _, _ := newDeps()
	h := []byte("h")
	d.Cluster.(*mockCluster).version = h
	d.Cluster.(*mockCluster).tombstoneErr = errMock
	p := &PlanFile{
		Changes:     []Change{{Type: []byte("add"), Resource: []byte("host"), Name: []byte("10.0.0.99")}},
		ClusterHash: h,
	}
	err := preApplyChecks(d, p, false, false)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestApplyNoTombstone(t *testing.T) {
	d, _, _ := newDeps()
	h := []byte("h")
	d.Cluster.(*mockCluster).version = h
	p := &PlanFile{
		Changes:     []Change{{Type: []byte("add"), Resource: []byte("host"), Name: []byte("10.0.0.1")}},
		ClusterHash: h,
	}
	if err := preApplyChecks(d, p, false, false); err != nil {
		t.Fatal(err)
	}
}

// === Gap 3: Missing secret check regression tests ===

func TestApplyMissingSecret(t *testing.T) {
	d, _, _ := newDeps()
	h := []byte("h")
	d.Cluster.(*mockCluster).version = h
	d.Cluster.(*mockCluster).missingSecrets = [][]byte{[]byte("sendReceipt:dbPassword")}
	p := &PlanFile{
		Changes:     []Change{{Type: []byte("add"), Resource: []byte("function"), Name: []byte("sendReceipt")}},
		ClusterHash: h,
	}
	err := preApplyChecks(d, p, false, false)
	if !errors.Is(err, ErrApplyMissingSecret) {
		t.Fatalf("expected ErrApplyMissingSecret, got: %v", err)
	}
}

func TestApplyMissingSecretWithFunctionLock(t *testing.T) {
	d, _, se := newDeps()
	h := []byte("h")
	d.Cluster.(*mockCluster).version = h
	d.Cluster.(*mockCluster).missingSecrets = [][]byte{[]byte("sendReceipt:dbPassword")}
	p := &PlanFile{
		Changes:     []Change{{Type: []byte("add"), Resource: []byte("function"), Name: []byte("sendReceipt")}},
		ClusterHash: h,
	}
	err := preApplyChecks(d, p, false, true)
	if err != nil {
		t.Fatalf("expected no error with function-lock, got: %v", err)
	}
	if !strings.Contains(se.String(), "Warning") {
		t.Error("expected warning about missing secrets")
	}
}

func TestApplyMissingSecretCheckErr(t *testing.T) {
	d, _, _ := newDeps()
	h := []byte("h")
	d.Cluster.(*mockCluster).version = h
	d.Cluster.(*mockCluster).missingSecretsErr = errMock
	p := &PlanFile{
		Changes:     []Change{{Type: []byte("add"), Resource: []byte("function"), Name: []byte("fn")}},
		ClusterHash: h,
	}
	err := preApplyChecks(d, p, false, false)
	if err == nil {
		t.Fatal("expected error")
	}
}

// === Gap 4: SSH root rejection regression tests ===

func TestInitRootUserRejected(t *testing.T) {
	d, _, _ := newDeps()
	err := runInit(d, []byte("10.0.0.1"), []byte("root"), nil)
	if !errors.Is(err, ErrInitRootUser) {
		t.Fatalf("expected ErrInitRootUser, got: %v", err)
	}
}

func TestJoinRootUserRejected(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).runOut = []byte("ok")
	d.Cluster.(*mockCluster).health = healthy(7)
	err := runJoin(d, []byte("10.0.0.1"), []byte("root"), nil)
	if !errors.Is(err, ErrJoinRootUser) {
		t.Fatalf("expected ErrJoinRootUser, got: %v", err)
	}
}

func TestInitNonRootAllowed(t *testing.T) {
	d, _, _ := newDeps()
	err := runInit(d, []byte("10.0.0.1"), []byte("deploy"), nil)
	if err != nil {
		t.Fatal(err)
	}
}

func TestJoinNonRootAllowed(t *testing.T) {
	d, _, _ := newDeps()
	d.SSH.(*mockSSH).runOut = []byte("ok")
	d.Cluster.(*mockCluster).health = healthy(7)
	err := runJoin(d, []byte("10.0.0.1"), []byte("deploy"), nil)
	if err != nil {
		t.Fatal(err)
	}
}
