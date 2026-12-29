// Command profile-catalog generates a catalog from signed suite manifests.
package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
)

func main() {
	keyHex := flag.String("key-hex", "", "trusted publisher Ed25519 public key in hexadecimal")
	flag.Parse()
	key, err := hex.DecodeString(*keyHex)
	if err != nil || len(key) != ed25519.PublicKeySize || flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: profile-catalog -key-hex TRUSTED_PUBLIC_KEY manifest.json [manifest.json ...]")
		os.Exit(2)
	}
	catalog, err := bedrockprofile.GenerateCatalog(flag.Args(), ed25519.PublicKey(key))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(catalog); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
