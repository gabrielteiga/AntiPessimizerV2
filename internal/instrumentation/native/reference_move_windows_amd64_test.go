package native

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/gabrielteiga/AntiPessimizerV2/internal/instrumentation"
	"github.com/gabrielteiga/AntiPessimizerV2/internal/instrumentation/x64"
	"github.com/gabrielteiga/AntiPessimizerV2/internal/profiling"
	"golang.org/x/sys/windows"
)

func TestReferenceDelphiMovePreservesBuffersAndTailMetrics(t *testing.T) {
	path := os.Getenv("AP_REFERENCE_DELPHI_DLL")
	if path == "" {
		t.Skip("pinned original downloaded separately")
	}
	image, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(image)) != referenceExceptionDLLSHA {
		t.Fatal("pinned Move image", err)
	}
	lab := os.Getenv("AP_NATIVE_LAB")
	if lab == "" {
		t.Fatal("owned native child is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	eventPath := filepath.Join(t.TempDir(), "move-events.bin")
	child := exec.CommandContext(ctx, filepath.Join(filepath.Dir(lab), "APReferenceMove.exe"), path, eventPath)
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
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			cancel()
			_ = child.Wait()
		}
		t.Log(diagnostics.String())
	}()
	reader := bufio.NewReader(io.LimitReader(stdout, 4096))
	line, err := reader.ReadBytes('\n')
	if err != nil {
		t.Fatal("original Move baseline", err)
	}
	var offer struct {
		PID                                              uint32
		Created, Loaded, Allocation, Enter, Exit, Unwind uint64
	}
	if err := json.Unmarshal(line, &offer); err != nil || offer.PID != uint32(child.Process.Pid) || offer.Created == 0 {
		t.Fatal("Move child identity", err, string(line))
	}
	p, err := x64.NewPEImage(image)
	if err != nil {
		t.Fatal(err)
	}
	for i, procedure := range []struct{ rva, size uint32 }{{0x98c0, 614}, {0x9880, 62}} {
		plan, err := p.BuildSelectedFunction(procedure.rva, procedure.size, offer.Loaded, offer.Allocation+uint64(i)*16384, offer.Enter, offer.Exit, offer.Unwind, uint32(17+i), []uint32{0x98c0, 0x9880})
		if err != nil {
			t.Fatal("Move cohort plan", err)
		}
		if len(plan.Functions) != 3 {
			t.Fatal("unexpected Move native metadata")
		}
		for _, data := range []any{uint32(len(plan.Image)), plan.Functions} {
			if err := binary.Write(stdin, binary.LittleEndian, data); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := stdin.Write(plan.Image); err != nil {
			t.Fatal(err)
		}
		if err := binary.Write(stdin, binary.LittleEndian, uint32(len(plan.Patch))); err != nil {
			t.Fatal(err)
		}
		if _, err := stdin.Write(plan.Patch); err != nil {
			t.Fatal(err)
		}
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	line, readErr := reader.ReadBytes('\n')
	waitErr := child.Wait()
	waited = true
	if readErr != nil || waitErr != nil {
		t.Fatal("instrumented Move", readErr, waitErr, string(line))
	}
	var report struct {
		AVX           bool   `json:"avx"`
		Modes         uint32 `json:"modes"`
		BaselineCalls uint32 `json:"baseline_calls"`
		Calls         uint32 `json:"calls"`
		TailCalls     uint32 `json:"tail_calls"`
		Entries       uint32 `json:"entries"`
		Returns       uint32 `json:"returns"`
		Unwinds       uint32 `json:"unwinds"`
	}
	if err := json.Unmarshal(line, &report); err != nil {
		t.Fatal(err, string(line))
	}
	modes := uint32(2)
	if report.AVX {
		modes = 4
	}
	// 31 lengths × six alignments × seven layouts per mode. Only the SSE
	// threshold mode transfers the 15 lengths >=65 in five of seven layouts.
	if report.Modes != modes || report.Calls != modes*31*6*7 || report.BaselineCalls != report.Calls || report.TailCalls != 15*6*5 || report.Entries != report.Calls+report.TailCalls || report.Returns != report.Entries || report.Unwinds != 0 {
		t.Fatal("Move matrix or exact native counts", report)
	}
	events, err := os.ReadFile(eventPath)
	if err != nil {
		t.Fatal(err)
	}
	nativeReader, err := NewReader(bytes.NewReader(events), offer.PID)
	if err != nil {
		t.Fatal(err)
	}
	creation := windows.Filetime{LowDateTime: uint32(offer.Created), HighDateTime: uint32(offer.Created >> 32)}
	target := profiling.Target{PID: offer.PID, Start: time.Unix(0, creation.Nanoseconds()).UTC(), Image: "APReferenceMove.exe"}
	var metrics bytes.Buffer
	procedures := []instrumentation.Procedure{
		{ID: 17, Location: profiling.Location{ModuleID: "sha256:" + referenceExceptionDLLSHA, Module: "AntiPessimizerDLL.dll", RVA: "0x00000000000098c0", Procedure: "reviewed Move (no TDS)", Status: "resolved"}},
		{ID: 18, Location: profiling.Location{ModuleID: "sha256:" + referenceExceptionDLLSHA, Module: "AntiPessimizerDLL.dll", RVA: "0x0000000000009880", Procedure: "reviewed Move scalar destination (no TDS)", Status: "resolved"}},
	}
	if err := consumeCapture(ctx, nativeReader, target, "reference-delphi-move", procedures, &metrics, func() error { return nil }, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	records, err := instrumentation.ReadMetrics(bytes.NewReader(metrics.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	s := records[len(records)-1].Metrics
	if s.Incomplete || s.OpenCalls != 0 || s.AbandonedCalls != 0 || len(s.Rows) != 2 {
		t.Fatal("incomplete Move capture", s)
	}
	rows := map[uint32]instrumentation.Row{}
	for _, row := range s.Rows {
		rows[row.ProcedureID] = row
		if row.UnwoundCalls != 0 || row.InclusiveTicks == 0 || row.AverageInclusiveNS != float64(row.InclusiveTicks)*1e9/float64(s.Frequency)/float64(row.Calls) || row.AverageExclusiveNS != float64(row.ExclusiveTicks)*1e9/float64(s.Frequency)/float64(row.Calls) {
			t.Fatal("Move times/means changed", row)
		}
	}
	if rows[17].Calls != uint64(report.Calls) || rows[18].Calls != uint64(report.TailCalls) || rows[17].ThreadID != rows[18].ThreadID || rows[18].InclusiveTicks != rows[18].ExclusiveTicks || rows[17].InclusiveTicks != rows[17].ExclusiveTicks+rows[18].InclusiveTicks {
		t.Fatal("Move tail counts or inclusive/exclusive balance", rows)
	}
	t.Logf("Move: %d original/clone buffer comparisons, %d scalar tails, AVX available=%t, exact calls/times/means complete", report.Calls, report.TailCalls, report.AVX)
	if output := os.Getenv("AP_REFERENCE_DELPHI_EXCEPTION_REPORT"); output != "" {
		b, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(filepath.Dir(output), "reference-delphi-move.json"), append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(filepath.Dir(output), "reference-delphi-move-metrics.ndjson"), metrics.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
