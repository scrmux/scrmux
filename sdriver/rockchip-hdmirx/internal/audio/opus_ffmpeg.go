// internal/audio/opus_ffmpeg.go
package audio

import (
	"bytes"
	"context"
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

// sbcToOpusTranscoder 将裸 SBC 帧流通过 ffmpeg 实时转码为 48kHz/2ch/20ms 裸 Opus 包。
type sbcToOpusTranscoder struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

func startSBCToOpus(parent context.Context, ffmpegPath string, streamStart time.Time, onPacket func(pkt []byte, pts uint64)) (*sbcToOpusTranscoder, error) {
	ctx, cancel := context.WithCancel(parent)
	cmd := exec.CommandContext(ctx, ffmpegPath,
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-fflags", "nobuffer",
		"-probesize", "4096", "-analyzeduration", "0",
		"-f", "sbc", "-i", "pipe:0",
		"-vn", "-ac", "2", "-ar", "48000",
		"-c:a", "libopus", "-application", "lowdelay",
		"-frame_duration", "20", "-b:a", "128k",
		"-flush_packets", "1", "-page_duration", "20000",
		"-f", "ogg", "pipe:1",
	)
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
		return nil, fmt.Errorf("start ffmpeg SBC->Opus transcoder: %w", err)
	}

	t := &sbcToOpusTranscoder{
		cmd:    cmd,
		stdin:  stdin,
		stdout: stdout,
		cancel: cancel,
		done:   make(chan struct{}),
	}

	go t.readLoop(ctx, streamStart, onPacket)
	return t, nil
}

func (t *sbcToOpusTranscoder) WriteSBC(rawSBC []byte) error {
	if len(rawSBC) == 0 {
		return nil
	}
	_, err := t.stdin.Write(rawSBC)
	return err
}

func (t *sbcToOpusTranscoder) Close() {
	t.once.Do(func() {
		_ = t.stdin.Close()
		t.cancel()
		<-t.done
	})
}

func (t *sbcToOpusTranscoder) readLoop(ctx context.Context, streamStart time.Time, onPacket func(pkt []byte, pts uint64)) {
	defer close(t.done)
	defer func() {
		_ = t.stdout.Close()
		_ = t.stdin.Close()
		_ = t.cmd.Wait()
	}()

	reader := &oggPacketReader{reader: t.stdout}
	for i := 0; ; i++ {
		pkt, err := reader.next()
		if err != nil {
			if ctx.Err() == nil && err != io.EOF && err != io.ErrUnexpectedEOF {
				log.Printf("[bt-audio] Opus Ogg read ended: %v", err)
			}
			return
		}
		if i == 0 {
			if len(pkt) < 19 || string(pkt[:8]) != "OpusHead" || pkt[9] != 2 || pkt[18] != 0 {
				log.Printf("[bt-audio] invalid OpusHead header")
				return
			}
			continue
		}
		if i == 1 {
			if !bytes.HasPrefix(pkt, []byte("OpusTags")) {
				log.Printf("[bt-audio] invalid OpusTags header")
				return
			}
			continue
		}
		if len(pkt) == 0 {
			continue
		}

		// 与 video.Pipeline 共享同一个 streamStart 基准（微秒级 PTS）。
		pts := uint64(time.Since(streamStart).Microseconds())
		if onPacket != nil {
			onPacket(pkt, pts)
		}
	}
}
