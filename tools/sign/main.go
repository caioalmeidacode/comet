package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

const publisher = "carnaleffigy"

func main() {
	existing := flag.Bool("existing", false, "skip signing when this machine has no signing key")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/sign [-existing] <file.exe>...")
		os.Exit(2)
	}
	id, err := loadIdentity(identityDir())
	if errors.Is(err, os.ErrNotExist) {
		if *existing {
			fmt.Println("No signing key on this machine: left unsigned")
			return
		}
		id, err = createIdentity(identityDir())
	}
	if err != nil {
		fail(err)
	}
	for _, path := range flag.Args() {
		image, err := os.ReadFile(path)
		if err != nil {
			fail(err)
		}
		signed, err := id.sign(image)
		if err != nil {
			fail(fmt.Errorf("%s: %w", path, err))
		}
		if err := os.WriteFile(path, signed, 0o755); err != nil {
			fail(err)
		}
		fmt.Printf("Signed by %s: %s\n", publisher, path)
	}
}

func identityDir() string {
	if dir := os.Getenv("CARNALEFFIGY_SIGNING"); dir != "" {
		return dir
	}
	base, err := os.UserConfigDir()
	if err != nil {
		fail(err)
	}
	return filepath.Join(base, publisher)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "sign:", err)
	os.Exit(1)
}
