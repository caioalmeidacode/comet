package main

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/binary"
	"errors"
	"sort"
	"time"
)

const (
	pe32Plus        = 0x20B
	checksumOffset  = 64
	securityOffset  = 144
	certHeaderSize  = 8
	certRevision    = 0x0200
	certTypePKCS7   = 0x0002
	classContext    = asn1.ClassContextSpecific
	tagExplicitZero = 0
)

var (
	oidSignedData    = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidContentType   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}
	oidMessageDigest = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}
	oidSigningTime   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 5}
	oidRSA           = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
	oidSHA256        = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidIndirectData  = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 2, 1, 4}
	oidStatementType = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 2, 1, 11}
	oidOpusInfo      = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 2, 1, 12}
	oidPEImage       = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 2, 1, 15}
	oidIndividual    = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 2, 1, 21}
	peImageData      = []byte{0x30, 0x09, 0x03, 0x01, 0x00, 0xA0, 0x04, 0xA2, 0x02, 0x80, 0x00}
)

func (id *identity) sign(image []byte) ([]byte, error) {
	optional, err := optionalHeader(image)
	if err != nil {
		return nil, err
	}
	image = unsigned(image, optional)
	signature, err := id.signedData(imageDigest(image, optional))
	if err != nil {
		return nil, err
	}
	for len(signature)%8 != 0 {
		signature = append(signature, 0)
	}
	size := certHeaderSize + len(signature)
	binary.LittleEndian.PutUint32(image[optional+securityOffset:], uint32(len(image)))
	binary.LittleEndian.PutUint32(image[optional+securityOffset+4:], uint32(size))
	image = binary.LittleEndian.AppendUint32(image, uint32(size))
	image = binary.LittleEndian.AppendUint16(image, certRevision)
	image = binary.LittleEndian.AppendUint16(image, certTypePKCS7)
	image = append(image, signature...)
	binary.LittleEndian.PutUint32(image[optional+checksumOffset:], checksum(image, optional+checksumOffset))
	return image, nil
}

func optionalHeader(image []byte) (int, error) {
	invalid := errors.New("not a 64-bit Windows executable")
	if len(image) < 64 || image[0] != 'M' || image[1] != 'Z' {
		return 0, invalid
	}
	header := int(binary.LittleEndian.Uint32(image[60:]))
	optional := header + 24
	if header < 0 || len(image) < optional+securityOffset+8 || !bytes.Equal(image[header:header+4], []byte("PE\x00\x00")) {
		return 0, invalid
	}
	if binary.LittleEndian.Uint16(image[optional:]) != pe32Plus {
		return 0, invalid
	}
	return optional, nil
}

func unsigned(image []byte, optional int) []byte {
	end := len(image)
	if at := int(binary.LittleEndian.Uint32(image[optional+securityOffset:])); at > 0 && at < end {
		end = at
	}
	out := append(make([]byte, 0, end+8192), image[:end]...)
	for len(out)%8 != 0 {
		out = append(out, 0)
	}
	clear(out[optional+securityOffset : optional+securityOffset+8])
	clear(out[optional+checksumOffset : optional+checksumOffset+4])
	return out
}

func imageDigest(image []byte, optional int) []byte {
	h := sha256.New()
	h.Write(image[:optional+checksumOffset])
	h.Write(image[optional+checksumOffset+4 : optional+securityOffset])
	h.Write(image[optional+securityOffset+8:])
	return h.Sum(nil)
}

func checksum(image []byte, skip int) uint32 {
	var sum uint32
	for i := 0; i < len(image); i += 2 {
		if i == skip || i == skip+2 {
			continue
		}
		word := uint32(image[i])
		if i+1 < len(image) {
			word |= uint32(image[i+1]) << 8
		}
		sum += word
		sum = sum>>16 + sum&0xFFFF
	}
	sum = sum>>16 + sum&0xFFFF
	return sum + uint32(len(image))
}

func (id *identity) signedData(digest []byte) ([]byte, error) {
	algorithm := sequence(encode(oidSHA256), []byte{asn1.TagNull, 0})
	content := sequence(
		sequence(encode(oidPEImage), peImageData),
		sequence(algorithm, encode(digest)),
	)
	var body asn1.RawValue
	if _, err := asn1.Unmarshal(content, &body); err != nil {
		return nil, err
	}
	contentDigest := sha256.Sum256(body.Bytes)
	attributes := [][]byte{
		attribute(oidContentType, encode(oidIndirectData)),
		attribute(oidMessageDigest, encode(contentDigest[:])),
		attribute(oidSigningTime, encode(time.Now().UTC())),
		attribute(oidStatementType, sequence(encode(oidIndividual))),
		attribute(oidOpusInfo, sequence()),
	}
	sort.Slice(attributes, func(i, j int) bool { return bytes.Compare(attributes[i], attributes[j]) < 0 })
	sum := sha256.Sum256(set(attributes...))
	signature, err := rsa.SignPKCS1v15(rand.Reader, id.key, crypto.SHA256, sum[:])
	if err != nil {
		return nil, err
	}
	signer := sequence(
		encode(1),
		sequence(id.cert.RawIssuer, encode(id.cert.SerialNumber)),
		algorithm,
		wrap(classContext, tagExplicitZero, attributes...),
		sequence(encode(oidRSA), []byte{asn1.TagNull, 0}),
		encode(signature),
	)
	signed := sequence(
		encode(1),
		set(algorithm),
		sequence(encode(oidIndirectData), wrap(classContext, tagExplicitZero, content)),
		wrap(classContext, tagExplicitZero, id.cert.Raw),
		set(signer),
	)
	return sequence(encode(oidSignedData), wrap(classContext, tagExplicitZero, signed)), nil
}

func attribute(id asn1.ObjectIdentifier, value []byte) []byte {
	return sequence(encode(id), set(value))
}

func encode(v any) []byte {
	out, err := asn1.Marshal(v)
	if err != nil {
		panic(err)
	}
	return out
}

func wrap(class, tag int, parts ...[]byte) []byte {
	return encode(asn1.RawValue{Class: class, Tag: tag, IsCompound: true, Bytes: bytes.Join(parts, nil)})
}

func sequence(parts ...[]byte) []byte {
	return wrap(asn1.ClassUniversal, asn1.TagSequence, parts...)
}

func set(parts ...[]byte) []byte { return wrap(asn1.ClassUniversal, asn1.TagSet, parts...) }
