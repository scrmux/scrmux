#include <dlfcn.h>
#include <errno.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <unistd.h>

#define SAMPLE_RATE 48000
#define CHANNELS    2
#define FRAME_SAMPS 960
#define FRAME_BYTES (FRAME_SAMPS * CHANNELS * 2)
#define OPUS_APP_LOWDELAY  2051
#define OPUS_SET_BITRATE   4002

typedef struct OpusEncoder OpusEncoder;
typedef OpusEncoder *(*fn_create)(int32_t, int, int, int *);
typedef int (*fn_ctl)(OpusEncoder *, int, ...);
typedef int32_t (*fn_encode)(OpusEncoder *, const int16_t *, int, unsigned char *, int32_t);
typedef void (*fn_destroy)(OpusEncoder *);

static int read_full(int fd, uint8_t *buf, size_t n) {
    size_t got = 0;
    while (got < n) {
        ssize_t r = read(fd, buf + got, n - got);
        if (r == 0) return 0;
        if (r < 0) {
            if (errno == EINTR) continue;
            return -1;
        }
        got += (size_t)r;
    }
    return 1;
}

static int write_full(int fd, const uint8_t *buf, size_t n) {
    size_t sent = 0;
    while (sent < n) {
        ssize_t w = write(fd, buf + sent, n - sent);
        if (w < 0) {
            if (errno == EINTR) continue;
            return -1;
        }
        sent += (size_t)w;
    }
    return 0;
}

int main(void) {
    void *lib = dlopen("libopus.so.0", RTLD_NOW);
    if (!lib) lib = dlopen("libopus.so", RTLD_NOW);
    if (!lib) {
        fprintf(stderr, "dlopen libopus failed: %s\n", dlerror());
        return 1;
    }

    fn_create  create_fn  = (fn_create)dlsym(lib, "opus_encoder_create");
    fn_ctl     ctl_fn     = (fn_ctl)dlsym(lib, "opus_encoder_ctl");
    fn_encode  encode_fn  = (fn_encode)dlsym(lib, "opus_encode");
    fn_destroy destroy_fn = (fn_destroy)dlsym(lib, "opus_encoder_destroy");
    if (!create_fn || !ctl_fn || !encode_fn || !destroy_fn) {
        fprintf(stderr, "dlsym libopus symbols failed\n");
        return 1;
    }

    int err = 0;
    OpusEncoder *enc = create_fn(SAMPLE_RATE, CHANNELS, OPUS_APP_LOWDELAY, &err);
    if (!enc || err != 0) {
        fprintf(stderr, "opus_encoder_create failed: %d\n", err);
        return 1;
    }
    ctl_fn(enc, OPUS_SET_BITRATE, (int32_t)128000);

    int16_t pcm[FRAME_SAMPS * CHANNELS];
    uint8_t out[2 + 4000];
    for (;;) {
        int rc = read_full(STDIN_FILENO, (uint8_t *)pcm, FRAME_BYTES);
        if (rc <= 0) break;
        int32_t n = encode_fn(enc, pcm, FRAME_SAMPS, out + 2, 4000);
        if (n <= 0) {
            fprintf(stderr, "opus_encode failed: %d\n", n);
            break;
        }
        out[0] = (uint8_t)((n >> 8) & 0xFF);
        out[1] = (uint8_t)(n & 0xFF);
        if (write_full(STDOUT_FILENO, out, (size_t)n + 2) < 0) break;
    }

    destroy_fn(enc);
    dlclose(lib);
    return 0;
}