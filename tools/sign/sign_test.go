package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func blankImage() []byte {
	image := make([]byte, 1021)
	copy(image, "MZ")
	binary.LittleEndian.PutUint32(image[60:], 128)
	copy(image[128:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(image[152:], pe32Plus)
	return image
}

func TestSignKeepsTheImageAndItsDigest(t *testing.T) {
	dir := t.TempDir()
	created, err := createIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	id, err := loadIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !id.key.Equal(created.key) || id.cert.Subject.CommonName != publisher {
		t.Fatal("the stored identity changed")
	}
	image := blankImage()
	optional, err := optionalHeader(image)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := id.sign(image)
	if err != nil {
		t.Fatal(err)
	}
	again, err := id.sign(signed)
	if err != nil {
		t.Fatal(err)
	}
	before := imageDigest(unsigned(image, optional), optional)
	if !bytes.Equal(before, imageDigest(unsigned(signed, optional), optional)) {
		t.Fatal("signing changed the program")
	}
	if !bytes.Contains(signed, before) || len(again) != len(signed) {
		t.Fatal("the signature does not cover the program")
	}
}

func TestSignRejectsOtherFiles(t *testing.T) {
	if _, err := (&identity{}).sign([]byte("plain text")); err == nil {
		t.Fatal("a text file was accepted")
	}
}
