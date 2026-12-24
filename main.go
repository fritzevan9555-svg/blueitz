package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const version = "2.0.0"
const usage = `Blueitz 2 • local Android phone
  blueitz setup | doctor | start | status | serial | skill [--install]
  blueitz s [word] [--actions] [--since REV] [--limit N]
  blueitz t "Exact text" | t resource_id | t @REV.N | t X Y
  blueitz do home : open com.android.settings : wait Network
  blueitz wait TEXT [seconds] | expect PACKAGE
  blueitz home | back | key ENTER | type "text" | open PACKAGE
  blueitz swipe X Y X Y [ms] | drag X Y X Y [ms]
  blueitz install FILE.apk | shot [--small] FILE.png | adb shell ...
  blueitz see [--find TEXT] [--release] | ui [--full]
  blueitz tap --id ID | tap --text TEXT | tap X Y
s shows numbered targets. Use @REV.N from that view for an unambiguous tap.
t, wait and do return the final short view. --quiet skips it. --ui returns JSON.
For a batch use separate : arguments. It stops at the first error. No rollback.`

func main() {
	args := os.Args[1:]
	desktop := len(args) == 0 && isWindows
	if desktop {
		fmt.Println("Blueitz • Android phone")
		if !ready() {
			args = []string{"setup"}
		} else {
			args = []string{"start"}
		}
	}
	if err := mainRun(args); err != nil {
		fmt.Fprintln(os.Stderr, "blueitz:", err)
		if desktop {
			fmt.Println("Press Enter to close.")
			bufio.NewReader(os.Stdin).ReadString('\n')
		}
		os.Exit(1)
	}
}
func mainRun(a []string) error {
	if len(a) == 0 {
		fmt.Println(usage)
		return nil
	}
	cmd := a[0]
	args := a[1:]
	switch cmd {
	case "help", "--help", "-h":
		fmt.Println(usage)
		return nil
	case "--version", "version":
		fmt.Println(version)
		return nil
	case "notices":
		fmt.Print(goLicense)
		return nil
	case "skill":
		return skill(args)
	case "doctor":
		return doctor()
	case "setup":
		return setup()
	case "test":
		if isWindows || len(args) == 0 || args[0] != "parkview" {
			return fmt.Errorf("expected test parkview on Mac")
		}
		base := os.Getenv("PARKVIEW_ROOT")
		if base == "" {
			base = join(home, "Downloads", "parkview-android")
		}
		c := exec.Command("/usr/bin/python3", append([]string{join(base, "tools", "blueitz", "test.py")}, args[1:]...)...)
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		return c.Run()
	}
	if cmd != "adb" && len(args) == 1 && args[0] == "--help" {
		fmt.Println(usage)
		return nil
	}
	switch cmd {
	case "status", "serial", "start", "s", "see", "ui", "t", "tap", "home", "back", "key", "type", "open", "parkview", "swipe", "drag", "wait", "expect", "install", "shot", "screenshot", "adb", "do":
	default:
		return fmt.Errorf("unknown command. Run blueitz help")
	}
	release := (cmd == "see" || cmd == "ui" || cmd == "s") && len(args) == 1 && args[0] == "--release"
	d, err := connect(cmd != "status" && !release)
	if err != nil {
		return err
	}
	if release {
		if d.id != "" {
			_, err = d.reader('q')
		}
		return err
	}
	switch cmd {
	case "status", "start":
		return d.status()
	case "serial":
		fmt.Println(d.serial)
		return nil
	case "adb":
		if len(args) == 0 || !allowedADB(args[0]) {
			return fmt.Errorf("device-scoped commands only, e.g. adb shell wm size")
		}
		if (args[0] == "shell" || args[0] == "exec-out") && regexp.MustCompile(`uiautomator|am\s+instrument|wm\s+user-rotation|settings\s+put\s+system\s+(user_rotation|accelerometer_rotation)`).MatchString(strings.Join(args, " ")) {
			if _, e := d.reader('q'); e != nil {
				return e
			}
		}
		return d.stream(args...)
	case "install":
		if len(args) != 1 || !strings.EqualFold(filepath.Ext(args[0]), ".apk") || !exists(args[0]) {
			return fmt.Errorf("choose an APK file")
		}
		abs, e := filepath.Abs(args[0])
		if e != nil {
			return e
		}
		return d.stream("install", "--no-incremental", "-r", abs)
	case "shot", "screenshot":
		return d.shot(args)
	case "s", "see", "ui":
		o, e := parseOptions(cmd, args)
		if e != nil {
			return e
		}
		v, e := d.view()
		if e != nil {
			return e
		}
		if cmd == "s" && !o.full {
			fmt.Println(v.brief(o))
			return nil
		}
		return emit(v.jsonView(o))
	}
	var o options
	for len(args) > 0 {
		if args[len(args)-1] == "--quiet" {
			o.quiet = true
		} else if args[len(args)-1] == "--ui" {
			o.ui = true
		} else {
			break
		}
		args = args[:len(args)-1]
	}
	steps := [][]string{append([]string{cmd}, args...)}
	if cmd == "do" {
		steps = nil
		start := 0
		for i := 0; i <= len(args); i++ {
			if i == len(args) || args[i] == ":" {
				if i == start {
					return fmt.Errorf("empty step")
				}
				steps = append(steps, args[start:i])
				start = i + 1
			}
		}
		if len(steps) > 32 {
			return fmt.Errorf("maximum 32 steps")
		}
	}
	var final *tree
	result := map[string]string{"device": "Blueitz", "action": cmd}
	for i, step := range steps {
		final, err = d.act(step, result)
		if err != nil {
			return fmt.Errorf("step %d (%s): %w", i+1, step[0], err)
		}
	}
	if o.quiet {
		return nil
	}
	if o.ui || cmd == "t" || cmd == "do" || cmd == "wait" {
		if final == nil {
			v, e := d.view()
			if e != nil {
				return e
			}
			final = &v
		}
		if o.ui {
			return emit(final.jsonView(o))
		}
		fmt.Println(final.brief(o))
		return nil
	}
	return emit(result)
}
func allowedADB(s string) bool {
	switch s {
	case "shell", "exec-out", "install", "install-multiple", "uninstall", "push", "pull", "logcat", "get-state", "get-serialno", "bugreport", "forward", "reverse", "jdwp", "track-jdwp", "sync", "wait-for-device", "features":
		return true
	}
	return false
}
func parseOptions(cmd string, args []string) (options, error) {
	var o options
	for i := 0; i < len(args); i++ {
		k := args[i]
		switch k {
		case "--actions":
			o.actions = true
		case "--compact":
			o.compact = true
		case "--json", "--full":
			o.full = true
		case "--since", "--find", "--limit":
			i++
			if i == len(args) {
				return o, fmt.Errorf("%s needs a value", k)
			}
			if k == "--since" {
				o.since = strings.TrimPrefix(args[i], "@")
			} else if k == "--find" {
				o.find = args[i]
			} else {
				n, e := strconv.Atoi(args[i])
				if e != nil || n < 1 || n > 2500 {
					return o, fmt.Errorf("limit must be 1–2500")
				}
				o.limit = n
			}
		default:
			if cmd == "s" && o.find == "" && !strings.HasPrefix(k, "-") {
				o.find = k
			} else {
				return o, fmt.Errorf("invalid option %s", k)
			}
		}
	}
	filtered := o.compact || o.find != "" || o.since != "" || o.actions || o.limit != 0
	if cmd == "ui" && !filtered {
		o.full = true
	}
	if o.full && filtered {
		return o, fmt.Errorf("use filters only on compact views")
	}
	return o, nil
}

var pkgRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.]*$`)
var componentRE = regexp.MustCompile(`^[\w.$/]+$`)
var keyRE = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
func numbers(a []string) bool {
	for _, s := range a {
		if _, e := strconv.ParseUint(s, 10, 31); e != nil {
			return false
		}
	}
	return true
}
func (d device) act(step []string, out map[string]string) (*tree, error) {
	cmd, a := step[0], step[1:]
	invalid := fmt.Errorf("invalid arguments for %s", cmd)
	var input string
	switch cmd {
	case "expect":
		if len(a) != 1 {
			return nil, invalid
		}
		v, e := d.view()
		if e != nil {
			return nil, e
		}
		if v.app() != a[0] {
			return nil, fmt.Errorf("foreground is %s", v.app())
		}
		return &v, nil
	case "wait":
		if len(a) < 1 || len(a) > 2 || a[0] == "" {
			return nil, invalid
		}
		sec := 6
		if len(a) == 2 {
			sec, _ = strconv.Atoi(a[1])
			if sec < 1 || sec > 120 {
				return nil, invalid
			}
		}
		end := time.Now().Add(time.Duration(sec) * time.Second)
		for {
			v, e := d.view()
			if e != nil {
				return nil, e
			}
			for _, n := range v.Nodes {
				if n.has(a[0]) {
					return &v, nil
				}
			}
			if time.Now().After(end) {
				return nil, fmt.Errorf("timed out in %s", v.app())
			}
			time.Sleep(85 * time.Millisecond)
		}
	case "t", "tap":
		if len(a) == 2 && numbers(a) {
			input = "tap " + strings.Join(a, " ")
			break
		}
		kind := ""
		if len(a) == 2 && (a[0] == "--id" || a[0] == "--text") {
			kind = a[0]
			a = a[1:]
		}
		if len(a) != 1 {
			return nil, invalid
		}
		v, e := d.view()
		if e != nil {
			return nil, e
		}
		p, e := v.selectPoint(kind, a[0])
		if e != nil {
			return nil, e
		}
		input = fmt.Sprintf("tap %d %d", p[0], p[1])
	case "home", "back":
		if len(a) > 0 {
			return nil, invalid
		}
		input = "keyevent " + strings.ToUpper(cmd)
	case "key":
		if len(a) != 1 || !keyRE.MatchString(a[0]) {
			return nil, invalid
		}
		input = "keyevent " + strings.ToUpper(a[0])
	case "type":
		if len(a) != 1 || !regexp.MustCompile(`^[ -~]+$`).MatchString(a[0]) || strings.Contains(a[0], "%s") {
			return nil, fmt.Errorf("use printable ASCII without %%s")
		}
		input = "text " + quote(strings.ReplaceAll(a[0], " ", "%s"))
	case "drag", "swipe":
		if len(a) == 4 {
			a = append(a, "350")
		}
		if len(a) != 5 || !numbers(a) {
			return nil, invalid
		}
		ms, _ := strconv.Atoi(a[4])
		if ms < 1 || ms > 15000 {
			return nil, invalid
		}
		if cmd == "drag" {
			cmd = "draganddrop"
		}
		input = cmd + " " + strings.Join(a, " ")
	case "parkview", "open":
		if cmd == "parkview" {
			a = []string{"dev.parkview.app"}
		}
		if len(a) != 1 || !pkgRE.MatchString(a[0]) {
			return nil, invalid
		}
		lines := strings.Fields(d.probe("cmd package resolve-activity --brief -a android.intent.action.MAIN -c android.intent.category.LAUNCHER " + a[0]))
		if len(lines) == 0 {
			return nil, fmt.Errorf("no activity")
		}
		component := lines[len(lines)-1]
		if !strings.HasPrefix(component, a[0]+"/") || !componentRE.MatchString(component) {
			return nil, fmt.Errorf("no launcher for %s", a[0])
		}
		r, e := d.run(45, "shell", "am start -W -n "+quote(component))
		if e != nil {
			return nil, e
		}
		if !bytes.Contains(r, []byte("Status: ok")) {
			return nil, fmt.Errorf("could not open %s", a[0])
		}
		out["activity"] = component
		delete(out, "action")
		return nil, nil
	default:
		return nil, fmt.Errorf("unsupported batch step")
	}
	_, e := d.run(20, "shell", "input "+input)
	return nil, e
}
func (d device) status() error {
	state := "stopped"
	if d.serial != "" {
		state = "starting"
	}
	out := map[string]any{"device": "Blueitz", "serial": d.serial, "state": state}
	if d.id != "" {
		out["state"] = "ready"
		s := d.probe("getprop ro.build.version.release; getprop ro.build.version.sdk; wm size; wm density; dumpsys window displays | grep mCurrentFocus")
		fields := strings.Fields(s)
		if len(fields) >= 2 {
			out["android"] = fields[0]
			out["api"], _ = strconv.Atoi(fields[1])
		}
		for _, m := range regexp.MustCompile(`(size|density): ([\dx]+)`).FindAllStringSubmatch(s, -1) {
			if m[1] == "size" {
				out["size"] = m[2]
			} else {
				out["density"], _ = strconv.Atoi(m[2])
			}
		}
		if strings.Contains(s, "mCurrentFocus") && len(fields) > 0 {
			out["focus"] = strings.TrimSuffix(fields[len(fields)-1], "}")
		}
	}
	return emit(out)
}
func (d device) shot(args []string) error {
	path := "-"
	small := false
	for _, a := range args {
		if a == "--small" {
			small = true
		} else {
			path = a
		}
	}
	meta := map[string]any{}
	var data []byte
	var e error
	dims := func(b []byte) []uint32 { return []uint32{binary.BigEndian.Uint32(b), binary.BigEndian.Uint32(b[4:])} }
	if small {
		data, e = d.reader('p')
		if e == nil && len(data) >= 32 {
			meta["device"] = dims(data)
			data = data[8:]
			meta["image"] = dims(data[16:])
		}
	} else {
		data, e = d.run(20, "exec-out", "screencap", "-p")
	}
	if e != nil {
		return e
	}
	if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return fmt.Errorf("no screenshot available")
	}
	if path == "-" {
		if s, e := os.Stdout.Stat(); e != nil || s.Mode()&os.ModeCharDevice != 0 {
			return fmt.Errorf("choose a PNG file or pipe stdout")
		}
		_, e = os.Stdout.Write(data)
		return e
	}
	if e = os.WriteFile(path, data, 0600); e != nil {
		return e
	}
	meta["file"], _ = filepath.Abs(path)
	meta["bytes"] = len(data)
	return emit(meta)
}
