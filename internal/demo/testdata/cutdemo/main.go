// Command cutdemo cuts a few rounds out of a CS2 .dem to make a small test fixture.
//
//	go run ./internal/demo/testdata/cutdemo -from 11521 -to 18000 in.dem out.dem.gz
//
// The result is still a .dem that the parser reads from start to end: the part before the
// first tick, the first full snapshot (DEM_FullPacket) at or after -from, every packet
// from there to -to, and the closing command. The messages the parser has no use for
// (player inputs, voice, chat, sounds, decals), most of a demo's size, are dropped.
// Rounds that start after the snapshot come out as in the whole demo. The input may be
// cut short, as long as it reaches -to.
package main

import (
	"compress/gzip"
	"encoding/binary"
	"flag"
	"fmt"
	"log"
	"math"
	"os"

	"github.com/golang/snappy"
	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/msg"
	"google.golang.org/protobuf/proto"
)

const headerSize = 16 // "PBDEMS2\0" and two offsets

// kept lists the messages inside packets that stay.
var kept = map[uint32]bool{
	uint32(msg.NET_Messages_net_Tick):                         true,
	uint32(msg.NET_Messages_net_SetConVar):                    true,
	uint32(msg.SVC_Messages_svc_ServerInfo):                   true,
	uint32(msg.SVC_Messages_svc_ClassInfo):                    true,
	uint32(msg.SVC_Messages_svc_CreateStringTable):            true,
	uint32(msg.SVC_Messages_svc_UpdateStringTable):            true,
	uint32(msg.SVC_Messages_svc_ClearAllStringTables):         true,
	uint32(msg.SVC_Messages_svc_PacketEntities):               true,
	uint32(msg.EBaseGameEvents_GE_Source1LegacyGameEventList): true,
	uint32(msg.EBaseGameEvents_GE_Source1LegacyGameEvent):     true,
}

func main() {
	from := flag.Int("from", 0, "first tick; the cut starts at the next full snapshot")
	to := flag.Int("to", math.MaxInt32, "last tick")
	flag.Parse()
	if flag.NArg() != 2 {
		log.Fatal("usage: cutdemo [-from tick] [-to tick] in.dem out.dem.gz")
	}
	in, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	out, err := cut(in, *from, *to)
	if err != nil {
		log.Fatal(err)
	}
	f, err := os.Create(flag.Arg(1))
	if err != nil {
		log.Fatal(err)
	}
	gz, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	if _, err := gz.Write(out); err != nil {
		log.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}

func cut(in []byte, from, to int) ([]byte, error) {
	if len(in) < headerSize || string(in[:7]) != "PBDEMS2" {
		return nil, fmt.Errorf("not a CS2 demo")
	}
	out := append([]byte("PBDEMS2\x00"), make([]byte, headerSize-8)...)
	pos := headerSize
	uvarint := func() uint64 {
		v, n := binary.Uvarint(in[pos:])
		pos += max(n, 1)
		return v
	}
	started, last := false, 0
	for pos < len(in) {
		cmd := msg.EDemoCommands(uvarint())
		tick := int(int32(uvarint())) // -1 before the first tick
		if cmd == msg.EDemoCommands_DEM_Stop {
			break
		}
		size := int(uvarint())
		if pos+size > len(in) {
			break
		}
		data := in[pos : pos+size]
		pos += size
		if tick > to {
			break
		}
		compressed := cmd&msg.EDemoCommands_DEM_IsCompressed != 0
		cmd &^= msg.EDemoCommands_DEM_IsCompressed
		if tick >= 0 && !started {
			if cmd != msg.EDemoCommands_DEM_FullPacket || tick < from {
				continue
			}
			started = true
		}
		if compressed {
			var err error
			if data, err = snappy.Decode(nil, data); err != nil {
				return nil, fmt.Errorf("tick %d: %w", tick, err)
			}
		}
		data, err := strip(cmd, data)
		if err != nil {
			return nil, fmt.Errorf("tick %d: %w", tick, err)
		}
		out = binary.AppendUvarint(out, uint64(cmd))
		out = binary.AppendUvarint(out, uint64(uint32(int32(tick))))
		out = binary.AppendUvarint(out, uint64(len(data)))
		out = append(out, data...)
		last = max(last, tick)
	}
	if !started {
		return nil, fmt.Errorf("no full snapshot between ticks %d and %d", from, to)
	}
	out = binary.AppendUvarint(out, uint64(msg.EDemoCommands_DEM_Stop))
	out = binary.AppendUvarint(out, uint64(last))
	return binary.AppendUvarint(out, 0), nil
}

// strip drops the messages that are not kept from a command that carries a packet.
func strip(cmd msg.EDemoCommands, data []byte) ([]byte, error) {
	switch cmd {
	case msg.EDemoCommands_DEM_Packet, msg.EDemoCommands_DEM_SignonPacket:
		p := &msg.CDemoPacket{}
		if err := proto.Unmarshal(data, p); err != nil {
			return nil, err
		}
		if err := stripPacket(p); err != nil {
			return nil, err
		}
		return proto.Marshal(p)
	case msg.EDemoCommands_DEM_FullPacket:
		p := &msg.CDemoFullPacket{}
		if err := proto.Unmarshal(data, p); err != nil {
			return nil, err
		}
		if p.Packet != nil {
			if err := stripPacket(p.Packet); err != nil {
				return nil, err
			}
		}
		return proto.Marshal(p)
	}
	return data, nil
}

func stripPacket(p *msg.CDemoPacket) error {
	r, w := bitReader{b: p.GetData()}, bitWriter{}
	for len(r.b)*8-r.pos > 7 {
		typ := r.ubitvar()
		body := r.bytes(int(r.uvarint()))
		if !kept[typ] {
			continue
		}
		if typ == uint32(msg.SVC_Messages_svc_PacketEntities) {
			e := &msg.CSVCMsg_PacketEntities{}
			if err := proto.Unmarshal(body, e); err != nil {
				return err
			}
			e.SerializedEntities = nil // a second copy, for the game client
			var err error
			if body, err = proto.Marshal(e); err != nil {
				return err
			}
		}
		w.ubitvar(typ)
		w.uvarint(uint32(len(body)))
		for _, c := range body {
			w.bits(uint32(c), 8)
		}
	}
	p.Data = w.b
	return nil
}

// Messages are packed without byte alignment, lowest bit first.

type bitReader struct {
	b   []byte
	pos int
}

func (r *bitReader) bits(n int) uint32 {
	var v uint32
	for i := range n {
		v |= uint32(r.b[r.pos>>3]>>(r.pos&7)&1) << i
		r.pos++
	}
	return v
}

func (r *bitReader) bytes(n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(r.bits(8))
	}
	return out
}

func (r *bitReader) uvarint() uint32 {
	var v uint32
	for s := 0; ; s += 7 {
		c := r.bits(8)
		v |= c & 0x7f << s
		if c < 0x80 {
			return v
		}
	}
}

// ubitvar is 4 bits of value and 2 that say how many more follow: 0, 4, 8 or 28.
func (r *bitReader) ubitvar() uint32 {
	v := r.bits(6)
	return v&15 | r.bits([]int{0, 4, 8, 28}[v>>4])<<4
}

type bitWriter struct {
	b   []byte
	pos int
}

func (w *bitWriter) bits(v uint32, n int) {
	for i := range n {
		if w.pos&7 == 0 {
			w.b = append(w.b, 0)
		}
		w.b[w.pos>>3] |= byte(v>>i&1) << (w.pos & 7)
		w.pos++
	}
}

func (w *bitWriter) uvarint(v uint32) {
	for ; v >= 0x80; v >>= 7 {
		w.bits(v&0x7f|0x80, 8)
	}
	w.bits(v, 8)
}

func (w *bitWriter) ubitvar(v uint32) {
	switch {
	case v < 1<<4:
		w.bits(v, 6)
	case v < 1<<8:
		w.bits(v&15|1<<4, 6)
		w.bits(v>>4, 4)
	case v < 1<<12:
		w.bits(v&15|2<<4, 6)
		w.bits(v>>4, 8)
	default:
		w.bits(v&15|3<<4, 6)
		w.bits(v>>4, 28)
	}
}
