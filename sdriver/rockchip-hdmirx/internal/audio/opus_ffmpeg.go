// internal/audio/opus_ffmpeg.go
package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"os/exec"
	"sync"
	"time"
)

const (
	maxOggPacketSize = 128 * 1024
)

// FindFFmpeg 从系统 PATH 查找 ffmpeg 可执行文件。
func FindFFmpeg() (string, error) {
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", fmt.Errorf("ffmpeg not found in PATH: %w", err)
	}
	return path, nil
}

type oggPacketReader struct {
	reader  io.Reader
	pending []byte
	packets [][]byte
}

func (r *oggPacketReader) next() ([]byte, error) {
	for len(r.packets) == 0 {
		var header [27]byte
		if _, err := io.ReadFull(r.reader, header[:]); err != nil {
			if err == io.EOF && len(r.pending) != 0 {
				err = io.ErrUnexpectedEOF
			}
			return nil, err
		}
		if string(header[:4]) != "OggS" || header[4] != 0 || (header[5]&1 != 0) != (len(r.pending) != 0) {
			return nil, fmt.Errorf("invalid Ogg page header")
		}
		segments := make([]byte, int(header[26]))
		if _, err := io.ReadFull(r.reader, segments); err != nil {
			return nil, fmt.Errorf("read Ogg lacing: %w", err)
		}
		for _, size := range segments {
			if len(r.pending)+int(size) > maxOggPacketSize {
				return nil, fmt.Errorf("Ogg packet exceeds %d bytes", maxOggPacketSize)
			}
			start := len(r.pending)
			r.pending = append(r.pending, make([]byte, int(size))...)
			if _, err := io.ReadFull(r.reader, r.pending[start:]); err != nil {
				return nil, fmt.Errorf("read Ogg packet: %w", err)
			}
			if size < 255 {
				r.packets = append(r.packets, r.pending)
				r.pending = nil
			}
		}
	}
	packet := r.packets[0]
	r.packets = r.packets[1:]
	return packet, nil
}

// opusTranscoder 通过 ffmpeg 将原始音频流（SBC 或 48kHz S16LE PCM）实时转码为 20ms 裸 Opus 包。
type opusTranscoder struct {
	tag    string
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

func startSBCToOpus(parent context.Context, ffmpegPath string, streamStart time.Time, onPacket func(pkt []byte, pts uint64)) (*opusTranscoder, error) {
	inArgs := []string{
		"-probesize", "4096", "-analyzeduration", "0",
		"-f", "sbc", "-i", "pipe:0",
	}
	return startOpusTranscoder(parent, "bt-audio", ffmpegPath, inArgs, streamStart, onPacket)
}

func startPCMToOpus(parent context.Context, ffmpegPath string, streamStart time.Time, onPacket func(pkt []byte, pts uint64)) (*opusTranscoder, error) {
	path, err := releaseNativeOpusEncoder()
	if err == nil {
		return startNativePCMToOpus(parent, path, streamStart, onPacket)
	}
	inArgs := []string{
		"-probesize", "32", "-analyzeduration", "0",
		"-f", "s16le", "-ar", "48000", "-ac", "2", "-i", "pipe:0",
	}
	return startOpusTranscoder(parent, "usb-audio", ffmpegPath, inArgs, streamStart, onPacket)
}

func startNativePCMToOpus(parent context.Context, binPath string, streamStart time.Time, onPacket func(pkt []byte, pts uint64)) (*opusTranscoder, error) {
	ctx, cancel := context.WithCancel(parent)
	cmd := exec.CommandContext(ctx, binPath)
	cmd.Stderr = log.Writer()

	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("create rk-opus-enc stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		cancel()
		return nil, fmt.Errorf("create rk-opus-enc stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		cancel()
		return nil, fmt.Errorf("start rk-opus-enc: %w", err)
	}

	t := &opusTranscoder{
		tag:    "usb-audio",
		cmd:    cmd,
		stdin:  stdin,
		stdout: stdout,
		cancel: cancel,
		done:   make(chan struct{}),
	}
	go t.readFramedOpusLoop(ctx, streamStart, onPacket)
	return t, nil
}

func (t *opusTranscoder) readFramedOpusLoop(ctx context.Context, streamStart time.Time, onPacket func(pkt []byte, pts uint64)) {
	defer close(t.done)
	defer func() {
		_ = t.stdout.Close()
		_ = t.stdin.Close()
		_ = t.cmd.Wait()
	}()

	var (
		hdr      [2]byte
		basePTS  uint64
		frameIdx uint64
		hasBase  bool
	)
	for {
		if _, err := io.ReadFull(t.stdout, hdr[:]); err != nil {
			if ctx.Err() == nil && err != io.EOF && err != io.ErrUnexpectedEOF {
				log.Printf("[%s] native Opus read ended: %v", t.tag, err)
			}
			return
		}
		n := int(binary.BigEndian.Uint16(hdr[:]))
		if n <= 0 || n > 4000 {
			log.Printf("[%s] invalid native Opus packet size %d", t.tag, n)
			return
		}
		pkt := make([]byte, n)
		if _, err := io.ReadFull(t.stdout, pkt); err != nil {
			if ctx.Err() == nil && err != io.EOF && err != io.ErrUnexpectedEOF {
				log.Printf("[%s] native Opus payload read ended: %v", t.tag, err)
			}
			return
		}
		if !hasBase {
			basePTS = uint64(time.Since(streamStart).Microseconds())
			hasBase = true
		}
		pts := basePTS + frameIdx*20000
		frameIdx++
		if onPacket != nil {
			onPacket(pkt, pts)
		}
	}
}

func startOpusTranscoder(parent context.Context, tag, ffmpegPath string, inputArgs []string, streamStart time.Time, onPacket func(pkt []byte, pts uint64)) (*opusTranscoder, error) {
	ctx, cancel := context.WithCancel(parent)
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-fflags", "nobuffer", "-flags", "low_delay",
	}
	args = append(args, inputArgs...)
	args = append(args,
		"-vn", "-ac", "2", "-ar", "48000",
		"-c:a", "libopus", "-application", "lowdelay",
		"-frame_duration", "20", "-b:a", "128k",
		"-avioflags", "direct", "-max_delay", "0",
		"-flush_packets", "1", "-page_duration", "1",
		"-f", "ogg", "pipe:1",
	)

	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	cmd.Stderr = log.Writer()

	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("create ffmpeg stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		cancel()
		return nil, fmt.Errorf("create ffmpeg stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		cancel()
		return nil, fmt.Errorf("start ffmpeg %s transcoder: %w", tag, err)
	}

	t := &opusTranscoder{
		tag:    tag,
		cmd:    cmd,
		stdin:  stdin,
		stdout: stdout,
		cancel: cancel,
		done:   make(chan struct{}),
	}

	go t.readLoop(ctx, streamStart, onPacket)
	return t, nil
}

// WriteSBC 保留给 bt_a2dp_linux.go 调用。
func (t *opusTranscoder) WriteSBC(raw []byte) error {
	return t.Write(raw)
}

func (t *opusTranscoder) Write(raw []byte) error {
	if len(raw) == 0 {
		return nil
	}
	_, err := t.stdin.Write(raw)
	return err
}

func (t *opusTranscoder) Close() {
	t.once.Do(func() {
		_ = t.stdin.Close()
		t.cancel()
		select {
		case <-t.done:
		case <-time.After(1500 * time.Millisecond):
			if t.cmd.Process != nil {
				_ = t.cmd.Process.Kill()
			}
			<-t.done
		}
	})
}

func (t *opusTranscoder) readLoop(ctx context.Context, streamStart time.Time, onPacket func(pkt []byte, pts uint64)) {
	defer close(t.done)
	defer func() {
		_ = t.stdout.Close()
		_ = t.stdin.Close()
		_ = t.cmd.Wait()
	}()

	var (
		basePTS  uint64
		frameIdx uint64
		hasBase  bool
	)

	reader := &oggPacketReader{reader: t.stdout}
	for i := 0; ; i++ {
		pkt, err := reader.next()
		if err != nil {
			if ctx.Err() == nil && err != io.EOF && err != io.ErrUnexpectedEOF {
				log.Printf("[%s] Opus Ogg read ended: %v", t.tag, err)
			}
			return
		}
		if i == 0 {
			if len(pkt) < 19 || string(pkt[:8]) != "OpusHead" || pkt[9] != 2 || pkt[18] != 0 {
				log.Printf("[%s] invalid OpusHead header", t.tag)
				return
			}
			continue
		}
		if i == 1 {
			if !bytes.HasPrefix(pkt, []byte("OpusTags")) {
				log.Printf("[%s] invalid OpusTags header", t.tag)
				return
			}
			continue
		}
		if len(pkt) == 0 {
			continue
		}

		if !hasBase {
			basePTS = uint64(time.Since(streamStart).Microseconds())
			hasBase = true
		}
		pts := basePTS + frameIdx*20000
		frameIdx++

		if onPacket != nil {
			onPacket(pkt, pts)
		}
	}
}
