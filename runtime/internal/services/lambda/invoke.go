package lambda

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	osexec "os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	invocationTypeRequestResponse = "RequestResponse"
	invocationTypeEvent           = "Event"
	headerInvocationType          = "X-Amz-Invocation-Type"
	headerFunctionError           = "X-Amz-Function-Error"
	headerLogResult               = "X-Amz-Log-Result"
	headerExecutedVersion         = "X-Amz-Executed-Version"
)

// nodeBootstrap invokes a Node.js handler; event JSON on stdin, result JSON on stdout.
const nodeBootstrap = `const fs = require('fs');
const event = JSON.parse(fs.readFileSync(0, 'utf8'));
const modPath = process.env.SIMULITH_HANDLER_MODULE;
const exportName = process.env.SIMULITH_HANDLER_EXPORT;
const mod = require('./' + modPath);
const handler = mod[exportName];
if (typeof handler !== 'function') {
  process.stderr.write('Handler is not a function: ' + exportName);
  process.exit(1);
}
const deadline = Date.now() + parseInt(process.env.SIMULITH_REMAINING_MS || '3000', 10);
const context = {
  functionName: process.env.AWS_LAMBDA_FUNCTION_NAME || '',
  functionVersion: '$LATEST',
  invokedFunctionArn: process.env.AWS_LAMBDA_FUNCTION_ARN || '',
  memoryLimitInMB: process.env.AWS_LAMBDA_FUNCTION_MEMORY_SIZE || '128',
  awsRequestId: process.env.AWS_REQUEST_ID || 'simulith-local',
  getRemainingTimeInMillis: () => Math.max(0, deadline - Date.now()),
};
function invokeHandler() {
  return new Promise((resolve, reject) => {
    let settled = false;
    const callback = (err, result) => {
      if (settled) return;
      settled = true;
      if (err) reject(err);
      else resolve(result);
    };
    try {
      const ret = handler(event, context, callback);
      if (ret != null && typeof ret.then === 'function') {
        ret.then(
          (val) => {
            if (!settled) {
              settled = true;
              resolve(val);
            }
          },
          (err) => {
            if (!settled) {
              settled = true;
              reject(err);
            }
          },
        );
      } else if (handler.length < 3 && ret !== undefined) {
        settled = true;
        resolve(ret);
      }
    } catch (err) {
      if (!settled) reject(err);
    }
  });
}
Promise.resolve(invokeHandler())
  .then((result) => {
    process.stdout.write(JSON.stringify(result === undefined ? null : result));
  })
  .catch((err) => {
    process.stderr.write(err && err.stack ? err.stack : String(err));
    process.exit(1);
  });
`

// pythonBootstrap invokes a Python handler; event JSON on stdin, result JSON on stdout.
const pythonBootstrap = `import importlib
import json
import os
import sys

event = json.load(sys.stdin)
module_name = os.environ["SIMULITH_HANDLER_MODULE"]
attr_name = os.environ["SIMULITH_HANDLER_EXPORT"]
mod = importlib.import_module(module_name)
handler = getattr(mod, attr_name)
if not callable(handler):
    sys.stderr.write(f"Handler is not callable: {attr_name}")
    sys.exit(1)

class Context:
    def __init__(self):
        self.function_name = os.environ.get("AWS_LAMBDA_FUNCTION_NAME", "")
        self.function_version = "$LATEST"
        self.invoked_function_arn = os.environ.get("AWS_LAMBDA_FUNCTION_ARN", "")
        self.memory_limit_in_mb = os.environ.get("AWS_LAMBDA_FUNCTION_MEMORY_SIZE", "128")
        self.aws_request_id = os.environ.get("AWS_REQUEST_ID", "simulith-local")
        self._deadline = __import__("time").time() * 1000 + float(os.environ.get("SIMULITH_REMAINING_MS", "3000"))

    def get_remaining_time_in_millis(self):
        return max(0, int(self._deadline - __import__("time").time() * 1000))

ctx = Context()
try:
    result = handler(event, ctx)
    sys.stdout.write(json.dumps(result))
except Exception as exc:
    sys.stderr.write(str(exc))
    sys.exit(1)
`

type invokeOutcome struct {
	payload      []byte
	logs         []byte
	functionErr  string // Unhandled or Handled
	statusCode   int
}

func parseHandler(handler string) (module, export string, err error) {
	handler = strings.TrimSpace(handler)
	if handler == "" {
		return "", "", errors.New("handler is empty")
	}
	idx := strings.LastIndex(handler, ".")
	if idx <= 0 || idx == len(handler)-1 {
		return "", "", fmt.Errorf("invalid handler format: %q", handler)
	}
	return handler[:idx], handler[idx+1:], nil
}

func nodeHandlerModuleExists(workDir, module string) bool {
	module = strings.TrimPrefix(filepath.ToSlash(module), "./")
	for _, rel := range []string{module + ".js", module + ".mjs", filepath.Join(module, "index.js")} {
		if _, err := os.Stat(filepath.Join(workDir, filepath.FromSlash(rel))); err == nil {
			return true
		}
	}
	return false
}

// resolveNodeHandlerModule maps Serverless handler paths to the flattened
// handler.js layout produced by serverless-package-external.
func resolveNodeHandlerModule(workDir, module string) string {
	if nodeHandlerModuleExists(workDir, module) {
		return module
	}
	if nodeHandlerModuleExists(workDir, "handler") {
		return "handler"
	}
	return module
}

func runtimeFamily(runtime string) (string, error) {
	r := strings.TrimSpace(runtime)
	if strings.HasPrefix(r, "nodejs") {
		return "nodejs", nil
	}
	if strings.HasPrefix(r, "python") {
		return "python", nil
	}
	if strings.HasPrefix(r, "java") {
		return "java", nil
	}
	if isProvidedRuntime(r) {
		return "provided", nil
	}
	return "", fmt.Errorf("unsupported runtime %q for invoke (nodejs*, python*, java*, and provided* only)", runtime)
}

func isProvidedRuntime(runtime string) bool {
	switch runtime {
	case "provided", "provided.al2", "provided.al2023":
		return true
	default:
		return false
	}
}

func findBootstrapBinary(workDir string) (string, error) {
	candidates := []string{"bootstrap"}
	if goruntime.GOOS == "windows" {
		candidates = append([]string{"bootstrap.exe"}, candidates...)
	}
	for _, name := range candidates {
		p := filepath.Join(workDir, name)
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			continue
		}
		if goruntime.GOOS != "windows" {
			if err := os.Chmod(p, info.Mode()|0o111); err != nil {
				return "", err
			}
		}
		return p, nil
	}
	return "", fmt.Errorf("bootstrap executable not found in deployment package")
}

func (h *Handler) InvokeSync(ctx context.Context, functionName string, event []byte) (*invokeOutcome, error) {
	fn, err := h.Store.GetFunction(ctx, functionName)
	if err != nil {
		return nil, err
	}
	exec := h.Executor
	if exec == nil {
		exec = OSExecutor{}
	}
	start := time.Now()
	requestID := uuid.NewString()
	out, err := h.runInvoke(ctx, exec, fn, event, h.Region)
	if err != nil {
		return nil, err
	}
	h.publishInvokeLogs(ctx, fn, out, time.Since(start), requestID)
	return out, nil
}

func (h *Handler) invokeFunction(w http.ResponseWriter, r *http.Request, name string) {
	invType := r.Header.Get(headerInvocationType)
	if invType == "" {
		invType = invocationTypeRequestResponse
	}
	switch invType {
	case invocationTypeRequestResponse:
		// continue
	case invocationTypeEvent:
		eventPayload, err := readEventPayload(r.Body)
		if err != nil {
			writeError(w, http.StatusBadRequest, "InvalidRequestContentException", err.Error())
			return
		}
		fn, err := h.Store.GetFunction(r.Context(), name)
		if err != nil {
			if errors.Is(err, state.ErrFunctionNotFound) {
				writeError(w, http.StatusNotFound, "ResourceNotFoundException",
					fmt.Sprintf("Function not found: %s", h.functionArn(name)))
				return
			}
			h.Logger.Error("lambda invoke: get function", "name", name, "error", err)
			writeError(w, http.StatusInternalServerError, "ServiceException", "invoke failed")
			return
		}
		exec := h.Executor
		if exec == nil {
			exec = OSExecutor{}
		}
		h.invokeAsyncBackground(fn, eventPayload, exec)
		w.Header().Set(headerExecutedVersion, "$LATEST")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		return
	default:
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException",
			fmt.Sprintf("Unsupported InvocationType: %s", invType))
		return
	}

	eventPayload, err := readEventPayload(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "InvalidRequestContentException", err.Error())
		return
	}

	outcome, err := h.InvokeSync(r.Context(), name, eventPayload)
	if err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function not found: %s", h.functionArn(name)))
			return
		}
		var paramErr *invalidParamError
		if errors.As(err, &paramErr) {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", paramErr.Error())
			return
		}
		h.Logger.Error("lambda invoke: run failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "invoke failed")
		return
	}

	w.Header().Set(headerExecutedVersion, "$LATEST")
	if len(outcome.logs) > 0 {
		w.Header().Set(headerLogResult, base64.StdEncoding.EncodeToString(outcome.logs))
	}
	if outcome.functionErr != "" {
		w.Header().Set(headerFunctionError, outcome.functionErr)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(outcome.payload)
}

// invokeAsyncBackground runs the handler after an Event (async) invoke returns 202.
func (h *Handler) invokeAsyncBackground(fn state.LambdaFunction, event []byte, exec CommandRunner) {
	go func() {
		ctx := context.Background()
		start := time.Now()
		requestID := uuid.NewString()
		out, err := h.runInvoke(ctx, exec, fn, event, h.Region)
		if err != nil {
			h.Logger.Error("lambda async invoke failed", "name", fn.FunctionName, "error", err)
			return
		}
		h.publishInvokeLogs(ctx, fn, out, time.Since(start), requestID)
	}()
}

func readEventPayload(body io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(body)
	if err != nil {
		return nil, fmt.Errorf("failed to read request body")
	}
	if len(raw) == 0 {
		return []byte("{}"), nil
	}
	if !json.Valid(raw) {
		return nil, fmt.Errorf("request body must be valid JSON")
	}
	return raw, nil
}

type invalidParamError struct{ msg string }

func (e *invalidParamError) Error() string { return e.msg }

func (h *Handler) runInvoke(ctx context.Context, runner CommandRunner, fn state.LambdaFunction, event []byte, region string) (*invokeOutcome, error) {
	family, err := runtimeFamily(fn.Runtime)
	if err != nil {
		return nil, &invalidParamError{msg: err.Error()}
	}

	zipPath := filepath.Join(h.Store.LambdaDataDir(), fn.FunctionName, "code.zip")
	zipBytes, err := os.ReadFile(zipPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("function code zip missing")
		}
		return nil, err
	}

	workDir, err := runner.MkdirTemp("", "simulith-lambda-"+fn.FunctionName+"-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = runner.RemoveAll(workDir) }()

	if err := h.extractFunctionLayers(ctx, fn, workDir); err != nil {
		return nil, err
	}

	if err := extractZip(zipBytes, workDir); err != nil {
		return nil, err
	}

	timeout := fn.Timeout
	if timeout <= 0 {
		timeout = 3
	}
	invokeCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()

	env := os.Environ()
	env = append(env, lambdaInvokeEnv(h, fn, region)...)
	env = append(env, nodeModuleEnvPaths(workDir, family)...)

	var cmd *osexec.Cmd
	switch family {
	case "provided":
		bootstrapPath, err := findBootstrapBinary(workDir)
		if err != nil {
			return nil, &invalidParamError{msg: err.Error()}
		}
		cmd = runner.CommandContext(invokeCtx, bootstrapPath)
	case "nodejs", "python":
		module, export, err := parseHandler(fn.Handler)
		if err != nil {
			return nil, &invalidParamError{msg: err.Error()}
		}
		module = resolveNodeHandlerModule(workDir, module)
		env = append(env,
			"SIMULITH_HANDLER_MODULE="+module,
			"SIMULITH_HANDLER_EXPORT="+export,
			fmt.Sprintf("SIMULITH_REMAINING_MS=%d", timeout*1000),
		)
		var cmdName string
		var bootstrapName string
		var bootstrapBody string
		switch family {
		case "nodejs":
			cmdName, err = runner.LookPath("node")
			if err != nil {
				return nil, &invalidParamError{msg: "node runtime not available on PATH"}
			}
			bootstrapName = "_simulith_invoke.js"
			bootstrapBody = nodeBootstrap
		case "python":
			cmdName, err = lookPythonExecutable(runner)
			if err != nil {
				return nil, &invalidParamError{msg: "python3 runtime not available on PATH"}
			}
			bootstrapName = "_simulith_invoke.py"
			bootstrapBody = pythonBootstrap
		default:
			return nil, &invalidParamError{msg: "unsupported runtime family"}
		}
		bootstrapPath := filepath.Join(workDir, bootstrapName)
		if err := os.WriteFile(bootstrapPath, []byte(bootstrapBody), 0o644); err != nil {
			return nil, err
		}
		cmd = runner.CommandContext(invokeCtx, cmdName, bootstrapPath)
	case "java":
		className, methodName, err := parseJavaHandler(fn.Handler)
		if err != nil {
			return nil, &invalidParamError{msg: err.Error()}
		}
		cmdName, err := runner.LookPath("java")
		if err != nil {
			return nil, &invalidParamError{msg: "java runtime not available on PATH"}
		}
		bootstrapDir := filepath.Join(workDir, "_simulith_java_bootstrap")
		if err := materializeJavaBootstrap(bootstrapDir); err != nil {
			return nil, fmt.Errorf("java bootstrap: %w", err)
		}
		env = append(env,
			"SIMULITH_HANDLER_CLASS="+className,
			"SIMULITH_HANDLER_METHOD="+methodName,
			fmt.Sprintf("SIMULITH_REMAINING_MS=%d", timeout*1000),
		)
		cp := buildJavaClasspath(workDir, bootstrapDir)
		cmd = runner.CommandContext(invokeCtx, cmdName, "-cp", cp, "Bootstrap")
	default:
		return nil, &invalidParamError{msg: "unsupported runtime family"}
	}

	cmd.Dir = workDir
	cmd.Env = env
	cmd.Stdin = strings.NewReader(string(event))

	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()

	stdoutStr := stdout.String()
	stderrStr := stderr.String()

	out := &invokeOutcome{logs: mergeInvokeLogBytes(stdoutStr, stderrStr, "")}

	if errors.Is(invokeCtx.Err(), context.DeadlineExceeded) {
		out.functionErr = "Unhandled"
		out.payload = mustJSON(map[string]string{
			"errorType":    "Sandbox.Timedout",
			"errorMessage": fmt.Sprintf("Task timed out after %d.00 seconds", timeout),
		})
		return out, nil
	}

	if runErr != nil {
		out.functionErr = "Unhandled"
		msg := strings.TrimSpace(stderrStr)
		if msg == "" {
			msg = runErr.Error()
		}
		out.payload = mustJSON(map[string]string{
			"errorType":    "Error",
			"errorMessage": msg,
		})
		return out, nil
	}

	result := strings.TrimSpace(stdoutStr)
	if result == "" {
		result = "null"
	}
	if !json.Valid([]byte(result)) {
		out.functionErr = "Unhandled"
		out.payload = mustJSON(map[string]string{
			"errorType":    "Error",
			"errorMessage": "handler returned non-JSON output",
		})
		return out, nil
	}

	out.logs = mergeInvokeLogBytes(stdoutStr, stderrStr, result)
	out.payload = []byte(result)
	return out, nil
}

// mergeInvokeLogBytes builds LogResult and CloudWatch user lines: stderr plus stdout
// except the final handler JSON result (Node console.log / Python print stay in stdout).
func mergeInvokeLogBytes(stdout, stderr, resultJSON string) []byte {
	var b strings.Builder
	if s := strings.TrimRight(stderr, "\n"); s != "" {
		b.WriteString(s)
	}
	stdout = strings.TrimSuffix(stdout, "\n")
	if stdout == "" {
		return []byte(b.String())
	}
	lines := strings.Split(stdout, "\n")
	end := len(lines)
	if resultJSON != "" && end > 0 && strings.TrimSpace(lines[end-1]) == resultJSON {
		end--
	}
	for i := 0; i < end; i++ {
		line := lines[i]
		if line == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(line)
	}
	return []byte(b.String())
}

func lambdaInvokeEnv(h *Handler, fn state.LambdaFunction, region string) []string {
	if region == "" {
		region = defaultRegion
	}
	env := map[string]string{
		"AWS_LAMBDA_FUNCTION_NAME": fn.FunctionName,
		"AWS_LAMBDA_FUNCTION_ARN":  fn.FunctionArn,
		"AWS_LAMBDA_FUNCTION_MEMORY_SIZE": fmt.Sprintf("%d", fn.MemorySize),
		"AWS_LAMBDA_RUNTIME_API":   "127.0.0.1",
		"AWS_EXECUTION_ENV":        "AWS_Lambda_" + fn.Runtime,
		"AWS_REGION":               region,
		"LAMBDA_TASK_ROOT":         "/var/task",
		"LAMBDA_RUNTIME_DIR":       "/var/runtime",
	}
	for k, v := range fn.Environment {
		env[k] = v
	}
	if h != nil && h.endpointURL != "" {
		// Local invoke: route AWS SDK v2/v3 and legacy ENDPOINT/ACCESS_KEY_ID env vars to Simulith.
		env["AWS_ENDPOINT_URL"] = h.endpointURL
		env["ENDPOINT"] = h.endpointURL
		env["AWS_ACCESS_KEY_ID"] = "test"
		env["AWS_SECRET_ACCESS_KEY"] = "test"
		env["ACCESS_KEY_ID"] = "test"
		env["SECRET_ACCESS_KEY"] = "test"
	}
	vars := make([]string, 0, len(env))
	for k, v := range env {
		vars = append(vars, k+"="+v)
	}
	return vars
}

func lambdaEndpointURL(host, port string) string {
	if host == "" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = "4566"
	}
	switch host {
	case "0.0.0.0", "::", "[::]":
		host = "127.0.0.1"
	}
	return fmt.Sprintf("http://%s:%s", host, port)
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
