package main

import (
	"archive/zip"
	"encoding/xml"
	"os"
	"strings"
	"testing"
)

func screen() tree {
	return tree{Nodes: []node{
		{Package: "dev.test", Label: "Title"},
		{ID: "dev.test:id/save", Label: "Save", Click: true, Center: [2]int{20, 40}},
		{Desc: "Save", Center: [2]int{20, 40}},
		{Label: "More", Click: true, Center: [2]int{20, 80}, Disabled: true},
	}}
}
func TestReference(t *testing.T) {
	v := screen()
	ref := "@" + v.rev() + ".2"
	if x, e := v.selectPoint("", ref); e != nil || x != [2]int{20, 40} {
		t.Fatal(x, e)
	}
	v.Nodes[1].Center[0]++
	if _, e := v.selectPoint("", ref); e == nil {
		t.Fatal("accepted stale target")
	}
	for _, s := range []string{".1", ".0", ".4", ".5", ".-1", "."} {
		if _, e := v.selectPoint("", "@"+v.rev()+s); e == nil {
			t.Fatal("invalid target", s)
		}
	}
}
func TestSelectors(t *testing.T) {
	v := screen()
	for _, q := range []string{"Save", "save", "dev.test:id/save"} {
		if _, e := v.selectPoint("", q); e != nil {
			t.Error(e)
		}
	}
	if _, e := v.selectPoint("--id", "Save"); e == nil {
		t.Fatal("id matched text")
	}
	if _, e := v.selectPoint("", "More"); e == nil {
		t.Fatal("disabled")
	}
	v.Nodes[2].Center[0] = 99
	if _, e := v.selectPoint("", "Save"); e == nil {
		t.Fatal("ambiguous")
	}
	v.Truncated = true
	if _, e := v.selectPoint("", "save"); e == nil {
		t.Fatal("partial")
	}
}
func TestShortView(t *testing.T) {
	v := screen()
	a := v.brief(options{find: "sav"})
	if !strings.Contains(a, "2 Save") || strings.Count(a, "Save") != 1 || strings.Contains(a, "More") {
		t.Fatal(a)
	}
	if v.brief(options{since: v.rev()}) != "=" {
		t.Fatal("repeated view")
	}
	if !strings.HasSuffix(v.brief(options{limit: 1}), "…") {
		t.Fatal("missing more indicator")
	}
	if v.jsonView(options{since: v.rev()}).(map[string]bool)["unchanged"] != true {
		t.Fatal("revision")
	}
	if v.brief(options{actions: true}) == "" {
		t.Fatal("no actions")
	}
}
func TestLimit(t *testing.T) {
	for _, s := range []string{"0", "-2", "2501", "eleven"} {
		if _, e := parseOptions("s", []string{"--limit", s}); e == nil {
			t.Fatal("invalid limit")
		}
	}
	if _, e := parseOptions("ui", []string{"--full", "--find", "a"}); e == nil {
		t.Fatal("incompatible options")
	}
	if o, _ := parseOptions("ui", nil); !o.full {
		t.Fatal("ui must include bounds by default")
	}
}
func TestIsolation(t *testing.T) {
	rows := "usb-42 device product:x transport_id:6\nemulator-5554 device product:x transport_id:7\nemulator-5556 offline transport_id:8\n"
	d, e := identify("emulator-5554", rows)
	if e != nil || d.id != "7" {
		t.Fatal(d, e)
	}
	if d, _ := identify("emulator-5556", rows); d.id != "" {
		t.Fatal("offline device matched")
	}
	if _, e := identify("emulator-5554", rows+rows); e == nil {
		t.Fatal("duplicate transport")
	}
	if allowedADB("-s") || allowedADB("connect") || allowedADB("kill-server") || !allowedADB("shell") {
		t.Fatal("ADB scope")
	}
	if quote("a'b") != "'a'\\''b'" || numbers([]string{"9", "-1"}) {
		t.Fatal("unsafe input")
	}
}
func TestSavedPhone(t *testing.T) {
	path := join(t.TempDir(), "Blueitz.avd")
	if e := createPhone(path); e != nil {
		t.Fatal(e)
	}
	cfg := join(path, "config.ini")
	b, _ := os.ReadFile(cfg)
	if !strings.Contains(string(b), "hw.lcd.vsync=60") || !strings.Contains(string(b), abi()) {
		t.Fatal(string(b))
	}
	os.WriteFile(cfg, []byte("personal"), 0600)
	if e := createPhone(path); e != nil {
		t.Fatal(e)
	}
	b, _ = os.ReadFile(cfg)
	if string(b) != "personal" {
		t.Fatal("overwrote config")
	}
	os.Remove(cfg)
	if e := createPhone(path); e == nil {
		t.Fatal("overwrote partial phone")
	}
}
func TestExtraction(t *testing.T) {
	for _, name := range []string{"platform-tools/adb.exe", "sdk/../escape", "sdk/../../bad", "sdk/C:/bad", "sdk/\\evil"} {
		base := t.TempDir()
		f, e := os.Create(join(base, "test.zip"))
		if e != nil {
			t.Fatal(e)
		}
		z := zip.NewWriter(f)
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		w.Write([]byte("test"))
		z.Close()
		f.Close()
		e = unpack(f.Name(), join(base, "new"))
		if name == "platform-tools/adb.exe" {
			if e != nil || !exists(join(base, "new", "adb.exe")) {
				t.Fatal(e)
			}
		} else if e == nil {
			t.Fatal("accepted traversal", name)
		}
	}
}
func TestCatalog(t *testing.T) {
	var c catalog
	s := `<repository><license id="a">Terms</license><remotePackage path="emulator"><channelRef ref="channel-0"/><uses-license ref="a"/><archives><archive><host-os>windows</host-os><host-arch>x64</host-arch><complete><size>300</size><url>emu.zip</url><checksum>0123456789012345678901234567890123456789</checksum></complete></archive></archives></remotePackage></repository>`
	if e := xml.Unmarshal([]byte(s), &c); e != nil {
		t.Fatal(e)
	}
	if a, l, e := c.selectArchive("emulator", "windows", "x64"); e != nil || a.Size != 300 || l != "Terms" {
		t.Fatal(a, l, e)
	}
	if _, _, e := c.selectArchive("emulator", "macosx", "aarch64"); e == nil {
		t.Fatal("selected wrong platform")
	}
}
func TestNestedLabels(t *testing.T) {
	v := tree{Nodes: []node{
		{Click: true, Bounds: [4]int{0, 50, 300, 150}},
		{ID: "title", Label: "Network", Bounds: [4]int{10, 60, 200, 90}},
		{Click: true, Bounds: [4]int{0, 160, 300, 260}},
		{Label: "Other", Bounds: [4]int{10, 270, 200, 295}},
	}}
	if v.rowName(0) != "Network" || v.rowName(2) != "" {
		t.Fatal("title escaped row")
	}
	s := v.brief(options{find: "net", actions: true})
	if !strings.Contains(s, "1 Network") {
		t.Fatal(s)
	}
}
