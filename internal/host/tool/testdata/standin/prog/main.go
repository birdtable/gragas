// Command standin is the stand-in enforcer the Steps adapter's tests run: a built program that prints what an
// enforcer prints. It reads its arguments, the fixtures they name and, for check, a standin.json of the folder
// it runs in, and nothing else (it was a shell script, which no system but Unix runs).
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "--version":
		fmt.Println("standin version 1.4.2 (a stand-in)")
	case "print-config":
		fmt.Println(`{"rules":{"no-bad":["error",{}],"no-todo":["warn",{}]}}`)
	case "run":
		// run --out <output> <fixtures>
		if len(args) < 4 {
			return 2
		}
		f, err := os.Open(args[3])
		if err != nil {
			fmt.Fprintln(os.Stderr, "standin:", err)
			return 2
		}
		defer func() { _ = f.Close() }()
		var issues []string
		sc := bufio.NewScanner(f)
		for n := 1; sc.Scan(); n++ {
			if strings.Contains(sc.Text(), "BAD") {
				issues = append(issues, fmt.Sprintf(`{"rule":"no-bad","file":"%s","line":%d}`, filepath.Base(args[3]), n))
			}
		}
		fmt.Printf("{\"issues\":[%s]}\n", strings.Join(issues, ","))
		if len(issues) > 0 {
			return 1
		}
	case "check":
		// check <fixture>...: a line holding BAD is path:line:no-bad:message,
		// as the standin plugin reads a finding
		return check(args[1:])
	case "claim":
		// claim <file of the project> <example>: a claim's command
		if len(args) != 3 {
			return 2
		}
		return claim(args[1], args[2])
	default:
		fmt.Fprintf(os.Stderr, "standin: no command %s\n", cmd)
		return 2
	}
	return 0
}

// claim tries to read the project's file and to write beside it, and names no-x
// on the bad example only where both were denied: a claim is proven by it only
// behind the block.
func claim(project, example string) int {
	_, read := os.ReadFile(project)                      //nolint:gosec // the file the test names, which the block denies
	wrote := os.WriteFile(project+".beside", nil, 0o600) //nolint:gosec // the same
	if !errors.Is(read, fs.ErrPermission) || !errors.Is(wrote, fs.ErrPermission) {
		fmt.Fprintf(os.Stderr, "standin: the project was not held: read %v, write %v\n", read, wrote)
		return 3
	}
	b, err := os.ReadFile(example) //nolint:gosec // the example the run names
	if err != nil {
		fmt.Fprintln(os.Stderr, "standin:", err)
		return 2
	}
	if strings.Contains(string(b), "bad") {
		fmt.Println(example + ":1: (no-x)")
		return 1
	}
	return 0
}

// check prints each line of the fixtures that holds BAD, and is 1 when one does. A standin.json beside them
// with the line "no-bad off" switches that off, as a project's config does a rule.
func check(fixtures []string) int {
	config, err := os.ReadFile("standin.json")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintln(os.Stderr, "standin:", err)
		return 2
	}
	if slices.Contains(strings.Split(string(config), "\n"), "no-bad off") {
		return 0
	}
	code := 0
	for _, name := range fixtures {
		b, err := os.ReadFile(name) //nolint:gosec // the fixture the step names, in the scratch folder
		if err != nil {
			fmt.Fprintln(os.Stderr, "standin:", err)
			return 2
		}
		for n, line := range strings.Split(string(b), "\n") {
			if strings.Contains(line, "BAD") {
				fmt.Printf("%s:%d:no-bad:a line says BAD\n", name, n+1)
				code = 1
			}
		}
	}
	return code
}
