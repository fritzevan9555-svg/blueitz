package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var join = filepath.Join
var isWindows = runtime.GOOS == "windows"
var home, _ = os.UserHomeDir()
var root = dataDir()
var sdk = join(root, "SDK")
var agent = join(root, "Agent")
var android = join(root, "Android")
var avd = join(android, "avd", "Blueitz.avd")
var adb = join(sdk, "platform-tools", exeName("adb"))
var emulator = join(sdk, "emulator", exeName("emulator"))
var session = join(agent, "reader-session")
var appPath = "/Applications/Blueitz.app"

func exeName(name string) string {
	if isWindows {
		return name + ".exe"
	}
	return name
}
func dataDir() string {
	if isWindows {
		return join(os.Getenv("LOCALAPPDATA"), "Blueitz")
	}
	return join(home, "Library", "Application Support", "Blueitz")
}
func exists(name string) bool { s, e := os.Stat(name); return e == nil && !s.IsDir() }
func child(c *exec.Cmd) *exec.Cmd {
	for _, s := range os.Environ() {
		key, _, _ := strings.Cut(s, "=")
		switch strings.ToUpper(key) {
		case "ANDROID_SERIAL", "ADB_SERVER_SOCKET", "ANDROID_ADB_SERVER_PORT", "ADB_VENDOR_KEYS", "ANDROID_USER_HOME", "ANDROID_SDK_ROOT", "ANDROID_AVD_HOME", "ANDROID_EMULATOR_HOME", "ANDROID_HOME", "ANDROID_SDK_HOME", "ANDROID_ADB_SERVER_ADDRESS":
			continue
		}
		c.Env = append(c.Env, s)
	}
	c.Env = append(c.Env, "ANDROID_HOME="+sdk, "ANDROID_SDK_ROOT="+sdk, "ANDROID_USER_HOME="+android, "ANDROID_EMULATOR_HOME="+android, "ANDROID_AVD_HOME="+join(android, "avd"))
	return c
}

type device struct{ serial, id string }

func (d device) command(ctx context.Context, args ...string) *exec.Cmd {
	if d.id != "" {
		args = append([]string{"-t", d.id}, args...)
	}
	return child(exec.CommandContext(ctx, adb, args...))
}
func (d device) run(seconds int, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	out, err := d.command(ctx, args...).Output()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("ADB timed out")
	}
	if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
		return nil, fmt.Errorf("ADB: %.240s", bytes.TrimSpace(ee.Stderr))
	}
	return out, err
}
func (d device) stream(args ...string) error {
	c := d.command(context.Background(), args...)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}
func launch() error {
	if !exists(join(avd, "config.ini")) || !exists(adb) || !exists(emulator) {
		return fmt.Errorf("run blueitz setup first")
	}
	if !isWindows {
		if !exists(join(appPath, "Contents", "MacOS", "Blueitz")) {
			return fmt.Errorf("move Blueitz.app into /Applications first")
		}
		return exec.Command("/usr/bin/open", "-g", appPath).Run()
	}
	return startWindow()
}

// Use the local ADB smart socket. Each connection selects a verified transport ID.
func request(c net.Conn, cmd string) error {
	if _, e := fmt.Fprintf(c, "%04x%s", len(cmd), cmd); e != nil {
		return e
	}
	var b [4]byte
	if _, e := io.ReadFull(c, b[:]); e != nil {
		return e
	}
	if string(b[:]) != "OKAY" {
		return fmt.Errorf("ADB service unavailable")
	}
	return nil
}
func socket() (net.Conn, error) {
	c, e := net.DialTimeout("tcp4", "127.0.0.1:5037", 500*time.Millisecond)
	if e == nil {
		c.SetDeadline(time.Now().Add(3 * time.Second))
	}
	return c, e
}
func table() string {
	if c, e := socket(); e == nil {
		defer c.Close()
		if request(c, "host:devices-l") == nil {
			var n [4]byte
			if _, e := io.ReadFull(c, n[:]); e == nil {
				if size, e := strconv.ParseUint(string(n[:]), 16, 16); e == nil {
					data := make([]byte, size)
					if _, e := io.ReadFull(c, data); e == nil {
						return string(data)
					}
				}
			}
		}
	}
	v, _ := device{}.run(8, "devices", "-l")
	return string(v)
}
func (d device) link(service string) (net.Conn, error) {
	c, e := socket()
	if e != nil {
		return nil, e
	}
	if e = request(c, "host:transport-id:"+d.id); e == nil {
		e = request(c, service)
	}
	if e != nil {
		c.Close()
		return nil, e
	}
	return c, nil
}
func (d device) probe(command string) string {
	if c, e := d.link("exec:" + command); e == nil {
		defer c.Close()
		if data, e := io.ReadAll(io.LimitReader(c, 16384)); e == nil {
			return string(data)
		}
	}
	v, _ := d.run(6, "shell", command)
	return string(v)
}

func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	one, e := os.Stat(a)
	two, f := os.Stat(b)
	return e == nil && f == nil && os.SameFile(one, two)
}
func target() (string, error) {
	found := ""
	for _, dir := range registries() {
		files, _ := filepath.Glob(join(dir, "pid_*.ini"))
		for _, file := range files {
			pid, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(file), "pid_"), ".ini"))
			if err != nil || pid < 2 || !alive(pid) {
				continue
			}
			contents, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			kv := map[string]string{}
			for _, line := range strings.Split(string(contents), "\n") {
				k, v, _ := strings.Cut(line, "=")
				kv[k] = strings.TrimSpace(v)
			}
			if kv["avd.name"] != "Blueitz" || !sameDir(kv["avd.dir"], avd) || !sameDir(kv["launcher.dir"], join(sdk, "emulator")) {
				continue
			}
			port, e := strconv.ParseUint(kv["port.serial"], 10, 16)
			if e != nil || port == 0 {
				continue
			}
			serial := fmt.Sprintf("emulator-%d", port)
			if found != "" && found != serial {
				return "", fmt.Errorf("multiple Blueitz sessions. Close duplicates")
			}
			found = serial
		}
	}
	return found, nil
}

var transportRE = regexp.MustCompile(`(?m)^(emulator-[0-9]+)\s+device +[^\r\n]*?transport_id:(\d+)\b`)

func identify(serial, rows string) (device, error) {
	d := device{serial: serial}
	for _, m := range transportRE.FindAllStringSubmatch(rows, -1) {
		if m[1] != serial {
			continue
		}
		if d.id != "" {
			return device{}, fmt.Errorf("ambiguous ADB transport")
		}
		d.id = m[2]
	}
	return d, nil
}
func connect(auto bool) (device, error) {
	end := time.Now().Add(180 * time.Second)
	opened := false
	for {
		serial, e := target()
		if e != nil {
			return device{}, e
		}
		if serial != "" {
			d, e := identify(serial, table())
			if e != nil {
				return device{}, e
			}
			if d.id != "" {
				info := strings.Fields(d.probe("getprop ro.boot.qemu.avd_name; getprop sys.boot_completed"))
				if len(info) > 0 && info[0] != "Blueitz" {
					return device{}, fmt.Errorf("wrong AVD on selected transport")
				}
				if len(info) == 2 && info[1] == "1" {
					return d, nil
				}
			}
		} else if auto && !opened {
			if e := launch(); e != nil {
				return device{}, e
			}
			opened = true
		}
		if !auto {
			return device{serial: serial}, nil
		}
		if time.Now().After(end) {
			return device{}, fmt.Errorf("Blueitz startup timed out. Check the startup log in %s", join(root, "Logs"))
		}
		time.Sleep(500 * time.Millisecond)
	}
}

var validSession = regexp.MustCompile(`^blueitz_[a-f0-9]{32}$`)

func (d device) read(name string, op byte) []byte {
	if !validSession.MatchString(name) {
		return nil
	}
	c, e := d.link("localabstract:" + name)
	if e != nil {
		return nil
	}
	defer c.Close()
	if _, e = c.Write([]byte{op}); e != nil {
		return nil
	}
	b, e := io.ReadAll(io.LimitReader(c, 8<<20))
	if e != nil {
		return nil
	}
	if op == 'u' && (!json.Valid(b) || !bytes.Contains(b, []byte(`"nodes":`))) {
		return nil
	}
	return b
}
func (d device) reader(op byte) ([]byte, error) {
	if e := os.MkdirAll(agent, 0700); e != nil {
		return nil, e
	}
	unlock, e := lock(join(agent, "inspect.lock"))
	if e != nil {
		return nil, e
	}
	defer unlock()
	b, _ := os.ReadFile(session)
	name := strings.TrimSpace(string(b))
	if op == 'q' {
		if len(d.read(name, op)) != 0 {
			for i := 0; i < 25; i++ {
				time.Sleep(60 * time.Millisecond)
				if strings.TrimSpace(d.probe("pidof dev.blueitz.inspector")) == "" {
					break
				}
			}
		}
		os.Remove(session)
		return nil, nil
	}
	if b := d.read(name, op); len(b) > 0 {
		return b, nil
	}
	var id [16]byte
	if _, e := rand.Read(id[:]); e != nil {
		return nil, e
	}
	name = fmt.Sprintf("blueitz_%x", id)
	if e := os.WriteFile(session, []byte(name), 0600); e != nil {
		return nil, e
	}
	c := d.command(context.Background(), "shell", "am", "instrument", "-w", "-e", "socket", name, "dev.blueitz.inspector/.Reader")
	detach(c)
	if e := c.Start(); e != nil {
		return nil, e
	}
	done := make(chan bool, 1)
	go func() { c.Wait(); done <- true }()
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); {
		select {
		case <-done:
			return nil, fmt.Errorf("inspector not running. Run blueitz setup")
		case <-time.After(35 * time.Millisecond):
		}
		if b := d.read(name, op); len(b) > 0 {
			return b, nil
		}
	}
	d.read(name, 'q')
	return nil, fmt.Errorf("inspector timed out. Try blueitz shot screen.png")
}
