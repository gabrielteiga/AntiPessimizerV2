package x64

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math/rand"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func compileCPUOracle(t *testing.T) string {
	t.Helper()
	compiler, err := exec.LookPath("cc")
	if err != nil {
		t.Fatal("CPU oracle requires a C compiler", err)
	}
	path := filepath.Join(t.TempDir(), "leaf-cpu-oracle")
	command := exec.Command(compiler, "-m64", "-std=c11", "-O2", "-Wall", "-Wextra", "-Werror", "../../../native/leaf_cpu_oracle_linux_amd64.c", "-o", path)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build CPU oracle: %v\n%s", err, output)
	}
	return path
}

type cpuOracleProgram struct {
	code, pool []byte
	model      func([6]uint64) (uint64, []byte)
	image      []byte // optional full-function plan; default remains a leaf
}

func runCPUOracle(t *testing.T, path string, poolOffset uint32, inputs [][6]uint64, build func(base, pool uint64) cpuOracleProgram) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, path)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	var waitErr error
	stop := func() { once.Do(func() { input.Close(); cancel(); waitErr = command.Wait() }) }
	defer stop()
	fail := func(reason string, err error) {
		stop()
		t.Fatalf("%s: %v; child=%v; stderr=%s", reason, err, waitErr, stderr.String())
	}
	reader := bufio.NewReader(output)
	hello, err := reader.ReadString('\n')
	if err != nil {
		fail("oracle hello", err)
	}
	base, err := strconv.ParseUint(strings.TrimSpace(hello), 16, 64)
	if err != nil {
		fail("oracle base", err)
	}
	program := build(base, base+uint64(poolOffset))
	image := program.image
	if len(image) == 0 {
		plan, err := BuildLeaf(program.code, base, base+8192, base+32768, base+32768, 1)
		if err != nil {
			fail("oracle plan", err)
		}
		image = plan.Image
	}
	helper := differentialClobberCode()
	var header bytes.Buffer
	for _, n := range []uint32{uint32(len(program.code)), uint32(len(image)), uint32(len(helper)), uint32(len(program.pool)), poolOffset, uint32(len(inputs))} {
		binary.Write(&header, binary.LittleEndian, n)
	}
	header.Write(program.code)
	header.Write(image)
	header.Write(helper)
	if _, err := input.Write(header.Bytes()); err != nil {
		fail("oracle program", err)
	}
	response := make([]byte, 16+len(program.pool)*2)
	for sample, args := range inputs {
		var request bytes.Buffer
		for _, arg := range args {
			binary.Write(&request, binary.LittleEndian, arg)
		}
		request.Write(program.pool)
		if _, err := input.Write(request.Bytes()); err != nil {
			fail("oracle input", err)
		}
		if _, err := io.ReadFull(reader, response); err != nil {
			fail("oracle result", err)
		}
		want, data := program.model(args)
		original, clone := binary.LittleEndian.Uint64(response), binary.LittleEndian.Uint64(response[8:])
		if original != want || clone != want || !bytes.Equal(response[16:16+len(program.pool)], data) || !bytes.Equal(response[16+len(program.pool):], data) {
			fail(fmt.Sprintf("sample%d args=%x expected=%x original=%x clone=%x data_match=%t/%t code=%x", sample, args, want, original, clone, bytes.Equal(response[16:16+len(program.pool)], data), bytes.Equal(response[16+len(program.pool):], data), program.code), nil)
		}
	}
	input.Close()
	once.Do(func() { waitErr = command.Wait() })
	if waitErr != nil {
		t.Fatal("CPU oracle exit", waitErr, stderr.String())
	}
}

func TestGeneratedLeavesMatchCPUThroughWin64CallingConvention(t *testing.T) {
	path := compileCPUOracle(t)
	for program := int64(0); program < 64; program++ {
		t.Run(fmt.Sprintf("seed-%x", 0x5eed+program), func(t *testing.T) {
			random := rand.New(rand.NewSource(0x12340000 + program))
			inputs := make([][6]uint64, 64)
			for sample := range inputs {
				for arg := range inputs[sample] {
					inputs[sample][arg] = random.Uint64()
					if sample < 4 {
						inputs[sample][arg] = []uint64{0, ^uint64(0), 1 << 63, 0x5555555555555555}[sample]
					}
				}
			}
			runCPUOracle(t, path, 4096, inputs, func(base, pool uint64) cpuOracleProgram {
				code, data, model := differentialProgram(0x5eed+program, program%2 != 0)
				return cpuOracleProgram{code: code, pool: data, model: func(args [6]uint64) (uint64, []byte) { return model(args), data }}
			})
		})
	}
	t.Log("4096 CPU comparisons using ms_abi; does not validate Windows unwind/SEH")
}

func TestBitStringsMatchCPUDataAndCarryThroughWin64CallingConvention(t *testing.T) {
	path := compileCPUOracle(t)
	for _, c := range bitStringCPUCases() {
		t.Run(fmt.Sprintf("%d-%s-%x", c.width, c.mode, c.opcode), func(t *testing.T) {
			runCPUOracle(t, path, 65536, bitStringCPUInputs(), func(base, pool uint64) cpuOracleProgram {
				code := bitStringProgramForCase(c, base, pool)
				initial := bitStringCPUDataForCase(c)
				return cpuOracleProgram{code: code, pool: initial, model: func(args [6]uint64) (uint64, []byte) {
					return bitStringCPUExpected(initial, c.mode, c.width, c.opcode, args[0])
				}}
			})
		})
	}
}
