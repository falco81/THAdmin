package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestUnRNC(t *testing.T) {
	if b, err := unRNC([]byte("not packed at all, just text")); err != nil || string(b) != "not packed at all, just text" {
		t.Fatal(b, err)
	}
	body := []byte("some packed bytes")
	head := append([]byte("RNC\x01"), make([]byte, 14)...)
	binary.BigEndian.PutUint32(head[4:], 16)
	binary.BigEndian.PutUint32(head[8:], uint32(len(body)))
	binary.BigEndian.PutUint16(head[14:], rncSum(body)+1)
	if _, err := unRNC(append(head, body...)); err == nil {
		t.Error("a wrong checksum was accepted")
	}
	// Whatever the bytes are, damaged files only bring an error.
	for i := range 2000 {
		b := bytes.Repeat([]byte{byte(i), byte(i >> 3), byte(i * 7)}, 40)
		h := bytes.Clone(head)
		binary.BigEndian.PutUint32(h[4:], 500)
		binary.BigEndian.PutUint32(h[8:], uint32(len(b)))
		binary.BigEndian.PutUint16(h[14:], rncSum(b))
		if _, err := unRNC(append(h, b...)); err == nil {
			t.Fatal("nonsense was accepted")
		}
	}
}
