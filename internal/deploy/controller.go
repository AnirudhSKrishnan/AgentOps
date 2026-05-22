package deploy

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// Result holds the output of a kubectl operation.
type Result struct {
	Output     string
	DurationMs int64
	Command    string
}

// Controller wraps kubectl to manage Kubernetes deployments.
// Assumes kubectl is on PATH and configured with appropriate kubeconfig.
type Controller struct {
	DefaultNamespace string
	KubeconfigPath   string
}

func New(namespace string) *Controller {
	if namespace == "" {
		namespace = "default"
	}
	return &Controller{DefaultNamespace: namespace}
}

// ApplyManifest runs "kubectl apply -f -" piping YAML from stdin.
func (c *Controller) ApplyManifest(ctx context.Context, namespace, manifest string) (Result, error) {
	return c.runWithStdin(ctx, strings.NewReader(manifest),
		"apply", "-f", "-", "-n", c.ns(namespace))
}

// RollbackDeployment runs "kubectl rollout undo deployment/<name>".
func (c *Controller) RollbackDeployment(ctx context.Context, namespace, name string) (Result, error) {
	return c.run(ctx, "rollout", "undo",
		fmt.Sprintf("deployment/%s", name), "-n", c.ns(namespace))
}

// RolloutStatus blocks until the rollout is done or the context is cancelled.
func (c *Controller) RolloutStatus(ctx context.Context, namespace, name string) (Result, error) {
	return c.run(ctx,
		"rollout", "status",
		fmt.Sprintf("deployment/%s", name),
		"-n", c.ns(namespace),
		"--timeout=120s",
	)
}

// Get runs "kubectl get <resource> [name]".
func (c *Controller) Get(ctx context.Context, namespace, resource, name, outputFmt string) (Result, error) {
	args := []string{"get", resource}
	if name != "" {
		args = append(args, name)
	}
	args = append(args, "-n", c.ns(namespace))
	if outputFmt != "" {
		args = append(args, "-o", outputFmt)
	}
	return c.run(ctx, args...)
}

// Describe runs "kubectl describe <resource> <name>".
func (c *Controller) Describe(ctx context.Context, namespace, resource, name string) (Result, error) {
	return c.run(ctx, "describe", resource, name, "-n", c.ns(namespace))
}

// Logs fetches pod logs, optionally scoped to a container.
func (c *Controller) Logs(ctx context.Context, namespace, pod, container string, tail int) (Result, error) {
	args := []string{"logs", pod, "-n", c.ns(namespace)}
	if container != "" {
		args = append(args, "-c", container)
	}
	if tail > 0 {
		args = append(args, fmt.Sprintf("--tail=%d", tail))
	}
	return c.run(ctx, args...)
}

func (c *Controller) ns(override string) string {
	if override != "" {
		return override
	}
	return c.DefaultNamespace
}

func (c *Controller) run(ctx context.Context, args ...string) (Result, error) {
	return c.runWithStdin(ctx, nil, args...)
}

func (c *Controller) runWithStdin(ctx context.Context, stdin io.Reader, args ...string) (Result, error) {
	cmdLine := "kubectl " + strings.Join(args, " ")
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	cmd.Stdin = stdin

	if c.KubeconfigPath != "" {
		cmd.Env = append([]string{"KUBECONFIG=" + c.KubeconfigPath}, cmd.Environ()...)
	}

	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	start := time.Now()
	err := cmd.Run()
	elapsed := time.Since(start).Milliseconds()

	res := Result{Output: buf.String(), DurationMs: elapsed, Command: cmdLine}
	if err != nil {
		return res, fmt.Errorf("kubectl: %w\n%s", err, strings.TrimSpace(buf.String()))
	}
	return res, nil
}
