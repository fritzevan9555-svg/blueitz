package main

import (
	"archive/zip"
	"bufio"
	"crypto/sha1"
	"embed"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

//go:embed inspector
var files embed.FS

const baseURL = "https://dl.google.com/android/repository/"
const imageBase = "sys-img/google_apis_playstore/"
const imageTag = "google_apis_playstore"
const api = "android-37.0"

type catalog struct {
	Licenses []struct {
		ID   string `xml:"id,attr"`
		Text string `xml:",chardata"`
	} `xml:"license"`
	Packages []struct {
		ID      string `xml:"path,attr"`
		Channel struct {
			Ref string `xml:"ref,attr"`
		} `xml:"channelRef"`
		License struct {
			Ref string `xml:"ref,attr"`
		} `xml:"uses-license"`
		Archives []struct {
			OS   string  `xml:"host-os"`
			Arch string  `xml:"host-arch"`
			File archive `xml:"complete"`
		} `xml:"archives>archive"`
	} `xml:"remotePackage"`
}
type archive struct {
	Size int64  `xml:"size"`
	Hash string `xml:"checksum"`
	Name string `xml:"url"`
}
type part struct{ id, dir, check, base string }

func abi() string {
	if isWindows {
		return "x86_64"
	}
	return "arm64-v8a"
}
func parts() []part {
	img := join(sdk, "system-images", api, imageTag, abi())
	return []part{{"platform-tools", filepath.Dir(adb), adb, ""}, {"emulator", filepath.Dir(emulator), emulator, ""}, {"system-images;" + api + ";" + imageTag + ";" + abi(), img, join(img, "system.img"), imageBase}}
}
func ready() bool {
	for _, p := range parts() {
		if !exists(p.check) {
			return false
		}
	}
	return exists(join(avd, "config.ini")) && exists(join(agent, "configured"))
}
func doctor() error {
	out := map[string]any{"version": version, "os": runtime.GOOS, "arch": runtime.GOARCH, "avd": exists(join(avd, "config.ini"))}
	for _, p := range parts() {
		out[p.id] = exists(p.check)
	}
	_, err := files.ReadFile("inspector/reader.apk")
	out["inspectorBundled"] = err == nil
	if !isWindows {
		out["app"] = exists(join(appPath, "Contents/MacOS/Blueitz"))
	}
	if exists(emulator) {
		c := child(exec.Command(emulator, "-accel-check"))
		b, _ := c.CombinedOutput()
		out["acceleration"] = clip(string(b), 200)
	}
	return emit(out)
}
func (c catalog) selectArchive(id, platform, arch string) (archive, string, error) {
	for _, p := range c.Packages {
		if id != p.ID || p.Channel.Ref != "channel-0" {
			continue
		}
		for _, a := range p.Archives {
			if a.OS != "" && a.OS != platform || a.Arch != "" && a.Arch != arch {
				continue
			}
			f := a.File
			if f.Size <= 0 || f.Size > 8<<30 || len(f.Hash) != 40 || strings.ContainsAny(f.Name, "/\\?#:") || !strings.HasSuffix(f.Name, ".zip") {
				continue
			}
			for _, l := range c.Licenses {
				if p.License.Ref == l.ID && strings.TrimSpace(l.Text) != "" {
					return f, l.Text, nil
				}
			}
		}
	}
	return archive{}, "", fmt.Errorf("no supported stable Google archive for %s", id)
}

func fetch(resource string) (io.ReadCloser, error) {
	client := http.Client{Timeout: 2 * time.Hour, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 8 {
			return fmt.Errorf("unexpected redirect")
		}
		return nil
	}}
	r, e := client.Get(baseURL + resource)
	if e != nil {
		return nil, e
	}
	if r.StatusCode != 200 {
		r.Body.Close()
		return nil, fmt.Errorf("Google download: %s", r.Status)
	}
	return r.Body, nil
}
func unpack(name, to string) error {
	z, e := zip.OpenReader(name)
	if e != nil {
		return e
	}
	defer z.Close()
	var total uint64
	for _, f := range z.File {
		first, rel, ok := strings.Cut(f.Name, "/")
		if !ok || rel == "" || first == "__MACOSX" {
			continue
		}
		if first == ".." || first == "." || first == "" || !filepath.IsLocal(rel) || strings.Contains(rel, "\\") || strings.Contains(rel, ":") || strings.Contains("/"+rel+"/", "/../") {
			return fmt.Errorf("unsafe path in SDK archive")
		}
		dst := join(to, rel)
		if f.FileInfo().IsDir() {
			if e = os.MkdirAll(dst, 0755); e != nil {
				return e
			}
			continue
		}
		if e = os.MkdirAll(filepath.Dir(dst), 0755); e != nil {
			return e
		}
		if f.UncompressedSize64 > 12<<30-total {
			return fmt.Errorf("oversize SDK package")
		}
		total += f.UncompressedSize64
		if f.Mode()&os.ModeSymlink != 0 {
			if isWindows {
				return fmt.Errorf("unexpected link in Windows package")
			}
			in, e := f.Open()
			if e != nil {
				return e
			}
			b, e := io.ReadAll(io.LimitReader(in, 4096))
			in.Close()
			if e != nil || filepath.IsAbs(string(b)) || !filepath.IsLocal(join(filepath.Dir(rel), string(b))) {
				return fmt.Errorf("invalid link")
			}
			if e = os.Symlink(string(b), dst); e != nil {
				return e
			}
			continue
		}
		if !f.Mode().IsRegular() {
			return fmt.Errorf("unsupported SDK entry")
		}
		in, e := f.Open()
		if e != nil {
			return e
		}
		perm := os.FileMode(0644)
		if f.Mode()&0111 != 0 {
			perm = 0755
		}
		out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
		if e != nil {
			in.Close()
			return e
		}
		_, e = io.Copy(out, in)
		ce := out.Close()
		in.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
	}
	return nil
}
func installPart(p part, a archive) error {
	parent := filepath.Dir(p.dir)
	if e := os.MkdirAll(parent, 0700); e != nil {
		return e
	}
	tmp, e := os.MkdirTemp(parent, ".blueitz-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	fmt.Fprintf(os.Stderr, "Downloading %s (%.0f MB)\n", a.Name, float64(a.Size)/1e6)
	in, e := fetch(p.base + a.Name)
	if e != nil {
		return e
	}
	defer in.Close()
	f, e := os.Create(join(tmp, "sdk.zip"))
	if e != nil {
		return e
	}
	// Google publishes an archive SHA-1 in the HTTPS SDK catalog.
	h := sha1.New()
	w := io.MultiWriter(h, f)
	var n int64
	for n < a.Size {
		count, er := io.CopyN(w, in, min(16<<20, a.Size-n))
		n += count
		if er != nil {
			f.Close()
			return er
		}
		fmt.Fprintf(os.Stderr, "\r%3d%%", 100*n/a.Size)
	}
	e = f.Close()
	if e != nil {
		return e
	}
	if !strings.EqualFold(fmt.Sprintf("%x", h.Sum(nil)), strings.TrimSpace(a.Hash)) {
		return fmt.Errorf("SDK archive checksum mismatch")
	}
	fmt.Fprintln(os.Stderr, "   Extracting…")
	out := join(tmp, "package")
	if e = unpack(f.Name(), out); e != nil {
		return e
	}
	if !exists(join(out, filepath.Base(p.check))) {
		return fmt.Errorf("unexpected SDK layout for %s", p.id)
	}
	return os.Rename(out, p.dir)
}
func provision() error {
	platform, arch := "macosx", "aarch64"
	if isWindows {
		platform = "windows"
		arch = "x64"
	}
	accepted := map[string]bool{}
	stdin := bufio.NewReader(os.Stdin)
	for _, p := range parts() {
		if exists(p.check) {
			continue
		}
		if _, err := os.Stat(p.dir); err == nil {
			return fmt.Errorf("incomplete SDK in %s. Restore missing files first", p.dir)
		}
		resource := "repository2-3.xml"
		if p.base != "" {
			resource = p.base + "sys-img2-3.xml"
		}
		r, e := fetch(resource)
		if e != nil {
			return e
		}
		var c catalog
		e = xml.NewDecoder(io.LimitReader(r, 20<<20)).Decode(&c)
		r.Close()
		if e != nil {
			return e
		}
		f, license, e := c.selectArchive(p.id, platform, arch)
		if e != nil {
			return e
		}
		if !accepted[license] {
			fmt.Fprintln(os.Stderr, license)
			fmt.Fprint(os.Stderr, "Accept these Google terms and install the required Android packages? [y/N] ")
			line, _ := stdin.ReadString('\n')
			if !strings.EqualFold(strings.TrimSpace(line), "y") {
				return fmt.Errorf("setup cancelled")
			}
			accepted[license] = true
		}
		if e = installPart(p, f); e != nil {
			return e
		}
	}
	return nil
}

func createPhone(path string) error {
	cfg := join(path, "config.ini")
	ini := strings.TrimSuffix(path, ".avd") + ".ini"
	if exists(cfg) && exists(ini) {
		return nil
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) || exists(ini) {
		return fmt.Errorf("incomplete saved phone. Restore from backup, setup will not replace it")
	}
	if e := os.MkdirAll(path, 0700); e != nil {
		return e
	}
	cpu := "arm64"
	if isWindows {
		cpu = "x86_64"
	}
	config := fmt.Sprintf(`AvdId=Blueitz
PlayStore.enabled=true
abi.type=%s
avd.ini.displayname=Blueitz
avd.ini.encoding=UTF-8
disk.dataPartition.size=16000000000
hw.cpu.arch=%s
hw.cpu.ncore=4
hw.gpu.enabled=yes
hw.gpu.mode=host
hw.keyboard=yes
hw.lcd.density=320
hw.lcd.height=1440
hw.lcd.width=720
hw.lcd.vsync=60
hw.initialOrientation=portrait
hw.ramSize=4096
hw.camera.back=none
hw.camera.front=none
hw.audioInput=no
hw.audioOutput=yes
image.sysdir.1=system-images/%s/%s/%s/
tag.id=%s
tag.display=Google Play
runtime.network.speed=full
showDeviceFrame=no
vm.heapSize=256
`, abi(), cpu, api, imageTag, abi(), imageTag)
	if e := os.WriteFile(cfg, []byte(config), 0600); e != nil {
		return e
	}
	if e := os.WriteFile(join(path, "first-boot"), nil, 0600); e != nil {
		return e
	}
	return os.WriteFile(ini, []byte("avd.ini.encoding=UTF-8\npath="+path+"\ntarget="+api+"\n"), 0600)
}

func setup() error {
	if !(isWindows && runtime.GOARCH == "amd64" || runtime.GOOS == "darwin" && runtime.GOARCH == "arm64") {
		return fmt.Errorf("use Windows x64 or Apple silicon")
	}
	if !isWindows && !exists(join(appPath, "Contents/MacOS/Blueitz")) {
		return fmt.Errorf("move Blueitz.app to /Applications first")
	}
	payload, e := files.ReadFile("inspector/reader.apk")
	if e != nil {
		return fmt.Errorf("build the Android inspector before compiling, or use a release binary")
	}
	if e = os.MkdirAll(agent, 0700); e != nil {
		return e
	}
	release, e := lock(join(agent, "setup.lock"))
	if e != nil {
		return e
	}
	defer release()
	fmt.Fprintln(os.Stderr, "Blueitz uses a private Android SDK and phone. First setup downloads about 2.7 GB from Google.")
	if e = provision(); e != nil {
		return e
	}
	if e = createPhone(avd); e != nil {
		return e
	}
	fmt.Fprintln(os.Stderr, "Opening Blueitz. The first boot may take a few minutes…")
	d, e := connect(true)
	if e != nil {
		return e
	}
	if !strings.Contains(d.probe("pm path dev.blueitz.inspector"), "package:") {
		apk := join(agent, "reader.apk")
		if e = os.WriteFile(apk, payload, 0600); e != nil {
			return e
		}
		b, e := d.run(120, "install", "-t", "--no-incremental", apk)
		if e != nil {
			return e
		}
		if !strings.Contains(string(b), "Success") {
			return fmt.Errorf("could not install the inspector")
		}
	}
	if _, e = d.view(); e != nil {
		return e
	}
	if e = os.WriteFile(join(agent, "configured"), []byte(version), 0600); e != nil {
		return e
	}
	os.Remove(join(avd, "first-boot"))
	fmt.Println("Ready. Run blueitz s to read your phone.")
	return nil
}

func startWindow() error {
	if !exists(join(avd, "first-boot")) {
		for _, name := range []string{"userdata-qemu.img", "userdata-qemu.img.qcow2", "encryptionkey.img", "encryptionkey.img.qcow2"} {
			if !exists(join(avd, name)) {
				return fmt.Errorf("saved Android data incomplete. Check your backup")
			}
		}
	}
	if e := os.MkdirAll(join(root, "Logs"), 0700); e != nil {
		return e
	}
	f, e := os.OpenFile(join(root, "Logs", "Blueitz.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	c := child(exec.Command(emulator, "@Blueitz", "-gpu", "host", "-vsync-rate", "60", "-no-snapshot", "-no-boot-anim", "-no-metrics"))
	c.Dir = root
	c.Stdout = f
	c.Stderr = f
	detach(c)
	if e = c.Start(); e != nil {
		return e
	}
	return c.Process.Release()
}
