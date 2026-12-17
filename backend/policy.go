package main

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"sort"
	"strings"
	"unicode"
)

type Policy struct {
	Client string `json:"client"`
	Group  string `json:"group"`
}

const header = "# Control Room generated fragment. Review before merging.\nrules:\n"

func ruleName(s string) bool {
	if !label(s) || s == "GLOBAL" || len(s) > 128 || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsSymbol(r) && !unicode.IsMark(r) && !strings.ContainsRune(" _.-", r) {
			return false
		}
		if r < 128 && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" _.-", r) {
			return false
		}
	}
	return true
}
func ruleLine(p Policy) string {
	family, bits := "SRC-IP-CIDR", 32
	if strings.Contains(p.Client, ":") {
		bits = 128
	}
	return fmt.Sprintf("  - '%s,%s/%d,%s'\n", family, p.Client, bits, p.Group)
}
func readPolicy(path string) ([]Policy, error) {
	rows := []Policy{}
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return rows, nil
	}
	if e != nil {
		return nil, e
	}
	invalid := errors.New("invalid policy")
	if string(b) == "# Control Room generated fragment. Review before merging.\nrules: []\n" {
		return rows, nil
	}
	rest, ok := strings.CutPrefix(string(b), header)
	if !ok {
		return nil, invalid
	}
	for _, line := range strings.Split(strings.TrimSuffix(rest, "\n"), "\n") {
		parts := strings.Split(line, ",")
		if len(parts) != 3 {
			return nil, invalid
		}
		client, _, _ := strings.Cut(parts[1], "/")
		p := Policy{client, strings.TrimSuffix(parts[2], "'")}
		if !privateIP(client) || !ruleName(p.Group) || ruleLine(p) != line+"\n" {
			return nil, invalid
		}
		rows = append(rows, p)
	}
	return rows, nil
}
func updatePolicy(path string, arg Args, g inventory) Result {
	if !privateIP(arg.Client) {
		return problem("Use a private client IP address.")
	}
	ip, _ := netip.ParseAddr(arg.Client)
	arg.Client = ip.String()
	if arg.Group != "" && (!ruleName(arg.Group) || g.Proxies[arg.Group].Now == "") {
		return problem("Select an existing group with a simple name.")
	}
	rows, e := readPolicy(path)
	if e != nil {
		return problem("Refusing to overwrite an unrecognized file.")
	}
	keep := []Policy{}
	for _, p := range rows {
		old, _ := netip.ParseAddr(p.Client)
		if old != ip {
			keep = append(keep, p)
		}
	}
	if arg.Group != "" {
		keep = append(keep, Policy{arg.Client, arg.Group})
	}
	if len(keep) > 128 {
		return problem("Policy limit reached.")
	}
	sort.Slice(keep, func(i, j int) bool { return keep[i].Client < keep[j].Client })
	var b strings.Builder
	if len(keep) == 0 {
		b.WriteString(strings.TrimSuffix(header, "\n") + " []\n")
	} else {
		b.WriteString(header)
		for _, p := range keep {
			b.WriteString(ruleLine(p))
		}
	}
	if atomicWrite(path, []byte(b.String())) != nil {
		return problem("Cannot write policy fragment.")
	}
	return Result{Message: "Saved for manual review and merge. Running rules are unchanged."}
}
