package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const helperArg = "--yyq-install"
const healthArg = "--yyq-started"

var stageName = regexp.MustCompile(`^[.]yyq-[0-9]+$`)

func copyProgram(from, to string) error {
	in, e := os.Open(from)
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = io.Copy(out, in)
	end := out.Close()
	if e != nil {
		return e
	}
	return end
}
func downloadPC(m *updateInfo) (string, error) {
	exe, e := os.Executable()
	if e != nil || !strings.EqualFold(filepath.Base(exe), "YouyuQin.exe") {
		return "", errors.New("请保持主程序名为 YouyuQin.exe")
	}
	dir, e := os.MkdirTemp(filepath.Dir(exe), ".yyq-")
	if e != nil {
		return "", errors.New("目录不可写，请将程序放在可写文件夹")
	}
	path := filepath.Join(dir, "new.bin")
	ok := false
	defer func() {
		if !ok {
			for _, name := range []string{"new.bin", "signed.json", "helper.exe"} {
				os.Remove(filepath.Join(dir, name))
			}
			os.Remove(dir)
		}
	}()
	out, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	e = streamUpdate(releasesPage+"/download/"+m.Tag+"/"+m.Asset, m.Size, out, 5*time.Minute)
	end := out.Close()
	if e != nil {
		return "", e
	}
	if end != nil {
		return "", end
	}
	if e = verifyProgram(path, m); e != nil {
		return "", e
	}
	if e = os.WriteFile(filepath.Join(dir, "signed.json"), m.signed, 0600); e != nil {
		return "", e
	}
	if e = copyProgram(exe, filepath.Join(dir, "helper.exe")); e != nil {
		return "", e
	}
	ok = true
	return dir, nil
}
func fileDigest(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	return fmt.Sprintf("%x", h.Sum(nil)), e
}
func startHelper(dir string) error {
	exe, _ := os.Executable()
	helper := filepath.Join(dir, "helper.exe")
	a, e := fileDigest(exe)
	if e != nil {
		return e
	}
	b, e := fileDigest(helper)
	if e != nil || a != b {
		return invalidUpdate
	}
	cmd := exec.Command(helper, helperArg, strconv.Itoa(os.Getpid()))
	cmd.Dir = dir
	return cmd.Start()
}
func launchAndCheck(exe, dir string) bool {
	cmd := exec.Command(exe, healthArg, filepath.Base(dir))
	cmd.Dir = filepath.Dir(exe)
	if cmd.Start() != nil {
		return false
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	deadline := time.NewTimer(90 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return false
		case <-deadline.C:
			cmd.Process.Kill()
			<-done
			return false
		case <-tick.C:
			if _, e := os.Stat(filepath.Join(dir, "started")); e == nil {
				return true
			}
		}
	}
}
func replacePC(exe, dir string, m *updateInfo, check func(string, string) bool) error {
	next := filepath.Join(dir, "new.bin")
	old := filepath.Join(dir, "previous.exe")
	if !stageName.MatchString(filepath.Base(dir)) || filepath.Dir(dir) != filepath.Dir(exe) || !strings.EqualFold(filepath.Base(exe), "YouyuQin.exe") {
		return invalidUpdate
	}
	for _, name := range []string{exe, next, dir} {
		fi, e := os.Lstat(name)
		if e != nil || fi.Mode()&os.ModeSymlink != 0 {
			return invalidUpdate
		}
	}
	for _, name := range []string{old, filepath.Join(dir, "started")} {
		if _, e := os.Lstat(name); !os.IsNotExist(e) {
			return invalidUpdate
		}
	}
	if e := verifyProgram(next, m); e != nil {
		return e
	}
	// All three paths are on the same volume. No archive is extracted.
	ok, _, _ := kernel32.NewProc("ReplaceFileW").Call(pptr(unsafe.Pointer(u(exe))), pptr(unsafe.Pointer(u(next))), pptr(unsafe.Pointer(u(old))), 0, 0, 0)
	if ok == 0 {
		if _, e := os.Stat(exe); os.IsNotExist(e) {
			os.Rename(old, exe)
		}
		return errors.New("无法替换程序，请关闭其他实例并检查文件夹权限")
	}
	if verifyProgram(exe, m) == nil && check(exe, dir) {
		return nil
	}
	if e := os.Rename(old, exe); e != nil {
		return fmt.Errorf("还原失败，旧程序保存在 %s", old)
	}
	return errors.New("新版未通过启动检查，已还原旧程序，请重新打开")
}
func installPC() error {
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	if !stageName.MatchString(filepath.Base(dir)) || filepath.Base(exe) != "helper.exe" {
		return invalidUpdate
	}
	dst := filepath.Join(filepath.Dir(dir), "YouyuQin.exe")
	pid, e := strconv.Atoi(os.Args[2])
	if e != nil || pid <= 0 {
		return invalidUpdate
	}
	handle, err := syscall.OpenProcess(0x100000, false, uint32(pid))
	if err != nil && err != syscall.Errno(87) {
		return errors.New("未能确认旧程序已退出")
	}
	if err == nil {
		defer syscall.CloseHandle(handle)
		if event, e := syscall.WaitForSingleObject(handle, 20000); e != nil || event != 0 {
			return errors.New("旧程序仍在运行，已取消更新")
		}
	}
	a, e := fileDigest(dst)
	if e != nil {
		return e
	}
	b, e := fileDigest(exe)
	if e != nil || a != b {
		return invalidUpdate
	}
	doc, e := os.ReadFile(filepath.Join(dir, "signed.json"))
	if e != nil {
		return e
	}
	m, e := unseal(doc, publicKey)
	if e != nil || m.Build <= pcBuild || m.Min > 10 {
		return invalidUpdate
	}
	return replacePC(dst, dir, m, launchAndCheck)
}
func healthRun() bool {
	return len(os.Args) == 3 && os.Args[1] == healthArg && stageName.MatchString(os.Args[2])
}
func acknowledge() {
	if !healthRun() {
		return
	}
	exe, _ := os.Executable()
	dir := filepath.Join(filepath.Dir(exe), os.Args[2])
	doc, e := os.ReadFile(filepath.Join(dir, "signed.json"))
	if e != nil {
		return
	}
	m, e := unseal(doc, publicKey)
	if e == nil && m.Build == pcBuild && m.Version == pcVersion && verifyProgram(exe, m) == nil {
		os.WriteFile(filepath.Join(dir, "started"), []byte(pcVersion), 0600)
	}
}
