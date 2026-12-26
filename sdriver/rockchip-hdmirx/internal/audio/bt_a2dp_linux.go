// internal/audio/bt_a2dp_linux.go
package audio

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"scrmux/sdriver"
	"scrmux/sdriver/rockchip-hdmirx/internal/bt"
	"sync"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
)

const (
	a2dpSinkUUID             = "0000110b-0000-1000-8000-00805f9b34fb"
	a2dpCodecSBC        byte = 0x00
	a2dpEndpointPath         = dbus.ObjectPath("/org/scrmux/a2dp/sink/sbc")
	bluezMediaIface          = "org.bluez.Media1"
	bluezEndpointIface       = "org.bluez.MediaEndpoint1"
	bluezTransportIface      = "org.bluez.MediaTransport1"
	dbusPropsIface           = "org.freedesktop.DBus.Properties"
)

// 支持 48kHz / 44.1kHz + 全声道模式 + 全块长/子带/分配方式 + Bitpool 2..53
var sbcCapabilities = []byte{0x3F, 0xFF, 0x02, 0x35}

const endpointIntrospectXML = `
<node>
  <interface name="org.bluez.MediaEndpoint1">
    <method name="SetConfiguration">
      <arg name="transport" type="o" direction="in"/>
      <arg name="properties" type="a{sv}" direction="in"/>
    </method>
    <method name="SelectConfiguration">
      <arg name="capabilities" type="ay" direction="in"/>
      <arg name="configuration" type="ay" direction="out"/>
    </method>
    <method name="ClearConfiguration">
      <arg name="transport" type="o" direction="in"/>
    </method>
    <method name="Release"/>
  </interface>` + introspect.IntrospectDataString + `
</node>`

type BTA2DPConfig struct {
	HCIDevice   string
	Alias       string
	FFmpegPath  string
	StreamStart time.Time
	OnFrame     func(box sdriver.AVBox)
}

// BTA2DPSink 注册 BlueZ A2DP Sink 端点并将接收到的 SBC 音频流转为 Opus 帧输出。
type BTA2DPSink struct {
	cfg   BTA2DPConfig
	conn  *dbus.Conn
	agent *bt.AutoAgent
	sigCh chan *dbus.Signal

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	once   sync.Once

	mu            sync.Mutex
	transportPath dbus.ObjectPath
	streaming     bool
	streamCancel  context.CancelFunc
	streamDone    chan struct{}
}

func StartBTA2DP(parent context.Context, cfg BTA2DPConfig) (*BTA2DPSink, error) {
	if cfg.FFmpegPath == "" {
		p, err := FindFFmpeg()
		if err != nil {
			return nil, err
		}
		cfg.FFmpegPath = p
	}
	if cfg.HCIDevice == "" {
		cfg.HCIDevice = "hci0"
	}
	if cfg.Alias == "" {
		cfg.Alias = "Scrmux Audio"
	}
	if cfg.StreamStart.IsZero() {
		cfg.StreamStart = time.Now()
	}

	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("connect system D-Bus: %w", err)
	}

	if err := bt.ConfigureAudioAdapter(conn, cfg.HCIDevice, cfg.Alias); err != nil {
		_ = conn.Close()
		return nil, err
	}

	agent, err := bt.RegisterAutoAgent(conn)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}

	ctx, cancel := context.WithCancel(parent)
	s := &BTA2DPSink{
		cfg:    cfg,
		conn:   conn,
		agent:  agent,
		sigCh:  make(chan *dbus.Signal, 32),
		ctx:    ctx,
		cancel: cancel,
	}

	if err := s.registerEndpoint(); err != nil {
		agent.Close()
		_ = conn.Close()
		cancel()
		return nil, err
	}

	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface(dbusPropsIface),
		dbus.WithMatchMember("PropertiesChanged"),
		dbus.WithMatchArg(0, bluezTransportIface),
	); err != nil {
		s.Close()
		return nil, fmt.Errorf("subscribe MediaTransport1 signals: %w", err)
	}
	conn.Signal(s.sigCh)

	s.wg.Add(1)
	go s.signalLoop()

	log.Printf("[bt-audio] A2DP Sink ready on %s (alias=%q, ffmpeg=%s)",
		cfg.HCIDevice, cfg.Alias, cfg.FFmpegPath)
	return s, nil
}

func (s *BTA2DPSink) registerEndpoint() error {
	if err := s.conn.Export(s, a2dpEndpointPath, bluezEndpointIface); err != nil {
		return fmt.Errorf("export MediaEndpoint1: %w", err)
	}
	if err := s.conn.Export(introspect.Introspectable(endpointIntrospectXML), a2dpEndpointPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return fmt.Errorf("export MediaEndpoint1 introspect: %w", err)
	}

	props := map[string]dbus.Variant{
		"UUID":         dbus.MakeVariant(a2dpSinkUUID),
		"Codec":        dbus.MakeVariant(a2dpCodecSBC),
		"Capabilities": dbus.MakeVariant(sbcCapabilities),
	}
	adapter := s.conn.Object(bt.BlueZBusName, bt.AdapterPath(s.cfg.HCIDevice))
	if err := adapter.Call(bluezMediaIface+".RegisterEndpoint", 0, a2dpEndpointPath, props).Err; err != nil {
		return fmt.Errorf("RegisterEndpoint on %s: %w", s.cfg.HCIDevice, err)
	}
	return nil
}

func (s *BTA2DPSink) Close() error {
	s.once.Do(func() {
		s.cancel()
		s.stopActiveStreamTimeout(1500 * time.Millisecond)

		if s.conn != nil {
			s.conn.RemoveSignal(s.sigCh)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			adapter := s.conn.Object(bt.BlueZBusName, bt.AdapterPath(s.cfg.HCIDevice))
			_ = adapter.CallWithContext(ctx, bluezMediaIface+".UnregisterEndpoint", 0, a2dpEndpointPath).Err
			cancel()
			_ = s.conn.Export(nil, a2dpEndpointPath, bluezEndpointIface)
			_ = s.conn.Export(nil, a2dpEndpointPath, "org.freedesktop.DBus.Introspectable")
		}
		if s.agent != nil {
			s.agent.Close()
		}
		if s.conn != nil {
			_ = s.conn.Close()
		}

		done := make(chan struct{})
		go func() {
			s.wg.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(time.Second):
			log.Printf("[bt-audio] warning: signalLoop timeout on close")
		}
		log.Printf("[bt-audio] A2DP Sink stopped")
	})
	return nil
}

// ---------------- org.bluez.MediaEndpoint1 D-Bus Methods ----------------

func (s *BTA2DPSink) SelectConfiguration(caps []byte) ([]byte, *dbus.Error) {
	if len(caps) < 4 {
		return nil, dbus.MakeFailedError(fmt.Errorf("invalid SBC capabilities length %d", len(caps)))
	}
	cfg := selectSBCConfig(caps)
	log.Printf("[bt-audio] SelectConfiguration caps=%x -> selected=%x", caps[:4], cfg)
	return cfg, nil
}

func (s *BTA2DPSink) SetConfiguration(transport dbus.ObjectPath, props map[string]dbus.Variant) *dbus.Error {
	state := ""
	if v, ok := props["State"]; ok {
		state, _ = v.Value().(string)
	}
	log.Printf("[bt-audio] SetConfiguration transport=%s state=%q", transport, state)

	s.stopActiveStream()

	s.mu.Lock()
	s.transportPath = transport
	s.mu.Unlock()

	if state == "pending" {
		go s.tryStartStream(transport)
	}
	return nil
}

func (s *BTA2DPSink) ClearConfiguration(transport dbus.ObjectPath) *dbus.Error {
	log.Printf("[bt-audio] ClearConfiguration transport=%s", transport)
	s.mu.Lock()
	match := s.transportPath == transport
	if match {
		s.transportPath = ""
	}
	s.mu.Unlock()

	if match {
		s.stopActiveStream()
	}
	return nil
}

func (s *BTA2DPSink) Release() *dbus.Error {
	log.Printf("[bt-audio] MediaEndpoint1 released by BlueZ")
	s.stopActiveStream()
	return nil
}

// ---------------- Transport Lifecycle & Streaming ----------------

func (s *BTA2DPSink) signalLoop() {
	defer s.wg.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case sig, ok := <-s.sigCh:
			if !ok {
				return
			}
			s.handleTransportSignal(sig)
		}
	}
}

func (s *BTA2DPSink) handleTransportSignal(sig *dbus.Signal) {
	if len(sig.Body) < 2 {
		return
	}
	changed, ok := sig.Body[1].(map[string]dbus.Variant)
	if !ok {
		return
	}
	v, ok := changed["State"]
	if !ok {
		return
	}
	state, _ := v.Value().(string)

	s.mu.Lock()
	isOurs := s.transportPath == sig.Path
	s.mu.Unlock()
	if !isOurs {
		return
	}

	switch state {
	case "pending":
		go s.tryStartStream(sig.Path)
	case "idle":
		s.stopActiveStream()
	}
}

func (s *BTA2DPSink) tryStartStream(transport dbus.ObjectPath) {
	s.mu.Lock()
	if s.ctx.Err() != nil || s.transportPath != transport || s.streaming {
		s.mu.Unlock()
		return
	}
	streamCtx, streamCancel := context.WithCancel(s.ctx)
	done := make(chan struct{})
	s.streaming = true
	s.streamCancel = streamCancel
	s.streamDone = done
	s.mu.Unlock()

	defer func() {
		streamCancel()
		s.mu.Lock()
		if s.streamDone == done {
			s.streaming = false
			s.streamCancel = nil
			s.streamDone = nil
		}
		s.mu.Unlock()
		close(done)
	}()

	var (
		rawFD    dbus.UnixFD
		readMTU  uint16
		writeMTU uint16
	)
	obj := s.conn.Object(bt.BlueZBusName, transport)
	if err := obj.CallWithContext(streamCtx, bluezTransportIface+".Acquire", 0).Store(&rawFD, &readMTU, &writeMTU); err != nil {
		log.Printf("[bt-audio] Acquire(%s) failed: %v", transport, err)
		return
	}
	fd := int(rawFD)
	log.Printf("[bt-audio] streaming started on %s (fd=%d, readMTU=%d)", transport, fd, readMTU)

	// 尽量设为非阻塞以接入 Go netpoller（支持 Close 立即打断 Read）；失败则退回 SO_RCVTIMEO。
	if err := syscall.SetNonblock(fd, true); err != nil {
		tv := syscall.Timeval{Sec: 0, Usec: 200_000}
		_ = syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv)
	}
	sockFile := os.NewFile(uintptr(fd), "a2dp-sbc")
	defer func() {
		_ = sockFile.Close()
		_ = obj.CallWithContext(streamCtx, bluezTransportIface+".Release", 0).Err
		log.Printf("[bt-audio] streaming stopped on %s", transport)
	}()

	// 取消上下文时立即关闭 socket，解除 Read 阻塞。
	stopCloser := context.AfterFunc(streamCtx, func() {
		_ = sockFile.Close()
	})
	defer stopCloser()

	transcoder, err := startSBCToOpus(streamCtx, s.cfg.FFmpegPath, s.cfg.StreamStart, func(pkt []byte, pts uint64) {
		if s.cfg.OnFrame != nil {
			s.cfg.OnFrame(sdriver.AVBox{
				Data: pkt,
				PTS:  pts,
				Type: 1,
			})
		}
	})
	if err != nil {
		log.Printf("[bt-audio] start transcoder failed: %v", err)
		return
	}
	defer transcoder.Close()

	bufSize := int(readMTU)
	if bufSize < 1024 {
		bufSize = 1024
	}
	buf := make([]byte, bufSize)

	for {
		if streamCtx.Err() != nil {
			return
		}
		n, err := sockFile.Read(buf)
		if err != nil {
			if streamCtx.Err() != nil {
				return
			}
			if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR) {
				continue
			}
			if !errors.Is(err, io.EOF) && !errors.Is(err, os.ErrClosed) {
				log.Printf("[bt-audio] socket read ended: %v", err)
			}
			return
		}
		if n == 0 {
			continue
		}

		sbcPayload, ok := extractSBCPayload(buf[:n])
		if !ok {
			continue
		}
		if err := transcoder.WriteSBC(sbcPayload); err != nil {
			if streamCtx.Err() == nil {
				log.Printf("[bt-audio] write SBC to ffmpeg failed: %v", err)
			}
			return
		}
	}
}

func (s *BTA2DPSink) stopActiveStream() {
	s.stopActiveStreamTimeout(2 * time.Second)
}

func (s *BTA2DPSink) stopActiveStreamTimeout(timeout time.Duration) {
	s.mu.Lock()
	cancel := s.streamCancel
	done := s.streamDone
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(timeout):
			log.Printf("[bt-audio] warning: active stream did not stop within %v", timeout)
		}
	}
}

// extractSBCPayload 从 AVDTP RTP 数据包中剥离 RTP 头与 1 字节 SBC 负载头，返回裸 SBC 帧序列。
func extractSBCPayload(pkt []byte) ([]byte, bool) {
	if len(pkt) < 14 {
		return nil, false
	}
	// RTP Version 必须为 2
	if (pkt[0] >> 6) != 2 {
		return nil, false
	}

	csrcCount := int(pkt[0] & 0x0F)
	off := 12 + csrcCount*4
	if off >= len(pkt) {
		return nil, false
	}

	// 可选 RTP 扩展头
	if (pkt[0] & 0x10) != 0 {
		if off+4 > len(pkt) {
			return nil, false
		}
		extWords := int(binary.BigEndian.Uint16(pkt[off+2 : off+4]))
		off += 4 + extWords*4
		if off >= len(pkt) {
			return nil, false
		}
	}

	end := len(pkt)
	// 可选 RTP 填充字节
	if (pkt[0] & 0x20) != 0 {
		padLen := int(pkt[end-1])
		if padLen == 0 || off+padLen >= end {
			return nil, false
		}
		end -= padLen
	}

	// 1 字节 A2DP SBC Payload Header: bit7=Fragmented，分片包跳过
	sbcHdr := pkt[off]
	if (sbcHdr & 0x80) != 0 {
		return nil, false
	}
	off++
	if off >= end {
		return nil, false
	}

	payload := pkt[off:end]
	// SBC 帧同步字固定为 0x9C
	if payload[0] != 0x9C {
		return nil, false
	}
	return payload, true
}

// selectSBCConfig 按 A2DP 规范与对端能力求交集，优先选择 48kHz / Joint Stereo / 16 blocks / 8 subbands / Loudness。
func selectSBCConfig(peer []byte) []byte {
	b0 := peer[0] & sbcCapabilities[0]
	b1 := peer[1] & sbcCapabilities[1]

	freq := pickFirstBit(b0&0xF0, 0x10, 0x20, 0x40, 0x80) // 48k > 44.1k > 32k > 16k
	if freq == 0 {
		freq = 0x10
	}
	chMode := pickFirstBit(b0&0x0F, 0x01, 0x02, 0x04, 0x08) // JointStereo > Stereo > Dual > Mono
	if chMode == 0 {
		chMode = 0x01
	}

	blocks := pickFirstBit(b1&0xF0, 0x10, 0x20, 0x40, 0x80) // 16 > 12 > 8 > 4
	if blocks == 0 {
		blocks = 0x10
	}
	subbands := pickFirstBit(b1&0x0C, 0x04, 0x08) // 8 > 4
	if subbands == 0 {
		subbands = 0x04
	}
	alloc := pickFirstBit(b1&0x03, 0x01, 0x02) // Loudness > SNR
	if alloc == 0 {
		alloc = 0x01
	}

	minBP := peer[2]
	if minBP < sbcCapabilities[2] {
		minBP = sbcCapabilities[2]
	}
	maxBP := peer[3]
	if maxBP > sbcCapabilities[3] || maxBP == 0 {
		maxBP = sbcCapabilities[3]
	}
	if maxBP < minBP {
		maxBP = minBP
	}

	return []byte{freq | chMode, blocks | subbands | alloc, minBP, maxBP}
}

func pickFirstBit(mask byte, prefs ...byte) byte {
	for _, p := range prefs {
		if (mask & p) != 0 {
			return p
		}
	}
	return 0
}
