package main

import (
	"reflect"
	"testing"
	"time"
)

// Each case is run with a timeout so an infinite loop in the decoder
// fails the test instead of hanging `go test` forever.
const decodeTimeout = 2 * time.Second

type decodeResult struct {
	res DecodeRes
	err error
	pan interface{}
}

func runDecode(t *testing.T, input string) decodeResult {
	t.Helper()
	done := make(chan decodeResult, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- decodeResult{pan: r}
			}
		}()
		res, err := decodeBencode(input)
		done <- decodeResult{res: res, err: err}
	}()

	select {
	case out := <-done:
		if out.pan != nil {
			t.Fatalf("decodeBencode(%q) panicked: %v", input, out.pan)
		}
		return out
	case <-time.After(decodeTimeout):
		t.Fatalf("decodeBencode(%q) did not return within %v (infinite loop?)", input, decodeTimeout)
		return decodeResult{}
	}
}

func checkValid(t *testing.T, input string, want interface{}) {
	t.Helper()
	out := runDecode(t, input)
	if out.err != nil {
		t.Fatalf("decodeBencode(%q) returned error: %v", input, out.err)
	}
	if !reflect.DeepEqual(out.res.res, want) {
		t.Fatalf("decodeBencode(%q)\n  got:  %#v\n  want: %#v", input, out.res.res, want)
	}
}

func checkError(t *testing.T, input string) {
	t.Helper()
	out := runDecode(t, input)
	if out.err == nil {
		t.Fatalf("decodeBencode(%q) expected an error, got result %#v", input, out.res.res)
	}
}

func TestDecodeString(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"5:hello", "hello"},
		{"0:", ""},
		{"1:a", "a"},
		{"10:hello12345", "hello12345"},
		{"3:a:b", "a:b"},     // colon inside the string
		{"5:abcde", "abcde"}, // 'e' inside the string
		{"4:i42e", "i42e"},   // looks like an int, but it's a string
	}
	for _, c := range cases {
		t.Run(c.input, func(t *testing.T) {
			checkValid(t, c.input, c.want)
		})
	}
}

func TestDecodeInt(t *testing.T) {
	cases := []struct {
		input string
		want  int
	}{
		{"i0e", 0},
		{"i52e", 52},
		{"i-42e", -42},
		{"i4294967300e", 4294967300}, // larger than 32 bits
	}
	for _, c := range cases {
		t.Run(c.input, func(t *testing.T) {
			checkValid(t, c.input, c.want)
		})
	}
}

func TestDecodeList(t *testing.T) {
	cases := []struct {
		input string
		want  []interface{}
	}{
		{"le", []interface{}{}},
		{"li52ee", []interface{}{52}},
		{"l5:helloe", []interface{}{"hello"}},
		{"l5:helloi52ee", []interface{}{"hello", 52}},
		{"li1ei2ei3ee", []interface{}{1, 2, 3}},
		{"lli4eei5ee", []interface{}{[]interface{}{4}, 5}},
		{"llleee", []interface{}{[]interface{}{[]interface{}{}}}},
		{"l3:abcli1ei2eee", []interface{}{"abc", []interface{}{1, 2}}},
		{"lli1eeli2eee", []interface{}{[]interface{}{1}, []interface{}{2}}},
		{"l4:spaml1:a1:bei7ee", []interface{}{"spam", []interface{}{"a", "b"}, 7}},
	}
	for _, c := range cases {
		t.Run(c.input, func(t *testing.T) {
			checkValid(t, c.input, c.want)
		})
	}
}

// func TestDecodeErrors(t *testing.T) {
// 	cases := []struct {
// 		name  string
// 		input string
// 	}{
// 		{"empty input", ""},
// 		{"string longer than data", "5:abc"},
// 		{"string missing colon", "5abc"},
// 		{"int missing e", "i42"},
// 		{"int not a number", "iabce"},
// 		{"list missing e", "li1e"},
// 		{"nested list missing e", "lli1ee"},
// 		{"unknown type", "x"},
// 	}
// 	for _, c := range cases {
// 		t.Run(c.name, func(t *testing.T) {
// 			checkError(t, c.input)
// 		})
// 	}
// }
