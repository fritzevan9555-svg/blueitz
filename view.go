package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type node struct {
	ID       string `json:"id,omitempty"`
	Label    string `json:"text,omitempty"`
	Desc     string `json:"description,omitempty"`
	Hint     string `json:"hint,omitempty"`
	Class    string `json:"class,omitempty"`
	Package  string `json:"package,omitempty"`
	Center   [2]int `json:"center"`
	Bounds   [4]int `json:"bounds"`
	Click    bool   `json:"clickable,omitempty"`
	Focus    bool   `json:"focused,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
	Checked  bool   `json:"checked,omitempty"`
	Selected bool   `json:"selected,omitempty"`
	Scroll   bool   `json:"scrollable,omitempty"`
	Password bool   `json:"password,omitempty"`
}
type tree struct {
	Rotation  int    `json:"rotation"`
	Nodes     []node `json:"nodes"`
	Truncated bool   `json:"truncated,omitempty"`
}

func (d device) view() (tree, error) {
	data, e := d.reader('u')
	if e != nil {
		return tree{}, e
	}
	var v tree
	if e = json.Unmarshal(data, &v); e != nil {
		return tree{}, e
	}
	keep := v.Nodes[:0]
	for _, n := range v.Nodes {
		if !n.Password {
			keep = append(keep, n)
		}
	}
	v.Nodes = keep
	return v, nil
}
func (v tree) app() string {
	for _, n := range v.Nodes {
		if n.Package != "" {
			return n.Package
		}
	}
	return "?"
}
func (v tree) rev() string { b, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(b))[:8] }
func (n node) id() string {
	id := n.ID[strings.LastIndex(n.ID, "/")+1:]
	if id == "0_resource_name_obfuscated" {
		return ""
	}
	return id
}
func clean(s string) string { return strings.Join(strings.Fields(s), " ") }
func clip(s string, max int) string {
	r := []rune(clean(s))
	if len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return string(r)
}
func (n node) name() string {
	for _, s := range []string{n.Label, n.Desc, n.Hint, n.id()} {
		if clean(s) != "" {
			return clean(s)
		}
	}
	return ""
}
func (n node) flags() []string {
	var f []string
	if n.Focus {
		f = append(f, "focused")
	}
	if n.Disabled {
		f = append(f, "disabled")
	}
	if n.Checked {
		f = append(f, "checked")
	}
	if n.Selected {
		f = append(f, "selected")
	}
	if n.Scroll {
		f = append(f, "scrollable")
	}
	return f
}
func (n node) action() bool {
	switch n.Class {
	case "Button", "EditText", "ImageButton", "Switch", "CheckBox", "RadioButton":
		return true
	}
	return n.Click
}
func (n node) has(q string) bool {
	return q == "" || strings.Contains(strings.ToLower(n.ID+" "+n.Label+" "+n.Desc+" "+n.Hint), strings.ToLower(q))
}

type options struct {
	find, since                                string
	limit                                      int
	full, compact, ui, quiet, actions, release bool
}

func emit(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// Android often exposes a clickable row followed by its non-clickable
// title and summary. Borrow the title for display, leaving the tap on the row.
func (v tree) rowName(i int) string {
	n := v.Nodes[i]
	if !n.action() || n.Label != "" || n.Desc != "" || n.Hint != "" || n.Scroll {
		return n.name()
	}
	a := n.Bounds
	for j := i + 1; j < len(v.Nodes) && j < i+20; j++ {
		sub := v.Nodes[j]
		b := sub.Bounds
		if sub.Package != n.Package || sub.action() || b[0] < a[0] || b[1] < a[1] || b[2] > a[2] || b[3] > a[3] {
			break
		}
		if sub.Label != "" || sub.Desc != "" {
			return sub.name()
		}
	}
	return n.name()
}

func (v tree) brief(o options) string {
	rev := v.rev()
	if o.since == rev {
		return "="
	}
	items := []string{v.app() + " @" + rev}
	if v.Truncated {
		items = append(items, "!partial")
	}
	if v.Rotation != 0 {
		items = append(items, fmt.Sprintf("rot=%d", v.Rotation))
	}
	seen := map[string]bool{}
	remaining := o.limit
	if remaining == 0 {
		remaining = 22
	}
	// Keep original indices even in filtered results. Display actions first.
	for _, actions := range []bool{true, false} {
		for i, n := range v.Nodes {
			if n.action() != actions || (!actions && o.actions) {
				continue
			}
			label := v.rowName(i)
			if !n.has(o.find) && !strings.Contains(strings.ToLower(label), strings.ToLower(o.find)) {
				continue
			}
			if label == "" {
				if !actions {
					continue
				}
				label = fmt.Sprintf("%d,%d", n.Center[0], n.Center[1])
			}
			if !actions && (seen[label] || n.Label == "" && n.Desc == "" && n.Hint == "" && o.find == "") {
				continue
			}
			seen[label] = true
			if remaining == 0 {
				return strings.Join(items, "\n") + "\n…"
			}
			remaining--
			line := clip(label, 64)
			if actions {
				line = strconv.Itoa(i+1) + " " + line
			}
			if n.Disabled {
				line += " [off]"
			}
			if n.Checked || n.Selected {
				line += " [on]"
			}
			if n.Class == "EditText" {
				line += " [input]"
			}
			items = append(items, line)
		}
	}
	return strings.Join(items, "\n")
}
func (v tree) jsonView(o options) any {
	if o.full {
		return v
	}
	rev := v.rev()
	if o.since == rev {
		return map[string]bool{"unchanged": true}
	}
	res := map[string]any{"app": v.app(), "rotation": v.Rotation, "rev": rev}
	var controls []any
	var labels []string
	states := map[string][]string{}
	limit := o.limit
	if limit == 0 {
		limit = 48
	}
	for _, n := range v.Nodes {
		if !n.has(o.find) {
			continue
		}
		id := n.id()
		label := n.Label
		if label == "" {
			label = n.Desc
		}
		if label == "" {
			label = n.Hint
		}
		flags := n.flags()
		act := n.action() || len(flags) > 0 || o.find != ""
		if !act && (label == "" || o.actions) {
			continue
		}
		if len(controls)+len(labels) >= limit {
			res["more"] = true
			break
		}
		label = clip(label, 120)
		if !act {
			labels = append(labels, label)
			continue
		}
		key := id
		if key == "" {
			key = label
		}
		if key == "" {
			key = fmt.Sprintf("%d,%d", n.Center[0], n.Center[1])
		}
		if len(flags) > 0 {
			states[key] = flags
		}
		if id != "" {
			item := []string{id, label}
			if n.Desc != "" && n.Desc != label {
				item = append(item, clip(n.Desc, 120))
			}
			controls = append(controls, item)
		} else if label != "" {
			controls = append(controls, label)
		} else {
			controls = append(controls, n.Center)
		}
	}
	if len(controls) > 0 {
		res["controls"] = controls
	}
	if len(labels) > 0 {
		res["labels"] = labels
	}
	if len(states) > 0 {
		res["states"] = states
	}
	if v.Truncated {
		res["truncated"] = true
	}
	return res
}

func (v tree) selectPoint(kind, q string) ([2]int, error) {
	var zero [2]int
	if v.Truncated {
		return zero, fmt.Errorf("incomplete screen. Use explicit coordinates")
	}
	if q == "" {
		return zero, fmt.Errorf("empty selector")
	}
	if kind == "" && strings.HasPrefix(q, "@") {
		rev, num, _ := strings.Cut(q[1:], ".")
		if v.rev() != rev {
			return zero, fmt.Errorf("screen changed. Run blueitz s")
		}
		i, e := strconv.Atoi(num)
		if e != nil || i < 1 || i > len(v.Nodes) || !v.Nodes[i-1].action() || v.Nodes[i-1].Disabled {
			return zero, fmt.Errorf("invalid or disabled target")
		}
		return v.Nodes[i-1].Center, nil
	}
	points := map[[2]int]bool{}
	for _, n := range v.Nodes {
		if n.Disabled {
			continue
		}
		byID := q == n.ID || q == n.id()
		byText := q == n.Label || q == n.Desc || q == n.Hint || q == clean(n.Label) || q == clean(n.Desc)
		if (kind != "--text" && byID) || (kind != "--id" && byText) {
			points[n.Center] = true
		}
	}
	if len(points) != 1 {
		return zero, fmt.Errorf("%d locations. Use blueitz s --find or @REV.N", len(points))
	}
	for p := range points {
		return p, nil
	}
	return zero, fmt.Errorf("missing target")
}
