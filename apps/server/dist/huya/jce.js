/**
 * Lightweight Tars/JCE binary protocol writer & reader for Huya live danmu.
 */
export class JceWriter {
    bufs = [];
    writeHead(type, tag) {
        if (tag < 15) {
            this.bufs.push(Buffer.from([(tag << 4) | type]));
        }
        else {
            this.bufs.push(Buffer.from([(15 << 4) | type, tag]));
        }
    }
    writeInt32(val, tag) {
        if (val === 0) {
            this.writeHead(12, tag);
            return;
        }
        if (val >= -128 && val <= 127) {
            this.writeHead(0, tag);
            const b = Buffer.allocUnsafe(1);
            b.writeInt8(val, 0);
            this.bufs.push(b);
        }
        else if (val >= -32768 && val <= 32767) {
            this.writeHead(1, tag);
            const b = Buffer.allocUnsafe(2);
            b.writeInt16BE(val, 0);
            this.bufs.push(b);
        }
        else {
            this.writeHead(2, tag);
            const b = Buffer.allocUnsafe(4);
            b.writeInt32BE(val, 0);
            this.bufs.push(b);
        }
    }
    writeString(str, tag) {
        const sb = Buffer.from(str, 'utf8');
        if (sb.length <= 255) {
            this.writeHead(6, tag);
            this.bufs.push(Buffer.from([sb.length]), sb);
        }
        else {
            this.writeHead(7, tag);
            const lb = Buffer.allocUnsafe(4);
            lb.writeUInt32BE(sb.length, 0);
            this.bufs.push(lb, sb);
        }
    }
    writeBytes(bytes, tag) {
        this.writeHead(13, tag);
        this.writeHead(0, 0);
        this.writeInt32(bytes.length, 0);
        this.bufs.push(bytes);
    }
    writeStringList(arr, tag) {
        this.writeHead(9, tag);
        this.writeInt32(arr.length, 0);
        for (const s of arr) {
            this.writeString(s, 0);
        }
    }
    toBuffer() {
        return Buffer.concat(this.bufs);
    }
}
export class JceReader {
    buf;
    pos = 0;
    constructor(buf) {
        this.buf = buf;
    }
    readHead() {
        if (this.pos >= this.buf.length)
            return null;
        const b = this.buf[this.pos++];
        const type = b & 0x0f;
        let tag = (b & 0xf0) >> 4;
        if (tag === 15) {
            if (this.pos >= this.buf.length)
                return null;
            tag = this.buf[this.pos++];
        }
        return { type, tag };
    }
    readInt(type) {
        if (type === 12)
            return 0;
        if (type === 0) {
            const v = this.buf.readInt8(this.pos);
            this.pos += 1;
            return v;
        }
        if (type === 1) {
            const v = this.buf.readInt16BE(this.pos);
            this.pos += 2;
            return v;
        }
        if (type === 2) {
            const v = this.buf.readInt32BE(this.pos);
            this.pos += 4;
            return v;
        }
        if (type === 3) {
            const v = Number(this.buf.readBigInt64BE(this.pos));
            this.pos += 8;
            return v;
        }
        return 0;
    }
    readString(type) {
        if (type === 6) {
            const len = this.buf[this.pos++];
            const s = this.buf.subarray(this.pos, this.pos + len).toString('utf8');
            this.pos += len;
            return s;
        }
        if (type === 7) {
            const len = this.buf.readUInt32BE(this.pos);
            this.pos += 4;
            const s = this.buf.subarray(this.pos, this.pos + len).toString('utf8');
            this.pos += len;
            return s;
        }
        return '';
    }
    readBytes(type) {
        if (type !== 13)
            return Buffer.alloc(0);
        this.pos += 1; // skip simple list element type byte
        const lenHead = this.readHead();
        const len = lenHead ? this.readInt(lenHead.type) : 0;
        const out = this.buf.subarray(this.pos, this.pos + len);
        this.pos += len;
        return out;
    }
    skipField(type) {
        switch (type) {
            case 0:
                this.pos += 1;
                break;
            case 1:
                this.pos += 2;
                break;
            case 2:
            case 4:
                this.pos += 4;
                break;
            case 3:
            case 5:
                this.pos += 8;
                break;
            case 6: {
                const len = this.buf[this.pos++];
                this.pos += len;
                break;
            }
            case 7: {
                const len = this.buf.readUInt32BE(this.pos);
                this.pos += 4 + len;
                break;
            }
            case 8: {
                const lenHead = this.readHead();
                const len = lenHead ? this.readInt(lenHead.type) : 0;
                for (let i = 0; i < len * 2; i++) {
                    const h = this.readHead();
                    if (h)
                        this.skipField(h.type);
                }
                break;
            }
            case 9: {
                const lenHead = this.readHead();
                const len = lenHead ? this.readInt(lenHead.type) : 0;
                for (let i = 0; i < len; i++) {
                    const h = this.readHead();
                    if (h)
                        this.skipField(h.type);
                }
                break;
            }
            case 10: {
                while (this.pos < this.buf.length) {
                    const h = this.readHead();
                    if (!h || h.type === 11)
                        break;
                    this.skipField(h.type);
                }
                break;
            }
            case 11:
            case 12:
                break;
            case 13: {
                this.pos += 1;
                const lenHead = this.readHead();
                const len = lenHead ? this.readInt(lenHead.type) : 0;
                this.pos += len;
                break;
            }
        }
    }
    readAllTags() {
        const map = {};
        while (this.pos < this.buf.length) {
            const h = this.readHead();
            if (!h || h.type === 11)
                break;
            if (h.type === 0 || h.type === 1 || h.type === 2 || h.type === 3 || h.type === 12) {
                map[h.tag] = this.readInt(h.type);
            }
            else if (h.type === 6 || h.type === 7) {
                map[h.tag] = this.readString(h.type);
            }
            else if (h.type === 13) {
                map[h.tag] = this.readBytes(h.type);
            }
            else if (h.type === 10) {
                const sub = new JceReader(this.buf.subarray(this.pos));
                map[h.tag] = sub.readAllTags();
                this.pos += sub.pos;
            }
            else {
                this.skipField(h.type);
            }
        }
        return map;
    }
}
