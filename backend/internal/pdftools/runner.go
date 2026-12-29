package pdftools

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
)

// RunRequest is the fully resolved invocation for one PDF tool run.
type RunRequest struct {
	Python       string
	Script       string
	JobDir       string
	SourcePath   string
	BundleDir    string
	ProgressPath string
	Env          []string
	Output       io.Writer
}

// RunOutcome is the result of one tool run. Err is set when the process could
// not be started or terminated abnormally; a normal non-zero exit reports its
// exit code with Err nil.
type RunOutcome struct {
	ExitCode int
	Err      error
}

// Runner executes the PDF tool. It is injectable so worker tests never need a
// real Python interpreter or network access.
type Runner interface {
	Run(ctx context.Context, req RunRequest) RunOutcome
}

// ExecRunner runs the configured Python script as a subprocess.
type ExecRunner struct{}

// BuildArgs returns the exact tool arguments. No --env-file flag is passed:
// provider settings arrive only through the controlled child environment.
func BuildArgs(req RunRequest) []string {
	return []string{
		req.Script,
		req.SourcePath,
		"--vision-llm",
		"-o", req.BundleDir,
		"--progress-file", req.ProgressPath,
	}
}

// BuildChildEnv builds a minimal child environment. Only namespaced provider
// settings are mapped to BASE_URL/MODEL_NAME/API_KEY; unrelated API process
// environment variables (database URL, session secret, mail/payment keys, etc.)
// are never inherited.
func BuildChildEnv(baseURL, modelName, apiKey, homeDir, tmpDir string) []string {
	pathValue := os.Getenv("PATH")
	if pathValue == "" {
		pathValue = "/usr/local/bin:/usr/bin:/bin"
	}
	return []string{
		"PATH=" + pathValue,
		"LANG=C.UTF-8",
		"PYTHONIOENCODING=utf-8",
		"PYTHONDONTWRITEBYTECODE=1",
		"HOME=" + homeDir,
		"TMPDIR=" + tmpDir,
		"BASE_URL=" + baseURL,
		"MODEL_NAME=" + modelName,
		"API_KEY=" + apiKey,
	}
}

func (ExecRunner) Run(ctx context.Context, req RunRequest) RunOutcome {
	cmd := exec.CommandContext(ctx, req.Python, BuildArgs(req)...)
	cmd.Dir = req.JobDir
	cmd.Env = req.Env
	if req.Output != nil {
		cmd.Stdout = req.Output
		cmd.Stderr = req.Output
	}
	configureProcessGroup(cmd)

	err := cmd.Run()
	if err == nil {
		return RunOutcome{ExitCode: 0}
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if code := exitErr.ExitCode(); code >= 0 {
			return RunOutcome{ExitCode: code}
		}
		// Killed by signal without a normal exit status. Context cancellation
		// and timeouts are classified by the worker before inspecting Err.
		return RunOutcome{ExitCode: -1, Err: err}
	}
	return RunOutcome{ExitCode: -1, Err: err}
}

// limitedBuffer keeps the most recent max bytes written to it. It is safe for
// concurrent stdout/stderr writes.
type limitedBuffer struct {
	buf []byte
	max int
	mu  sync.Mutex
}

func newLimitedBuffer(maxBytes int) *limitedBuffer {
	if maxBytes <= 0 {
		maxBytes = 64 << 10
	}
	return &limitedBuffer{buf: make([]byte, 0, min(maxBytes, 4096)), max: maxBytes}
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(p) >= b.max {
		b.buf = append(b.buf[:0], p[len(p)-b.max:]...)
		return len(p), nil
	}
	b.buf = append(b.buf, p...)
	if overflow := len(b.buf) - b.max; overflow > 0 {
		remaining := copy(b.buf, b.buf[overflow:])
		b.buf = b.buf[:remaining]
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

func (b *limitedBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.buf)
}
