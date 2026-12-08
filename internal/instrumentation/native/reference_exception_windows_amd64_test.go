package native

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/gabrielteiga/AntiPessimizerV2/internal/instrumentation"
	"github.com/gabrielteiga/AntiPessimizerV2/internal/instrumentation/x64"
	"github.com/gabrielteiga/AntiPessimizerV2/internal/profiling"
	"github.com/gabrielteiga/AntiPessimizerV2/internal/testfixture"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const referenceExceptionDLLSHA = "1c1bf9288a3bfd05303f2b9a86d29693c0a449e716f575a25a59059f1c0d02b5"
const referenceExceptionFingerprint = "8ebb487813ebd0e56320833793e013dc48ea3e030dfd64f2157743835e165229"

func TestReferenceDelphiExceptionHandlerPreservesCatchAndReraise(t *testing.T) {
	referenceDelphiExceptionCase(t, referenceExceptionOptions{})
}
func TestReferenceDelphiTypedHandlerCatchesWorkerReadFailure(t *testing.T) {
	referenceDelphiExceptionCase(t, referenceExceptionOptions{typed: true})
}
func TestReferenceDelphiNestedExceptionSearchPreservesReentrantFrames(t *testing.T) {
	referenceDelphiExceptionCase(t, referenceExceptionOptions{nested: true})
}
func TestReferenceDelphiInheritedScopeChains(t *testing.T) {
	t.Run("catch and reraise", func(t *testing.T) { referenceDelphiExceptionCase(t, referenceExceptionOptions{inherited: true}) })
	t.Run("typed catch", func(t *testing.T) {
		referenceDelphiExceptionCase(t, referenceExceptionOptions{typed: true, inherited: true})
	})
	t.Run("nested search", func(t *testing.T) {
		referenceDelphiExceptionCase(t, referenceExceptionOptions{nested: true, inherited: true})
	})
}

func TestReferenceDelphiPaddedInheritedScopeChains(t *testing.T) {
	t.Run("catch and reraise", func(t *testing.T) {
		referenceDelphiExceptionCase(t, referenceExceptionOptions{inherited: true, padded: true})
	})
	t.Run("typed catch", func(t *testing.T) {
		referenceDelphiExceptionCase(t, referenceExceptionOptions{typed: true, inherited: true, padded: true})
	})
	t.Run("nested search", func(t *testing.T) {
		referenceDelphiExceptionCase(t, referenceExceptionOptions{nested: true, inherited: true, padded: true})
	})
}

type referenceExceptionOptions struct {
	typed, nested, inherited, cost, padded, normalOnly, allocator bool
	enduranceSeconds                                              int
}
type referenceResourceSample struct {
	QPC             uint64 `json:"qpc"`
	Calls           uint64 `json:"calls"`
	CallTicks       uint64 `json:"call_ticks"`
	PrivateBytes    uint64 `json:"private_bytes"`
	WorkingSetBytes uint64 `json:"working_set_bytes"`
	User100ns       uint64 `json:"user_100ns"`
	Kernel100ns     uint64 `json:"kernel_100ns"`
	Handles         uint64 `json:"handles"`
}
type referenceEnduranceReport struct {
	Workload         string `json:"workload"`
	Seconds          uint32 `json:"seconds_per_mode"`
	ClockHz          uint64 `json:"clock_hz"`
	AffinityMask     uint64 `json:"affinity_mask"`
	WarmupPairs      uint32 `json:"warmup_pairs"`
	CallsPerSecond   uint32 `json:"calls_per_second"`
	ResidentBaseline bool   `json:"adapter_resident_in_baseline"`
	Modes            []struct {
		Instrumented bool                      `json:"instrumented"`
		Samples      []referenceResourceSample `json:"samples"`
	} `json:"modes"`
}

func referenceEnduranceSeconds(t *testing.T) int {
	t.Helper()
	seconds := 6
	if value := os.Getenv("AP_REFERENCE_DELPHI_ENDURANCE_SECONDS"); value != "" {
		var err error
		seconds, err = strconv.Atoi(value)
		if err != nil || seconds < 6 || seconds > 7200 {
			t.Fatal("reference endurance duration must be 6..7200 seconds")
		}
	}
	return seconds
}
func TestReferenceDelphiInstrumentedEndurance(t *testing.T) {
	referenceDelphiExceptionCase(t, referenceExceptionOptions{enduranceSeconds: referenceEnduranceSeconds(t)})
}
func TestReferenceDelphiTypedInstrumentedEndurance(t *testing.T) {
	referenceDelphiExceptionCase(t, referenceExceptionOptions{typed: true, enduranceSeconds: referenceEnduranceSeconds(t)})
}

func TestReferenceDelphiAllocatorPreservesOwnedBuffers(t *testing.T) {
	referenceDelphiExceptionCase(t, referenceExceptionOptions{allocator: true})
}

func TestReferenceDelphiNormalConstructorEndurance(t *testing.T) {
	referenceDelphiExceptionCase(t, referenceExceptionOptions{normalOnly: true, enduranceSeconds: referenceEnduranceSeconds(t)})
}

func TestReferenceDelphiPairedInstrumentedCost(t *testing.T) {
	referenceDelphiExceptionCase(t, referenceExceptionOptions{cost: true})
}
func referenceDelphiExceptionCase(t *testing.T, options referenceExceptionOptions) {
	typed, nested, inherited, cost := options.typed, options.nested, options.inherited, options.cost
	padded := options.padded
	normalOnly := options.normalOnly
	allocator := options.allocator
	if allocator && (typed || nested || inherited || cost || padded || normalOnly || options.enduranceSeconds != 0) {
		t.Fatal("allocator must be an isolated ordinary case")
	}
	endurance := options.enduranceSeconds
	rva, size, style := uint32(0xa930), uint32(155), uint32(2)
	returns, unwinds, caught, code, typedExceptions := uint32(100), uint32(100), uint32(104), uint32(0x0eedfade), uint32(0)
	if typed {
		rva, size, style = 0x191700, 673, 3
		returns, unwinds, caught, code, typedExceptions = 200, 0, 0, 0, 104
	}
	if allocator {
		rva, size, style = 0x78b0, 961, 0
		returns, unwinds, caught, code = 200, 0, 0, 0
	}
	entries, filterDepth := uint32(200), uint32(0)
	if nested {
		entries, returns, unwinds, caught, filterDepth = 800, 400, 400, 416, 3
	}
	baselinePairs, instrumentedPairs := uint32(4), uint32(100)
	if allocator {
		baselinePairs = 100
	}
	if cost {
		entries, returns, unwinds, caught = 210, 105, 105, 209
		baselinePairs, instrumentedPairs = 104, 105
	}
	if endurance > 0 {
		n := uint32(endurance)
		entries, returns, unwinds, caught = 10+n*30, 5+n*15, 5+n*15, 9+n*30
		baselinePairs, instrumentedPairs = 4+n*15, 5+n*15
		if typed {
			returns, unwinds, caught, typedExceptions = entries, 0, 0, 9+n*30
		}
		if normalOnly {
			returns, unwinds, caught, code = entries, 0, 0, 0
		}
	}
	path := os.Getenv("AP_REFERENCE_DELPHI_DLL")
	if path == "" {
		t.Skip("pinned original Delphi release is downloaded in a separate Windows CI step")
	}
	image, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(image)); got != referenceExceptionDLLSHA {
		t.Fatal("original hash changed; refuse execution", got)
	}
	var splits []uint32
	derivedHash := ""
	imageSHA := referenceExceptionDLLSHA
	if inherited {
		splits = []uint32{24, 44}
		if typed {
			splits = []uint32{28, 48}
		}
		if padded {
			splits = []uint32{99}
			if typed {
				splits = []uint32{538}
			}
			image, err = testfixture.PaddedInheritedImage(image, rva, splits[0], 1)
		} else {
			image, err = testfixture.InheritedImage(image, rva, splits)
		}
		if err != nil {
			t.Fatal(err)
		}
		derivedHash = fmt.Sprintf("%x", sha256.Sum256(image))
		imageSHA = derivedHash
		path = filepath.Join(t.TempDir(), "AntiPessimizerDLL.dll")
		if err := os.WriteFile(path, image, 0600); err != nil {
			t.Fatal(err)
		}
	}
	lab := os.Getenv("AP_NATIVE_LAB")
	if lab == "" {
		t.Fatal("controlled native reference child is required")
	}
	directory := filepath.Dir(lab)
	timeout := 20 * time.Second
	if endurance > 0 {
		timeout = time.Duration(endurance*2+60) * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	eventPath := filepath.Join(t.TempDir(), "original-delphi-events.bin")
	child := exec.CommandContext(ctx, filepath.Join(directory, "APReferenceException.exe"), path, filepath.Join(directory, "APReferenceAdapter.dll"), eventPath)
	if endurance > 0 {
		mode := "endurance"
		if typed {
			mode = "worker-endurance"
		}
		if normalOnly {
			mode = "normal-endurance"
		}
		child.Args = append(child.Args, mode, strconv.Itoa(endurance))
	} else if allocator {
		child.Args = append(child.Args, "allocator")
	} else if typed {
		child.Args = append(child.Args, "worker")
	} else if nested {
		child.Args = append(child.Args, "nested")
	} else if cost {
		child.Args = append(child.Args, "cost")
	}

	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	var diagnostics bytes.Buffer
	child.Stderr = &diagnostics
	if endurance > 0 {
		child.Stderr = io.MultiWriter(&diagnostics, os.Stderr)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	// Own and reap the child even when planning or decoding an offer fails.
	waited := false
	defer func() {
		if !waited {
			cancel()
			_ = child.Wait()
		}
		t.Log(diagnostics.String())
	}()
	textLimit := int64(16 << 10)
	if endurance > 0 {
		textLimit += int64(endurance+1) * 2 * 512
	}
	reader := bufio.NewReader(io.LimitReader(stdout, textLimit))
	line, err := reader.ReadBytes('\n')
	if err != nil {
		t.Fatal("original baseline did not complete", err)
	}
	var offer struct {
		PID                                              uint32
		Created, Loaded, Allocation, Enter, Exit, Unwind uint64
	}
	if err := json.Unmarshal(line, &offer); err != nil {
		t.Fatal(err, string(line))
	}
	plan, err := x64.BuildPEFunction(image, rva, size, offer.Loaded, offer.Allocation, offer.Enter, offer.Exit, offer.Unwind, 17)
	if err != nil {
		t.Fatal(err)
	}
	expectedHandler := uint32(0xd7a0)
	if allocator {
		expectedHandler = 0
	}
	if plan.PaddedHandler != padded || plan.InheritedHandler != inherited || plan.RelocatedHandler == allocator || plan.HandlerScopeStyle != style || plan.OriginalHandlerRVA != expectedHandler {
		t.Fatal("reviewed Delphi scopes were not recognized")
	}
	if inherited {
		versions := []string{"APHOOKE\x00", "APHOOKF\x00"}
		required := "require APHOOKF"
		rejected := byte('E')
		if padded {
			versions = []string{"APHOOKJ\x00", "APHOOKK\x00"}
			required = "requires APHOOKK"
			rejected = 'J'
		}
		for _, version := range versions {
			hello := make([]byte, 61)
			copy(hello, version)
			binary.LittleEndian.PutUint64(hello[8:], offer.Loaded)
			binary.LittleEndian.PutUint64(hello[16:], offer.Allocation)
			binary.LittleEndian.PutUint32(hello[24:], largeHookStride+48)
			binary.LittleEndian.PutUint32(hello[28:], 1)
			binary.LittleEndian.PutUint64(hello[32:], offer.Enter)
			binary.LittleEndian.PutUint64(hello[40:], offer.Exit)
			binary.LittleEndian.PutUint64(hello[48:], offer.Unwind)
			binary.LittleEndian.PutUint32(hello[56:], size)
			hello[60] = 1
			stream := &hookStream{in: bytes.NewReader(hello)}
			err := installHooks(stream, image, []Procedure{{17, rva}})
			if version[6] == rejected {
				if err == nil || !strings.Contains(err.Error(), required) || stream.out.Len() != 1 {
					t.Fatal("old adapter received inherited Delphi scopes", err)
				}
			} else if err != nil {
				t.Fatal("inherited Delphi protocol", err)
			}
		}
	}
	if typed && !inherited {
		for _, version := range []string{"APHOOK6\x00", "APHOOK7\x00"} {
			hello := make([]byte, 61)
			copy(hello, version)
			binary.LittleEndian.PutUint64(hello[8:], offer.Loaded)
			binary.LittleEndian.PutUint64(hello[16:], offer.Allocation)
			binary.LittleEndian.PutUint32(hello[24:], 8192)
			binary.LittleEndian.PutUint32(hello[28:], 1)
			binary.LittleEndian.PutUint64(hello[32:], offer.Enter)
			binary.LittleEndian.PutUint64(hello[40:], offer.Exit)
			binary.LittleEndian.PutUint64(hello[48:], offer.Unwind)
			binary.LittleEndian.PutUint32(hello[56:], size)
			hello[60] = 1
			stream := &hookStream{in: bytes.NewReader(hello)}
			err := installHooks(stream, image, []Procedure{{17, rva}})
			if version[6] == '6' {
				if err == nil || !strings.Contains(err.Error(), "require APHOOK7") || stream.out.Len() != 1 {
					t.Fatal("old adapter received a typed plan", err, stream.out.Len())
				}
			} else if err != nil {
				t.Fatal("typed protocol", err)
			}
		}
	}
	if err := binary.Write(stdin, binary.LittleEndian, uint32(len(plan.Image))); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(stdin, binary.LittleEndian, plan.Functions); err != nil {
		t.Fatal(err)
	}
	if _, err := stdin.Write(plan.Image); err != nil {
		t.Fatal(err)
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	result, readErr := reader.ReadBytes('\n')
	waitErr := child.Wait()
	waited = true
	if readErr != nil || waitErr != nil {
		t.Fatal("real Delphi exception flow failed", readErr, waitErr, string(result))
	}
	var report struct {
		Allocator *struct {
			Allocations    uint32 `json:"allocations"`
			Frees          uint32 `json:"frees"`
			RequestedBytes uint64 `json:"requested_bytes"`
			MaxRequest     uint32 `json:"max_request"`
			Sizes          uint32 `json:"sizes"`
		} `json:"allocator,omitempty"`
		Endurance *referenceEnduranceReport `json:"endurance,omitempty"`
		Cost      *struct {
			ClockHz       uint64 `json:"clock_hz"`
			AffinityMask  uint64 `json:"affinity_mask"`
			WarmupPairs   uint32 `json:"warmup_pairs"`
			PairsPerTrial uint32 `json:"pairs_per_trial"`
			CallsPerPair  uint32 `json:"calls_per_pair"`
			Trials        []struct {
				BaselineFirst     bool   `json:"baseline_first"`
				BaselineTicks     uint64 `json:"baseline_ticks"`
				InstrumentedTicks uint64 `json:"instrumented_ticks"`
			} `json:"trials"`
		} `json:"cost,omitempty"`
		BaselinePairs     uint32 `json:"baseline_pairs"`
		InstrumentedPairs uint32 `json:"instrumented_pairs"`
		Entries           uint32 `json:"entries"`
		Returns           uint32 `json:"returns"`
		Unwinds           uint32 `json:"unwinds"`
		Caught            uint32 `json:"caught"`
		ExceptionCode     uint32 `json:"exception_code"`
		TypedExceptions   uint32 `json:"typed_exceptions"`
		NestedFilterDepth uint32 `json:"nested_filter_depth"`
	}
	if err := json.Unmarshal(result, &report); err != nil {
		t.Fatal(err, string(result))
	}
	if report.BaselinePairs != baselinePairs || report.InstrumentedPairs != instrumentedPairs || report.Entries != entries || report.Returns != returns || report.Caught != caught || report.Unwinds != unwinds || report.ExceptionCode != code || report.TypedExceptions != typedExceptions || report.NestedFilterDepth != filterDepth {
		t.Fatal("real Delphi exception counts", report)
	}
	if allocator {
		var requested uint64
		sizes := []uint64{1, 15, 16, 31, 32, 63, 64, 127, 255, 511, 1024, 2048, 2600, 2601, 4096, 65536}
		for i := 0; i < 200; i++ {
			requested += 2 * sizes[i%len(sizes)]
		}
		a := report.Allocator
		if a == nil || a.Allocations != 400 || a.Frees != 400 || a.RequestedBytes != requested || a.MaxRequest != 65536 || a.Sizes != 16 {
			t.Fatal("allocator ownership/bounds changed", a)
		}
	} else if report.Allocator != nil {
		t.Fatal("unexpected allocator report")
	}
	events, err := os.ReadFile(eventPath)
	if err != nil {
		t.Fatal(err)
	}
	var outerTicks uint64
	if nested {
		// Compare physical recursion from the actual callbacks to the Go row. All
		// entries have the same procedure ID: inclusive timing counts only the
		// outermost interval, matching the original profiler's recursive semantics.
		raw, err := NewReader(bytes.NewReader(events), uint32(child.Process.Pid))
		if err != nil {
			t.Fatal(err)
		}
		depth, maximum := 0, 0
		var outerStart uint64
		for {
			e, err := raw.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			switch e.Type {
			case "enter":
				if depth == 0 {
					outerStart = e.Tick
				}
				depth++
				if depth > maximum {
					maximum = depth
				}
			case "exit", "unwind_exit":
				if depth <= 0 {
					t.Fatal("exit without a physical recursive frame", e)
				}
				depth--
				if depth == 0 {
					outerTicks += e.Tick - outerStart
				}
			case "thread_end":
				if depth != 0 {
					t.Fatal("thread ended with recursive frames", depth)
				}
			}
		}
		if depth != 0 || maximum != 4 || outerTicks == 0 {
			t.Fatal("real Delphi nested exception frames", depth, maximum, outerTicks)
		}
	}
	readerNative, err := NewReader(bytes.NewReader(events), uint32(child.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	if offer.PID != uint32(child.Process.Pid) || offer.Created == 0 {
		t.Fatal("child identity", offer)
	}
	creation := windows.Filetime{LowDateTime: uint32(offer.Created), HighDateTime: uint32(offer.Created >> 32)}
	target := profiling.Target{PID: offer.PID, Start: time.Unix(0, creation.Nanoseconds()).UTC(), Image: "APReferenceException.exe"}
	var metrics bytes.Buffer
	if err := consumeCapture(ctx, readerNative, target, "original-delphi-exceptions", []instrumentation.Procedure{{ID: 17, Location: profiling.Location{ModuleID: "sha256:" + imageSHA, Module: "AntiPessimizerDLL.dll", RVA: fmt.Sprintf("0x%016x", rva), Procedure: fmt.Sprintf("reviewed RVA %#x (no TDS)", rva), Status: "resolved"}}}, &metrics, func() error { return nil }, func(context.Context) error { return nil }); err != nil {
		t.Fatal("real Delphi native accounting", err)
	}
	records, err := instrumentation.ReadMetrics(bytes.NewReader(metrics.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	snapshot := records[len(records)-1].Metrics
	if snapshot.Incomplete || snapshot.OpenCalls != 0 || snapshot.AbandonedCalls != 0 || len(snapshot.Rows) != 1 {
		t.Fatal("original Delphi native accounting incomplete", snapshot)
	}
	row := snapshot.Rows[0]
	if row.Calls != uint64(entries) || row.UnwoundCalls != uint64(unwinds) || row.InclusiveTicks != row.ExclusiveTicks || row.InclusiveTicks == 0 || row.AverageInclusiveNS != float64(row.InclusiveTicks)*1e9/float64(snapshot.Frequency)/float64(entries) {
		t.Fatal("original Delphi call counts/times/means", row)
	}
	if nested && (row.InclusiveTicks != outerTicks || row.ExclusiveTicks != outerTicks) {
		t.Fatal("recursive Delphi time counted more than once", row, outerTicks)
	}
	if cost {
		c := report.Cost
		if c == nil || c.ClockHz != snapshot.Frequency || c.AffinityMask == 0 || c.AffinityMask&(c.AffinityMask-1) != 0 || c.WarmupPairs != 5 || c.PairsPerTrial != 20 || c.CallsPerPair != 2 || len(c.Trials) != 5 {
			t.Fatal("invalid real Delphi cost protocol", c)
		}
		for i, trial := range c.Trials {
			if trial.BaselineFirst != (i%2 == 0) || trial.BaselineTicks == 0 || trial.InstrumentedTicks == 0 {
				t.Fatal("missing or reordered Delphi cost pair", i, trial)
			}
			scale := 1e9 / float64(c.ClockHz) / float64(c.PairsPerTrial)
			t.Logf("real Delphi trial=%d baseline_first=%t normal/fault pair baseline=%.1f ns instrumented=%.1f ns ratio=%.3f; draining excluded", i, trial.BaselineFirst, float64(trial.BaselineTicks)*scale, float64(trial.InstrumentedTicks)*scale, float64(trial.InstrumentedTicks)/float64(trial.BaselineTicks))
		}
	} else if report.Cost != nil {
		t.Fatal("unexpected cost measurements in ordinary reference case")
	}
	if endurance > 0 {
		validateReferenceEndurance(t, report.Endurance, endurance, snapshot.Frequency, typed, normalOnly)
	} else if report.Endurance != nil {
		t.Fatal("unexpected endurance measurements")
	}
	if output := os.Getenv("AP_REFERENCE_DELPHI_EXCEPTION_REPORT"); output != "" {
		if typed {
			output = filepath.Join(filepath.Dir(output), "reference-delphi-typed.json")
		} else if nested {
			output = filepath.Join(filepath.Dir(output), "reference-delphi-nested.json")
		}
		if cost {
			output = filepath.Join(filepath.Dir(output), "reference-delphi-cost.json")
		}
		if endurance > 0 {
			output = filepath.Join(filepath.Dir(output), "reference-delphi-endurance.json")
			if typed {
				output = filepath.Join(filepath.Dir(output), "reference-delphi-endurance-worker.json")
			}
			if normalOnly {
				output = filepath.Join(filepath.Dir(output), "reference-delphi-endurance-normal.json")
			}
		}
		if inherited {
			kind := "catch"
			if typed {
				kind = "typed"
			} else if nested {
				kind = "nested"
			}
			if padded {
				kind = "padded-" + kind
			}
			output = filepath.Join(filepath.Dir(output), "reference-delphi-chain-"+kind+".json")
		}
		if allocator {
			output = filepath.Join(filepath.Dir(output), "reference-delphi-allocator.json")
		}
		fingerprint := referenceExceptionFingerprint
		if allocator {
			fingerprint = ""
		}
		evidence := struct {
			Version            int                      `json:"version"`
			ImageSHA           string                   `json:"image_sha256"`
			HandlerFingerprint string                   `json:"handler_fingerprint,omitempty"`
			ProcedureRVA       uint32                   `json:"procedure_rva"`
			Result             any                      `json:"result"`
			Metrics            instrumentation.Snapshot `json:"metrics"`
		}{1, imageSHA, fingerprint, rva, report, snapshot}
		data, err := json.MarshalIndent(evidence, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(output, append(data, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
		name := "reference-delphi-metrics.ndjson"
		if typed {
			name = "reference-delphi-typed-metrics.ndjson"
		} else if nested {
			name = "reference-delphi-nested-metrics.ndjson"
		}
		if inherited {
			kind := "catch"
			if typed {
				kind = "typed"
			} else if nested {
				kind = "nested"
			}
			if padded {
				kind = "padded-" + kind
			}
			name = "reference-delphi-chain-" + kind + "-metrics.ndjson"
		}
		if cost {
			name = "reference-delphi-cost-metrics.ndjson"
		}
		if endurance > 0 {
			name = "reference-delphi-endurance-metrics.ndjson"
			if typed {
				name = "reference-delphi-endurance-worker-metrics.ndjson"
			}
			if normalOnly {
				name = "reference-delphi-endurance-normal-metrics.ndjson"
			}
		}
		if allocator {
			name = "reference-delphi-allocator-metrics.ndjson"
		}
		if err := os.WriteFile(filepath.Join(filepath.Dir(output), name), metrics.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if inherited {
		t.Logf("derived unwind metadata: source SHA %s, derived SHA %s, RVA %#x, splits %v; executable code unchanged", referenceExceptionDLLSHA, derivedHash, rva, splits)
		if output := os.Getenv("AP_REFERENCE_DELPHI_EXCEPTION_REPORT"); output != "" {
			kind := "catch"
			if typed {
				kind = "typed"
			} else if nested {
				kind = "nested"
			}
			if padded {
				kind = "padded-" + kind
			}
			evidence := struct {
				SourceSHA       string   `json:"source_image_sha256"`
				DerivedSHA      string   `json:"derived_image_sha256"`
				RVA             uint32   `json:"procedure_rva"`
				Splits          []uint32 `json:"split_offsets"`
				CompilerEmitted bool     `json:"compiler_emitted_metadata"`
				CodeUnchanged   bool     `json:"executable_code_unchanged"`
				PaddingBytes    uint32   `json:"excluded_padding_bytes"`
			}{referenceExceptionDLLSHA, derivedHash, rva, splits, false, true, 0}
			if padded {
				evidence.PaddingBytes = 1
			}
			data, err := json.MarshalIndent(evidence, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(filepath.Dir(output), "reference-delphi-chain-"+kind+"-provenance.json"), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Logf("real Delphi native Go metrics: calls=%d unwind=%d inclusive=%d exclusive=%d QPC ticks; mean=%.3f ns frequency=%d Hz", row.Calls, row.UnwoundCalls, row.InclusiveTicks, row.ExclusiveTicks, row.AverageInclusiveNS, snapshot.Frequency)
	t.Logf("original Delphi EH/UH: %d baseline pairs, %d instrumented normal/fault pairs, original handler capture/resume/reraise, %d entry probes and %d returns", report.BaselinePairs, report.InstrumentedPairs, report.Entries, report.Returns)
}

func validateReferenceEndurance(t *testing.T, report *referenceEnduranceReport, seconds int, frequency uint64, typed, normalOnly bool) {
	t.Helper()
	workload := "constructor"
	if typed {
		workload = "typed-worker"
	}
	if normalOnly {
		workload = "constructor-normal"
	}
	if report == nil || report.Workload != workload || report.Seconds != uint32(seconds) || report.ClockHz != frequency || report.AffinityMask == 0 || report.AffinityMask&(report.AffinityMask-1) != 0 || report.WarmupPairs != 5 || report.CallsPerSecond != 30 || !report.ResidentBaseline || len(report.Modes) != 2 {
		t.Fatal("invalid Delphi reference endurance protocol", report)
	}
	for index, mode := range report.Modes {
		if mode.Instrumented != (index == 1) || len(mode.Samples) != seconds+1 {
			t.Fatal("missing reference resource observations", index)
		}
		for i, sample := range mode.Samples {
			if sample.Calls != uint64(i)*30 || sample.QPC == 0 || sample.PrivateBytes == 0 || sample.WorkingSetBytes == 0 || sample.Handles == 0 || i == 0 && sample.CallTicks != 0 {
				t.Fatal("invalid reference resource sample", i, sample)
			}
			if i > 0 && (sample.QPC <= mode.Samples[i-1].QPC || sample.CallTicks <= mode.Samples[i-1].CallTicks || sample.User100ns < mode.Samples[i-1].User100ns || sample.Kernel100ns < mode.Samples[i-1].Kernel100ns) {
				t.Fatal("reference clocks went backwards", i)
			}
		}
		first, last := mode.Samples[0], mode.Samples[len(mode.Samples)-1]
		if last.QPC-first.QPC < uint64(seconds)*frequency || last.Handles > first.Handles {
			t.Fatal("reference duration or handle ownership changed", first, last)
		}
		t.Logf("real Delphi endurance workload=%s instrumented=%t seconds=%d calls=%d paced_calls_per_second=%.3f private_growth=%d handles=%d->%d cpu_seconds=%.6f", workload, mode.Instrumented, seconds, last.Calls, float64(last.Calls)*float64(frequency)/float64(last.QPC-first.QPC), int64(last.PrivateBytes)-int64(first.PrivateBytes), first.Handles, last.Handles, float64(last.User100ns-first.User100ns+last.Kernel100ns-first.Kernel100ns)/1e7)
	}
}
