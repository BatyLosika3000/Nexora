package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func stagingRoot() string { return filepath.Join(appDir(), "updates") }
func cleanStaging() {
	entries, _ := os.ReadDir(stagingRoot())
	for _, f := range entries {
		if !f.IsDir() || !strings.HasPrefix(f.Name(), "release-") {
			continue
		}
		if info, e := f.Info(); e == nil && time.Since(info.ModTime()) > 24*time.Hour {
			os.RemoveAll(filepath.Join(stagingRoot(), f.Name()))
		}
	}
}

// Only the newly verified executable installs its own embedded extension and DLL.
// The parent keeps running until the helper confirms it can wait on it.
func applyStaged() {
	if len(os.Args) != 4 || os.Args[2] != appVersion {
		return
	}
	src, e := os.Executable()
	dir := filepath.Dir(src)
	if e != nil || !strings.EqualFold(filepath.Dir(dir), stagingRoot()) || !strings.HasPrefix(filepath.Base(dir), "release-") || filepath.Base(src) != appBinary {
		return
	}
	dll, e := os.ReadFile(filepath.Join(dir, radioBinary))
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(dll)) != radioDLLSHA256 {
		return
	}
	pid, e := strconv.ParseUint(os.Args[3], 10, 32)
	if e != nil {
		return
	}
	h, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if e != nil {
		return
	}
	defer windows.CloseHandle(h)
	fmt.Fprintln(os.Stdout, "ready")
	line, e := bufio.NewReader(io.LimitReader(os.Stdin, 16)).ReadString('\n')
	if e != nil || line != "apply\n" {
		return
	}
	if r, e := windows.WaitForSingleObject(h, 30000); e != nil || r != 0 {
		dialog("Nexora — update timed out", 16)
		return
	}
	start := func() error {
		cmd := exec.Command(installedPath(), "--updated")
		cmd.Dir = appDir()
		if e := cmd.Start(); e != nil {
			return e
		}
		cmd.Process.Release()
		return nil
	}
	for i := 0; i < 5; i++ {
		if e = installAndStart(src, appDir(), radioDLLSHA256, start); e == nil {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	dialog("Nexora — "+e.Error(), 16)
	_ = start()
}
func prepareRestart(dir, version string) (func(bool) bool, error) {
	cmd := exec.Command(filepath.Join(dir, appBinary), "--apply-update", version, strconv.Itoa(os.Getpid()))
	cmd.Dir = dir
	in, e := cmd.StdinPipe()
	if e != nil {
		return nil, e
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		in.Close()
		return nil, e
	}
	if e = cmd.Start(); e != nil {
		in.Close()
		out.Close()
		return nil, e
	}
	ready := make(chan bool, 1)
	go func() {
		line, _ := bufio.NewReader(io.LimitReader(out, 16)).ReadString('\n')
		ready <- line == "ready\n"
	}()
	finish := func(apply bool) bool {
		if apply {
			_, e = io.WriteString(in, "apply\n")
		}
		in.Close()
		out.Close()
		if !apply || e != nil {
			cmd.Process.Kill()
			cmd.Wait()
			return false
		}
		go cmd.Wait()
		return true
	}
	select {
	case ok := <-ready:
		if ok {
			return finish, nil
		}
	case <-time.After(15 * time.Second):
	}
	finish(false)
	return nil, errUnsafe
}

type updateStatus struct {
	Phase   string `json:"phase"`
	Version string `json:"version"`
	Auto    bool   `json:"auto"`
	Detail  string `json:"detail"`
	offer   updateOffer
}

func (u *updateStatus) check(post func(func())) {
	if u.Phase == "checking" || u.Phase == "loading" {
		return
	}
	u.Phase = "checking"
	u.Detail = ""
	go func() {
		offer, e := findUpdate(context.Background())
		post(func() {
			if e != nil {
				u.Phase = "error"
				u.Detail = gitError(e)
				u.offer = updateOffer{}
				u.Version = ""
				if errors.Is(e, errUnsafe) {
					u.Phase = "unsafe"
				}
				return
			}
			u.offer = offer
			u.Version = offer.Version
			u.Phase = "current"
			if u.Version != "" {
				u.Phase = "available"
			}
		})
	}()
}
func (u *updateStatus) install(version string, post func(func()), blocked func() bool, exit func()) {
	if version == "" || version != u.offer.Version || u.Phase == "loading" || u.Phase == "checking" {
		return
	}
	if blocked() {
		u.Phase = "busy"
		return
	}
	u.Phase = "loading"
	u.Detail = ""
	offer := u.offer
	go func() {
		dir, e := downloadRelease(context.Background(), offer, stagingRoot())
		var commit func(bool) bool
		if e == nil {
			commit, e = prepareRestart(dir, version)
		}
		post(func() {
			if e != nil {
				u.Phase = "error"
				u.Detail = gitError(e)
				u.offer = updateOffer{}
				u.Version = ""
				if errors.Is(e, errUnsafe) {
					u.Phase = "unsafe"
				}
			} else if blocked() {
				commit(false)
				u.Phase = "busy"
			} else if commit(true) {
				exit()
				return
			} else {
				u.Phase = "error"
			}
			if dir != "" {
				go os.RemoveAll(dir)
			}
		})
	}()
}
