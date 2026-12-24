package main

import (
	_ "embed"
	"fmt"
	"os"
)

//go:embed skills/blueitz/SKILL.md
var instructions []byte

func skill(args []string) error {
	if len(args) == 0 {
		_, e := os.Stdout.Write(instructions)
		return e
	}
	if len(args) != 1 || args[0] != "--install" {
		return fmt.Errorf("use skill or skill --install")
	}
	base := os.Getenv("CODEX_HOME")
	if base == "" {
		base = join(home, ".codex")
	}
	dir := join(base, "skills", "blueitz")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	path := join(dir, "SKILL.md")
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(e) {
		return fmt.Errorf("existing skill left untouched at %s", path)
	}
	if e != nil {
		return e
	}
	if _, e = f.Write(instructions); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	fmt.Println(path)
	return nil
}

//go:embed third_party/go/LICENSE
var goLicense string
