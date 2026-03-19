package container

import (
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"

	"github.com/gorilla/websocket"
	"golang.org/x/sys/unix"
	"golang.org/x/term"

	lxd "github.com/canonical/lxd/client"
	"github.com/canonical/lxd/shared/api"
)

// LXDClient abstracts LXD operations for testing.
type LXDClient interface {
	GetInstance(name string) (*api.Instance, string, error)
	GetInstances(args lxd.GetInstancesArgs) ([]api.Instance, error)
	CreateInstance(instance api.InstancesPost) (lxd.Operation, error)
	CreateInstanceFromImage(source lxd.ImageServer, image api.Image, req api.InstancesPost) (lxd.RemoteOperation, error)
	UpdateInstance(name string, instance api.InstancePut, ETag string) (lxd.Operation, error)
	DeleteInstance(name string, force bool) (lxd.Operation, error)
	UpdateInstanceState(name string, state api.InstanceStatePut, ETag string) (lxd.Operation, error)
	ExecInstance(name string, exec api.InstanceExecPost, args *lxd.InstanceExecArgs) (lxd.Operation, error)
	CreateInstanceFile(name string, path string, args lxd.InstanceFileArgs) error
	GetImageAlias(name string) (*api.ImageAliasesEntry, string, error)
	CreateImage(image api.ImagesPost, args *lxd.ImageCreateArgs) (lxd.Operation, error)
	DeleteImage(fingerprint string) (lxd.Operation, error)
}

// lxdClientWrapper wraps the real LXD InstanceServer to satisfy our interface.
type lxdClientWrapper struct {
	server lxd.InstanceServer
}

func (w *lxdClientWrapper) GetInstance(name string) (*api.Instance, string, error) {
	return w.server.GetInstance(name)
}

func (w *lxdClientWrapper) GetInstances(args lxd.GetInstancesArgs) ([]api.Instance, error) {
	return w.server.GetInstances(args)
}

func (w *lxdClientWrapper) CreateInstance(instance api.InstancesPost) (lxd.Operation, error) {
	return w.server.CreateInstance(instance)
}

func (w *lxdClientWrapper) CreateInstanceFromImage(source lxd.ImageServer, image api.Image, req api.InstancesPost) (lxd.RemoteOperation, error) {
	return w.server.CreateInstanceFromImage(source, image, req)
}

func (w *lxdClientWrapper) UpdateInstance(name string, instance api.InstancePut, ETag string) (lxd.Operation, error) {
	return w.server.UpdateInstance(name, instance, ETag)
}

func (w *lxdClientWrapper) DeleteInstance(name string, force bool) (lxd.Operation, error) {
	return w.server.DeleteInstance(name, force)
}

func (w *lxdClientWrapper) UpdateInstanceState(name string, state api.InstanceStatePut, ETag string) (lxd.Operation, error) {
	return w.server.UpdateInstanceState(name, state, ETag)
}

func (w *lxdClientWrapper) ExecInstance(name string, exec api.InstanceExecPost, args *lxd.InstanceExecArgs) (lxd.Operation, error) {
	return w.server.ExecInstance(name, exec, args)
}

func (w *lxdClientWrapper) CreateInstanceFile(name string, path string, args lxd.InstanceFileArgs) error {
	return w.server.CreateInstanceFile(name, path, args)
}

func (w *lxdClientWrapper) GetImageAlias(name string) (*api.ImageAliasesEntry, string, error) {
	return w.server.GetImageAlias(name)
}

func (w *lxdClientWrapper) CreateImage(image api.ImagesPost, args *lxd.ImageCreateArgs) (lxd.Operation, error) {
	return w.server.CreateImage(image, args)
}

func (w *lxdClientWrapper) DeleteImage(fingerprint string) (lxd.Operation, error) {
	return w.server.DeleteImage(fingerprint)
}

// ConnectLXD connects to the local LXD daemon.
func ConnectLXD() (LXDClient, error) {
	socketPaths := []string{
		"/var/snap/lxd/common/lxd/unix.socket",
		"/var/lib/lxd/unix.socket",
	}

	for _, sock := range socketPaths {
		if _, err := os.Stat(sock); err == nil {
			server, err := lxd.ConnectLXDUnix(sock, nil)
			if err != nil {
				return nil, fmt.Errorf("connecting to LXD at %s: %w", sock, err)
			}
			return &lxdClientWrapper{server: server}, nil
		}
	}

	return nil, fmt.Errorf("LXD socket not found — is LXD installed and running?")
}

// Well-known LXD remote image servers.
var remoteServers = map[string]string{
	"ubuntu":               "https://cloud-images.ubuntu.com/releases/",
	"ubuntu-daily":         "https://cloud-images.ubuntu.com/daily/",
	"ubuntu-minimal":       "https://cloud-images.ubuntu.com/minimal/releases/",
	"ubuntu-minimal-daily": "https://cloud-images.ubuntu.com/minimal/daily/",
	"images":               "https://images.linuxcontainers.org",
}

// LaunchInstance creates an instance from a local or remote image.
// Image spec can be "alias" (local) or "remote:alias" (e.g. "ubuntu:24.04").
func LaunchInstance(client LXDClient, name, imageSpec string) error {
	remote, alias, isRemote := strings.Cut(imageSpec, ":")
	if !isRemote {
		// Local image
		alias = remote
		op, err := client.CreateInstance(api.InstancesPost{
			Name: name,
			Source: api.InstanceSource{
				Type:  "image",
				Alias: alias,
			},
		})
		if err != nil {
			return fmt.Errorf("creating instance from local image %q: %w", alias, err)
		}
		return op.Wait()
	}

	// Remote image
	serverURL, ok := remoteServers[remote]
	if !ok {
		return fmt.Errorf("unknown remote %q — known remotes: ubuntu, ubuntu-daily, ubuntu-minimal, images", remote)
	}

	imgServer, err := lxd.ConnectSimpleStreams(serverURL, nil)
	if err != nil {
		return fmt.Errorf("connecting to remote %q: %w", remote, err)
	}

	// Resolve alias to image
	imgAlias, _, err := imgServer.GetImageAlias(alias)
	if err != nil {
		return fmt.Errorf("image %q not found on remote %q: %w", alias, remote, err)
	}

	img, _, err := imgServer.GetImage(imgAlias.Target)
	if err != nil {
		return fmt.Errorf("getting image %q: %w", alias, err)
	}

	op, err := client.CreateInstanceFromImage(imgServer, *img, api.InstancesPost{
		Name: name,
	})
	if err != nil {
		return fmt.Errorf("creating instance from %s: %w", imageSpec, err)
	}
	return op.Wait()
}

// ListLBContainers returns all instances created by lincubate.
func ListLBContainers(client LXDClient) ([]api.Instance, error) {
	instances, err := client.GetInstances(lxd.GetInstancesArgs{
		InstanceType: api.InstanceTypeContainer,
	})
	if err != nil {
		return nil, fmt.Errorf("listing instances: %w", err)
	}

	var result []api.Instance
	for _, inst := range instances {
		if inst.Config["user.lincubate"] == "true" {
			result = append(result, inst)
		}
	}
	return result, nil
}

// ContainerExists checks if a container with the given name exists.
func ContainerExists(client LXDClient, name string) bool {
	_, _, err := client.GetInstance(name)
	return err == nil
}

// ContainerRunning checks if a container is in the Running state.
func ContainerRunning(client LXDClient, name string) bool {
	inst, _, err := client.GetInstance(name)
	if err != nil {
		return false
	}
	return inst.StatusCode == api.Running
}

// ExecSimple runs a command in the container and returns combined output + exit code.
func ExecSimple(client LXDClient, name string, cmd []string) (string, int, error) {
	var buf strings.Builder

	execPost := api.InstanceExecPost{
		Command:     cmd,
		WaitForWS:   true,
		Interactive: false,
	}

	execArgs := &lxd.InstanceExecArgs{
		Stdout: &buf,
		Stderr: &buf,
	}

	op, err := client.ExecInstance(name, execPost, execArgs)
	if err != nil {
		return "", -1, fmt.Errorf("exec in %s: %w", name, err)
	}

	if err := op.Wait(); err != nil {
		return buf.String(), -1, fmt.Errorf("waiting for exec: %w", err)
	}

	metadata := op.Get()
	exitCode := 0
	if code, ok := metadata.Metadata["return"].(float64); ok {
		exitCode = int(code)
	}

	return buf.String(), exitCode, nil
}

// ExecOpts configures optional fields for interactive exec.
type ExecOpts struct {
	User        uint32
	Group       uint32
	Cwd         string
	Environment map[string]string
}

// ExecInteractive runs an interactive command with TTY in the container.
func ExecInteractive(client LXDClient, name string, cmd []string, opts *ExecOpts) error {
	stdinFd := int(os.Stdin.Fd())
	stdoutFd := int(os.Stdout.Fd())

	// Put terminal in raw mode if it's a TTY
	if term.IsTerminal(stdinFd) {
		oldState, err := term.MakeRaw(stdinFd)
		if err != nil {
			return fmt.Errorf("setting raw terminal: %w", err)
		}
		defer term.Restore(stdinFd, oldState)
	}

	// Get current terminal dimensions
	var width, height int
	if term.IsTerminal(stdoutFd) {
		w, h, err := term.GetSize(stdoutFd)
		if err == nil {
			width = w
			height = h
		}
	}

	execPost := api.InstanceExecPost{
		Command:     cmd,
		WaitForWS:   true,
		Interactive: true,
		Width:       width,
		Height:      height,
	}

	if opts != nil {
		execPost.User = opts.User
		execPost.Group = opts.Group
		execPost.Cwd = opts.Cwd
		execPost.Environment = opts.Environment
	}

	done := make(chan struct{})
	execArgs := &lxd.InstanceExecArgs{
		Stdin:    os.Stdin,
		Stdout:   os.Stdout,
		Stderr:   os.Stderr,
		DataDone: make(chan bool),
		Control:  controlHandler(stdoutFd, done),
	}

	op, err := client.ExecInstance(name, execPost, execArgs)
	if err != nil {
		return fmt.Errorf("interactive exec in %s: %w", name, err)
	}

	err = op.Wait()

	// Signal control handler to exit, then wait for I/O to flush
	close(done)
	<-execArgs.DataDone

	return err
}

// controlHandler returns a function that forwards signals and window resizes
// over the LXD control websocket.
func controlHandler(stdoutFd int, done <-chan struct{}) func(conn *websocket.Conn) {
	return func(control *websocket.Conn) {
		ch := make(chan os.Signal, 10)
		signal.Notify(ch,
			unix.SIGWINCH,
			unix.SIGTERM,
			unix.SIGINT,
			unix.SIGHUP,
			unix.SIGQUIT,
		)
		defer signal.Stop(ch)

		closeMsg := websocket.FormatCloseMessage(websocket.CloseNormalClosure, "")
		defer control.WriteMessage(websocket.CloseMessage, closeMsg)

		for {
			select {
			case <-done:
				return
			case sig := <-ch:
				switch sig {
				case unix.SIGWINCH:
					w, h, err := term.GetSize(stdoutFd)
					if err != nil {
						continue
					}
					control.WriteJSON(api.InstanceExecControl{
						Command: "window-resize",
						Args: map[string]string{
							"width":  strconv.Itoa(w),
							"height": strconv.Itoa(h),
						},
					})

				default:
					control.WriteJSON(api.InstanceExecControl{
						Command: "signal",
						Signal:  int(sig.(unix.Signal)),
					})
				}
			}
		}
	}
}

// PushFile copies a host file into the container.
func PushFile(client LXDClient, containerName, hostPath, containerPath string, uid, gid int64) error {
	f, err := os.Open(hostPath)
	if err != nil {
		return err
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return err
	}

	mode := int(stat.Mode().Perm())

	return client.CreateInstanceFile(containerName, containerPath, lxd.InstanceFileArgs{
		Content:   f,
		UID:       uid,
		GID:       gid,
		Mode:      mode,
		Type:      "file",
		WriteMode: "overwrite",
	})
}

// PushContent writes content directly into a file in the container.
func PushContent(client LXDClient, containerName, containerPath, content string, uid, gid int64, mode int) error {
	return client.CreateInstanceFile(containerName, containerPath, lxd.InstanceFileArgs{
		Content:   strings.NewReader(content),
		UID:       uid,
		GID:       gid,
		Mode:      mode,
		Type:      "file",
		WriteMode: "overwrite",
	})
}
