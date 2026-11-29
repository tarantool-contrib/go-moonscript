package emmyoracle

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed harness.lua
var harness string

// Status is the outcome of a claim.
type Status string

// The outcomes.
const (
	OK   Status = "OK"
	Fail Status = "FAIL"
	Skip Status = "SKIP" // not checked: why in Result.Detail
)

// Result is the outcome of a claim.
type Result struct {
	Claim  Claim
	Status Status
	Detail string
}

// Report is the outcome of the claims of a module.
type Report struct {
	// Loaded tells the module loaded; LoadError is why not.
	Loaded    bool
	LoadError string
	Results   []Result
}

// ErrCalibration is the error of Run on a LuaJIT whose bytecode or debug
// information is not the harness's (its calibration fails).
var ErrCalibration = errors.New("emmyoracle: the calibration of the harness fails on this LuaJIT")

// Options are the options of Run.
type Options struct {
	// LuaJIT is the command (default "luajit").
	LuaJIT string
	// Factories is a Lua file of the constructors' arguments by module and
	// class name (see harness.lua), "" for none.
	Factories string
	// Timeout bounds the run (default 30s).
	Timeout time.Duration
	// Work is a directory for the job files (default os.TempDir()).
	Work string
	// File is the module's file, loaded as require's loader would load
	// it ("": require's loader finds it on package.path by its name).
	File string
	// Paths are the roots of package.path (default dir).
	Paths []string
	// Instructions bounds the instructions of the module's loading (default
	// 10 million).
	Instructions int
}

// Run loads the module (its compiled Lua under dir, as require finds it
// on package.path dir/?.lua) in a LuaJIT process of its own and checks
// the claims.
func Run(dir, module string, claims []Claim, opts Options) (*Report, error) {
	if opts.LuaJIT == "" {
		opts.LuaJIT = "luajit"
	}
	if opts.Timeout == 0 {
		opts.Timeout = 30 * time.Second
	}
	work, err := os.MkdirTemp(opts.Work, "emmyoracle")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(work) }()
	h := filepath.Join(work, "harness.lua")
	if err := os.WriteFile(h, []byte(harness), 0o644); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	var factories string
	if opts.Factories != "" {
		if factories, err = filepath.Abs(opts.Factories); err != nil {
			return nil, err
		}
	}
	job := filepath.Join(work, "job.lua")
	text := jobLua(abs, module, claims, factories)
	if opts.File != "" || opts.Paths != nil || opts.Instructions > 0 {
		var extra strings.Builder
		if opts.File != "" {
			f, err := filepath.Abs(opts.File)
			if err != nil {
				return nil, err
			}
			fmt.Fprintf(&extra, "  file = %s,\n", luaString(f))
		}
		if opts.Paths != nil {
			fmt.Fprintf(&extra, "  paths = %s,\n", luaList(opts.Paths))
		}
		if opts.Instructions > 0 {
			fmt.Fprintf(&extra, "  instructions = %d,\n", opts.Instructions)
		}
		text = strings.Replace(text, "return {\n", "return {\n"+extra.String(), 1)
	}
	if err := os.WriteFile(job, []byte(text), 0o644); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), opts.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, opts.LuaJIT, "-joff", h, job)
	cmd.Dir = work
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	runErr := cmd.Run()
	rep := &Report{}
	sc := bufio.NewScanner(&out)
	sc.Buffer(nil, 1<<20)
	calibrated := false
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "CAL ok":
			calibrated = true
		case strings.HasPrefix(line, "CAL fail"):
			return nil, fmt.Errorf("%w: %s", ErrCalibration, line)
		case line == "LOAD ok":
			rep.Loaded = true
		case strings.HasPrefix(line, "LOAD fail"):
			rep.LoadError = strings.TrimPrefix(line, "LOAD fail ")
		default:
			n, rest, _ := strings.Cut(line, " ")
			i, err := strconv.Atoi(n)
			if err != nil || i < 1 || i > len(claims) {
				return nil, fmt.Errorf("emmyoracle: harness output %q", line)
			}
			status, detail, _ := strings.Cut(rest, " ")
			rep.Results = append(rep.Results, Result{Claim: claims[i-1], Status: Status(status), Detail: detail})
		}
	}
	if !calibrated || runErr != nil && rep.LoadError == "" && len(rep.Results) < len(claims) {
		return nil, fmt.Errorf("emmyoracle: %s %s: %w: %s", module, opts.LuaJIT, runErr, strings.TrimSpace(stderr.String()))
	}
	if rep.Loaded && len(rep.Results) != len(claims) {
		return nil, fmt.Errorf("emmyoracle: %s: %d results of %d claims: %s", module, len(rep.Results), len(claims), strings.TrimSpace(stderr.String()))
	}
	return rep, nil
}

// jobLua is the job file of the harness.
func jobLua(dir, module string, claims []Claim, factories string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "return {\n  dir = %s,\n  module = %s,\n", luaString(dir), luaString(module))
	if factories != "" {
		fmt.Fprintf(&b, "  factories = %s,\n", luaString(factories))
	}
	b.WriteString("  claims = {\n")
	for _, c := range claims {
		fmt.Fprintf(&b, "    { kind = %s, root = %s, path = %s", luaString(c.Kind), luaString(c.At.Root), luaList(c.At.Path))
		switch c.Kind {
		case "func":
			fmt.Fprintf(&b, ", params = %d, vararg = %t, rets = %t, fixed = %d, more = %t", c.Params, c.Vararg, c.Rets, c.Fixed, c.More)
		case "same":
			fmt.Fprintf(&b, ", other_root = %s, other_path = %s", luaString(c.Other.Root), luaList(c.Other.Path))
		case "instance":
			fmt.Fprintf(&b, ", fields = %s", luaList(c.Fields))
		}
		b.WriteString(" },\n")
	}
	b.WriteString("  },\n}\n")
	return b.String()
}

func luaString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20 || c >= 0x7f:
			fmt.Fprintf(&b, "\\%03d", c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func luaList(ss []string) string {
	parts := make([]string, len(ss))
	for i, s := range ss {
		parts[i] = luaString(s)
	}
	return "{" + strings.Join(parts, ", ") + "}"
}
