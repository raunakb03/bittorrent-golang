package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode"
)

var _ = json.Marshal

func  decodeBencodeString(bencodedString string) (interface{}, error) {
	firstColonIndex := strings.Index(bencodedString, ":")
	if firstColonIndex == -1 {
		return "", fmt.Errorf("invalid string: missing ':'")
	}

	length, err := strconv.Atoi(bencodedString[:firstColonIndex])
	if err != nil {
		return "", err
	}
	if length < 0 {
		return "", fmt.Errorf("invalid string length %d", length)
	}

	start := firstColonIndex + 1
	end := start + length
	if end > len(bencodedString) {
		return "", fmt.Errorf("string length %d exceeds available data", length)
	}

	return bencodedString[start:end], nil
}

func decodeBencodeInt(bencodedString string) (interface{}, error) {
	eIdx := strings.Index(bencodedString, "e")
	if eIdx == -1 {
		return "", fmt.Errorf("invalid integer: missing 'e'")
	}

	val, err := strconv.Atoi(bencodedString[1:eIdx])
	if err != nil {
		return "", err
	}

	return val, nil
}


func decodeBencode(bencodedString string) (interface{}, error) {
	if len(bencodedString) == 0 {
		return "", fmt.Errorf("error decoding: Input length 0")
	}
	if unicode.IsDigit(rune(bencodedString[0])) {
		return decodeBencodeString(bencodedString)
	} else if bencodedString[0] == 'i' {
		return decodeBencodeInt(bencodedString)
	} 

	return "", fmt.Errorf("error decoding: Invalid input: %s", bencodedString)
}

func main() {
	command := os.Args[1]
	if command == "decode" {
		bencodedValue := os.Args[2]
		decoded, err := decodeBencode(bencodedValue)
		if err != nil {
			fmt.Println(err)
			return
		}
		jsonOutput, _ := json.Marshal(decoded)
		fmt.Println(string(jsonOutput))
	} else {
		fmt.Println("Unknown command: " + command)
		os.Exit(1)
	}
}
