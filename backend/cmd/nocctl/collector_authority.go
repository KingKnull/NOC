package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"time"

	"noc.local/platform/internal/collectorauth"
	"noc.local/platform/internal/evidence"
)

func collectorAuthorityCommand(command string, args []string) error {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	input := flags.String("input", "", "Exact source/authorization JSON file")
	expected := flags.String("expected-sha256", "", "Independently reviewed exact input SHA256")
	keyFile := flags.String("key", "", "Separately held private key for seal; trusted public key for verify")
	keyID := flags.String("key-id", "", "Independently provisioned SHA256 of raw Ed25519 public key; required for verify")
	output := flags.String("output", "", "New private output file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *input == "" || *output == "" || *keyFile == "" || !collectorauth.Digest(*expected) {
		return fmt.Errorf("--input, --expected-sha256, --key and --output are required")
	}
	raw, err := evidence.Read(*input)
	if err != nil {
		return err
	}
	if len(raw) > collectorauth.MaxBytes || evidence.Hash(raw) != *expected {
		return fmt.Errorf("invalid reviewed input identity")
	}
	var result []byte
	if command == "collector-repair-seal" {
		key, err := evidence.PrivateKey(*keyFile)
		if err != nil {
			return err
		}
		result, err = collectorauth.Seal(raw, key, time.Now())
		if err != nil {
			return err
		}
	} else {
		key, err := evidence.PublicKey(*keyFile)
		if err != nil {
			return err
		}
		if !collectorauth.Digest(*keyID) || evidence.Hash(key) != *keyID {
			return fmt.Errorf("invalid independently provisioned signing key identity")
		}
		verified, err := collectorauth.Verify(raw, key, *expected, time.Now())
		if err != nil {
			return err
		}
		result, err = json.Marshal(verified)
		if err != nil {
			return err
		}
	}
	if err := evidence.Write(*output, result); err != nil {
		return err
	}
	fmt.Printf("Collector repair artifact written; SHA256 %s. Current authority claim and host execution remain separate.\n", evidence.Hash(result))
	return nil
}
