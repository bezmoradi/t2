package main

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
)

const (
	buildVersionCommand = 0x32
	macOSPlatform       = 1
	buildVersionSize    = 16
)

func printMachoFacts(program string) error {
	content, err := os.ReadFile(program)
	if err != nil {
		return err
	}
	file, err := macho.NewFile(bytes.NewReader(content))
	if err != nil {
		return fmt.Errorf("%s isn't a whole program for one Mac processor: %w", program, err)
	}
	facts := []string{"machine " + machineName(file.Cpu)}
	for _, load := range file.Loads {
		if library, ok := load.(*macho.Dylib); ok {
			facts = append(facts, "library "+library.Name)
			continue
		}
		raw := load.Raw()
		if len(raw) >= buildVersionSize && file.ByteOrder.Uint32(raw) == buildVersionCommand {
			facts = append(facts, oldestSystem(raw, file.ByteOrder))
		}
	}
	fmt.Println(strings.Join(facts, "\n"))
	return nil
}

func machineName(processor macho.Cpu) string {
	switch processor {
	case macho.CpuAmd64:
		return "x86_64"
	case macho.CpuArm64:
		return "arm64"
	}
	return processor.String()
}

func oldestSystem(command []byte, order binary.ByteOrder) string {
	platform, version := order.Uint32(command[8:]), order.Uint32(command[12:])
	name := "macos"
	if platform != macOSPlatform {
		name = fmt.Sprintf("platform-%d", platform)
	}
	return fmt.Sprintf("%s %d.%d", name, version>>16, version>>8&0xff)
}
