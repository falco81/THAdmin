package main

// The files of Theme Hospital are packed with RNC (method 1). This follows rnc.cpp of CorsixTH,
// which is based on dernc by Simon Tatham; see THIRD-PARTY.md.

import (
	"encoding/binary"
	"errors"
)

var errRNC = errors.New("a file of the game is damaged")

type rncBits struct {
	data []byte
	at   int
	buf  uint32
	n    int
}

func (b *rncBits) word() (v uint32, ok bool) {
	switch {
	case b.at < 0 || b.at >= len(b.data):
		return 0, false
	case b.at == len(b.data)-1:
		return uint32(b.data[b.at]), true
	}
	return uint32(b.data[b.at]) | uint32(b.data[b.at+1])<<8, true
}

func (b *rncBits) read(n int) uint32 {
	v := b.buf & (1<<n - 1)
	b.skip(n)
	return v
}

func (b *rncBits) skip(n int) {
	b.buf >>= n
	if b.n -= n; b.n < 16 {
		b.at += 2
		if w, ok := b.word(); ok {
			b.buf |= w << max(b.n, 0)
			b.n += 16
		}
	}
}

// refill goes on after bytes that were taken straight from the data.
func (b *rncBits) refill() {
	b.n = max(0, b.n-16)
	b.buf &= 1<<b.n - 1
	if w, ok := b.word(); ok {
		b.buf |= w << b.n
		b.n += 16
	}
}

type rncCode struct {
	code       uint32
	len, value int
}

func (b *rncBits) table(old []rncCode) []rncCode {
	num := int(b.read(5))
	if num == 0 {
		return old
	}
	lens := make([]int, num)
	for i := range lens {
		lens[i] = int(b.read(4))
	}
	var out []rncCode
	code := uint32(0)
	for l := 1; l <= 15; l++ {
		for v, n := range lens {
			if n == l {
				r := uint32(0)
				for i := range l {
					r |= code >> i & 1 << (l - 1 - i)
				}
				out = append(out, rncCode{r, l, v})
				code++
			}
		}
		code <<= 1
	}
	return out
}

func (b *rncBits) value(t []rncCode) (int, error) {
	for _, c := range t {
		if b.buf&(1<<c.len-1) != c.code {
			continue
		}
		b.skip(c.len)
		if c.value < 2 {
			return c.value, nil
		}
		return 1<<(c.value-1) | int(b.read(c.value-1)), nil
	}
	return 0, errRNC
}

func rncSum(data []byte) uint16 {
	var v uint16
	for _, c := range data {
		v ^= uint16(c)
		for range 8 {
			if v&1 != 0 {
				v = v>>1 ^ 0xA001
			} else {
				v >>= 1
			}
		}
	}
	return v
}

// unRNC unpacks a file of the original game. Other data comes back as it is.
func unRNC(in []byte) ([]byte, error) {
	if len(in) < 18 || string(in[:4]) != "RNC\x01" {
		return in, nil
	}
	size, packed := int(binary.BigEndian.Uint32(in[4:])), int(binary.BigEndian.Uint32(in[8:]))
	if size > 64<<20 || packed > len(in)-18 || rncSum(in[18:18+packed]) != binary.BigEndian.Uint16(in[14:]) {
		return nil, errRNC
	}
	b := &rncBits{data: in[18 : 18+packed]}
	b.refill()
	b.skip(2)
	out := make([]byte, 0, size)
	var raw, far, length []rncCode
	for len(out) < size {
		raw, far, length = b.table(raw), b.table(far), b.table(length)
		for n := int(b.read(16)); ; {
			l, err := b.value(raw)
			if err != nil {
				return nil, err
			}
			if l > 0 {
				if b.at+l > len(b.data) || len(out)+l > size {
					return nil, errRNC
				}
				out = append(out, b.data[b.at:b.at+l]...)
				b.at += l
				b.refill()
			}
			if n--; n <= 0 {
				break
			}
			back, err := b.value(far)
			if err != nil {
				return nil, err
			}
			l, err = b.value(length)
			if err != nil {
				return nil, err
			}
			if back+1 > len(out) || len(out)+l+2 > size {
				return nil, errRNC
			}
			for range l + 2 {
				out = append(out, out[len(out)-back-1])
			}
		}
	}
	if rncSum(out) != binary.BigEndian.Uint16(in[12:]) {
		return nil, errRNC
	}
	return out, nil
}
