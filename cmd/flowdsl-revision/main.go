// Command flowdsl-revision computes FlowDSL revision hashes, interface
// digests and compatibility reports. It reads JSON; convert YAML first.
//
//	flowdsl-revision hash      [-lock lock.json] doc.json
//	flowdsl-revision interface doc.json flowId
//	flowdsl-revision compat    [-old-lock f] [-new-lock f] [-outputs-contract] old.json new.json
//	flowdsl-revision manifest  old.flowdsl-node.json new.flowdsl-node.json
//	flowdsl-revision bump      fromVersion toVersion class
//
// Output is JSON on stdout. compat and manifest exit 0 whatever the class;
// bump exits 1 when the declared bump is too small.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/flowdsl/flowdsl-go/pkg/compat"
	"github.com/flowdsl/flowdsl-go/pkg/revision"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "hash":
		err = cmdHash(os.Args[2:])
	case "interface":
		err = cmdInterface(os.Args[2:])
	case "compat":
		err = cmdCompat(os.Args[2:])
	case "manifest":
		err = cmdManifest(os.Args[2:])
	case "bump":
		err = cmdBump(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "flowdsl-revision:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  flowdsl-revision hash      [-lock lock.json] doc.json
  flowdsl-revision interface doc.json flowId
  flowdsl-revision compat    [-old-lock f] [-new-lock f] [-outputs-contract] old.json new.json
  flowdsl-revision manifest  old.flowdsl-node.json new.flowdsl-node.json
  flowdsl-revision bump      fromVersion toVersion patch|minor|breaking`)
	os.Exit(2)
}

func readDoc(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	v, err := revision.ParseJSON(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: not a JSON object", path)
	}
	return m, nil
}

func readLock(path string) (*revision.Lock, error) {
	if path == "" {
		return nil, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var l revision.Lock
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &l, nil
}

func emit(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func cmdHash(args []string) error {
	fs := flag.NewFlagSet("hash", flag.ExitOnError)
	lockPath := fs.String("lock", "", "lock JSON file (default: empty lock)")
	fs.Parse(args)
	if fs.NArg() != 1 {
		usage()
	}
	doc, err := readDoc(fs.Arg(0))
	if err != nil {
		return err
	}
	lock, err := readLock(*lockPath)
	if err != nil {
		return err
	}
	if lock == nil {
		lock = &revision.Lock{}
	}
	h, err := revision.Compute(doc, *lock)
	if err != nil {
		return err
	}
	return emit(h)
}

func cmdInterface(args []string) error {
	if len(args) != 2 {
		usage()
	}
	doc, err := readDoc(args[0])
	if err != nil {
		return err
	}
	iface, err := revision.FlowInterface(doc, args[1], nil)
	if err != nil {
		return err
	}
	d, err := iface.Digest()
	if err != nil {
		return err
	}
	return emit(map[string]any{"interface": d, "value": iface.Value()})
}

func cmdCompat(args []string) error {
	fs := flag.NewFlagSet("compat", flag.ExitOnError)
	oldLock := fs.String("old-lock", "", "lock of the old revision")
	newLock := fs.String("new-lock", "", "lock of the new revision")
	outputs := fs.Bool("outputs-contract", false, "treat flow outputs as produced (the flow is a sub-flow)")
	fs.Parse(args)
	if fs.NArg() != 2 {
		usage()
	}
	od, err := readDoc(fs.Arg(0))
	if err != nil {
		return err
	}
	nd, err := readDoc(fs.Arg(1))
	if err != nil {
		return err
	}
	ol, err := readLock(*oldLock)
	if err != nil {
		return err
	}
	nl, err := readLock(*newLock)
	if err != nil {
		return err
	}
	r, err := compat.Compare(compat.Revision{Document: od, Lock: ol}, compat.Revision{Document: nd, Lock: nl}, compat.Options{OutputsAreContract: *outputs})
	if err != nil {
		return err
	}
	return emit(r)
}

func cmdManifest(args []string) error {
	if len(args) != 2 {
		usage()
	}
	o, err := readDoc(args[0])
	if err != nil {
		return err
	}
	n, err := readDoc(args[1])
	if err != nil {
		return err
	}
	r, err := compat.CompareManifests(o, n)
	if err != nil {
		return err
	}
	return emit(r)
}

func cmdBump(args []string) error {
	if len(args) != 3 {
		usage()
	}
	c, err := compat.ParseClass(args[2])
	if err != nil {
		return err
	}
	return compat.CheckBump(args[0], args[1], c)
}
