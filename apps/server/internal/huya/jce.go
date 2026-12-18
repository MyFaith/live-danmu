package huya

import (
	"bytes"
	"encoding/binary"
)

type JceWriter struct {
	buf bytes.Buffer
}

func (w *JceWriter) WriteHead(typ byte, tag int) {
	if tag < 15 {
		w.buf.WriteByte(byte(tag<<4) | (typ & 0x0f))
	} else {
		w.buf.WriteByte(byte(15<<4) | (typ & 0x0f))
		w.buf.WriteByte(byte(tag))
	}
}

func (w *JceWriter) WriteInt32(val int32, tag int) {
	if val == 0 {
		w.WriteHead(12, tag)
		return
	}
	if val >= -128 && val <= 127 {
		w.WriteHead(0, tag)
		w.buf.WriteByte(byte(int8(val)))
	} else if val >= -32768 && val <= 32767 {
		w.WriteHead(1, tag)
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(int16(val)))
		w.buf.Write(b[:])
	} else {
		w.WriteHead(2, tag)
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(val))
		w.buf.Write(b[:])
	}
}

func (w *JceWriter) WriteString(str string, tag int) {
	sb := []byte(str)
	if len(sb) <= 255 {
		w.WriteHead(6, tag)
		w.buf.WriteByte(byte(len(sb)))
		w.buf.Write(sb)
	} else {
		w.WriteHead(7, tag)
		var lb [4]byte
		binary.BigEndian.PutUint32(lb[:], uint32(len(sb)))
		w.buf.Write(lb[:])
		w.buf.Write(sb)
	}
}

func (w *JceWriter) WriteBytes(data []byte, tag int) {
	w.WriteHead(13, tag)
	w.WriteHead(0, 0)
	w.WriteInt32(int32(len(data)), 0)
	w.buf.Write(data)
}

func (w *JceWriter) WriteStringList(arr []string, tag int) {
	w.WriteHead(9, tag)
	w.WriteInt32(int32(len(arr)), 0)
	for _, s := range arr {
		w.WriteString(s, 0)
	}
}

func (w *JceWriter) Bytes() []byte {
	return append([]byte(nil), w.buf.Bytes()...)
}

type JceReader struct {
	buf []byte
	Pos int
}

func NewJceReader(buf []byte) *JceReader {
	return &JceReader{buf: buf}
}

func (r *JceReader) readHead() (byte, int, bool) {
	if r.Pos >= len(r.buf) {
		return 0, 0, false
	}
	b := r.buf[r.Pos]
	r.Pos++
	typ := b & 0x0f
	tag := int((b & 0xf0) >> 4)
	if tag == 15 {
		if r.Pos >= len(r.buf) {
			return 0, 0, false
		}
		tag = int(r.buf[r.Pos])
		r.Pos++
	}
	return typ, tag, true
}

func (r *JceReader) readInt(typ byte) int64 {
	switch typ {
	case 12:
		return 0
	case 0:
		if r.Pos+1 > len(r.buf) {
			return 0
		}
		v := int64(int8(r.buf[r.Pos]))
		r.Pos++
		return v
	case 1:
		if r.Pos+2 > len(r.buf) {
			return 0
		}
		v := int64(int16(binary.BigEndian.Uint16(r.buf[r.Pos : r.Pos+2])))
		r.Pos += 2
		return v
	case 2:
		if r.Pos+4 > len(r.buf) {
			return 0
		}
		v := int64(int32(binary.BigEndian.Uint32(r.buf[r.Pos : r.Pos+4])))
		r.Pos += 4
		return v
	case 3:
		if r.Pos+8 > len(r.buf) {
			return 0
		}
		v := int64(binary.BigEndian.Uint64(r.buf[r.Pos : r.Pos+8]))
		r.Pos += 8
		return v
	default:
		return 0
	}
}

func (r *JceReader) readString(typ byte) string {
	switch typ {
	case 6:
		if r.Pos+1 > len(r.buf) {
			return ""
		}
		l := int(r.buf[r.Pos])
		r.Pos++
		if r.Pos+l > len(r.buf) {
			return ""
		}
		s := string(r.buf[r.Pos : r.Pos+l])
		r.Pos += l
		return s
	case 7:
		if r.Pos+4 > len(r.buf) {
			return ""
		}
		l := int(binary.BigEndian.Uint32(r.buf[r.Pos : r.Pos+4]))
		r.Pos += 4
		if l < 0 || r.Pos+l > len(r.buf) {
			return ""
		}
		s := string(r.buf[r.Pos : r.Pos+l])
		r.Pos += l
		return s
	default:
		return ""
	}
}

func (r *JceReader) readBytes(typ byte) []byte {
	if typ != 13 || r.Pos+1 > len(r.buf) {
		return nil
	}
	r.Pos++ // skip simple list element type byte
	hType, _, ok := r.readHead()
	if !ok {
		return nil
	}
	l := int(r.readInt(hType))
	if l < 0 || r.Pos+l > len(r.buf) {
		return nil
	}
	out := append([]byte(nil), r.buf[r.Pos:r.Pos+l]...)
	r.Pos += l
	return out
}

func (r *JceReader) skipField(typ byte) {
	switch typ {
	case 0:
		r.Pos++
	case 1:
		r.Pos += 2
	case 2, 4:
		r.Pos += 4
	case 3, 5:
		r.Pos += 8
	case 6:
		if r.Pos < len(r.buf) {
			l := int(r.buf[r.Pos])
			r.Pos += 1 + l
		}
	case 7:
		if r.Pos+4 <= len(r.buf) {
			l := int(binary.BigEndian.Uint32(r.buf[r.Pos : r.Pos+4]))
			r.Pos += 4 + l
		}
	case 8:
		if hType, _, ok := r.readHead(); ok {
			l := int(r.readInt(hType))
			for i := 0; i < l*2; i++ {
				if ft, _, ok := r.readHead(); ok {
					r.skipField(ft)
				}
			}
		}
	case 9:
		if hType, _, ok := r.readHead(); ok {
			l := int(r.readInt(hType))
			for i := 0; i < l; i++ {
				if ft, _, ok := r.readHead(); ok {
					r.skipField(ft)
				}
			}
		}
	case 10:
		for r.Pos < len(r.buf) {
			ft, _, ok := r.readHead()
			if !ok || ft == 11 {
				break
			}
			r.skipField(ft)
		}
	case 11, 12:
	case 13:
		r.Pos++
		if hType, _, ok := r.readHead(); ok {
			l := int(r.readInt(hType))
			r.Pos += l
		}
	}
}

func (r *JceReader) ReadAllTags() map[int]any {
	m := make(map[int]any)
	for r.Pos < len(r.buf) {
		typ, tag, ok := r.readHead()
		if !ok || typ == 11 {
			break
		}
		switch typ {
		case 0, 1, 2, 3, 12:
			m[tag] = r.readInt(typ)
		case 6, 7:
			m[tag] = r.readString(typ)
		case 13:
			m[tag] = r.readBytes(typ)
		case 10:
			sub := NewJceReader(r.buf[r.Pos:])
			m[tag] = sub.ReadAllTags()
			r.Pos += sub.Pos
		default:
			r.skipField(typ)
		}
	}
	return m
}
