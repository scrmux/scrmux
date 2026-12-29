#ifndef __INTELLISENSE__
#define _GNU_SOURCE
#define MODULE_TAG "rk_hdmirx_enc"

#include <errno.h>
#include <fcntl.h>
#include <getopt.h>
#include <linux/videodev2.h>
#include <poll.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/uio.h>
#include <time.h>
#include <unistd.h>

#include "rk_mpi.h"
#include "rk_venc_cfg.h"

#define V4L2_BUF_COUNT 4
#define FRAME_FLAG_IDR 0x1u

static volatile sig_atomic_t g_stop = 0;
static volatile sig_atomic_t g_force_idr = 0;

static void on_stop_signal(int sig) {
    (void)sig;
    g_stop = 1;
}

static void on_idr_signal(int sig) {
    (void)sig;
    g_force_idr = 1;
}

static int xioctl(int fd, unsigned long req, void *arg) {
    int r;
    do {
        r = ioctl(fd, req, arg);
    } while (r == -1 && errno == EINTR && !g_stop);
    return r;
}

static uint64_t monotonic_us(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (uint64_t)ts.tv_sec * 1000000ULL + (uint64_t)ts.tv_nsec / 1000ULL;
}

static int write_frame_framed(int fd, const void *data, uint32_t len, uint32_t flags) {
    uint8_t hdr[8];
    hdr[0] = (uint8_t)(len & 0xff);
    hdr[1] = (uint8_t)((len >> 8) & 0xff);
    hdr[2] = (uint8_t)((len >> 16) & 0xff);
    hdr[3] = (uint8_t)((len >> 24) & 0xff);
    hdr[4] = (uint8_t)(flags & 0xff);
    hdr[5] = (uint8_t)((flags >> 8) & 0xff);
    hdr[6] = (uint8_t)((flags >> 16) & 0xff);
    hdr[7] = (uint8_t)((flags >> 24) & 0xff);

    struct iovec iov[2] = {
        {.iov_base = hdr, .iov_len = sizeof(hdr)},
        {.iov_base = (void *)data, .iov_len = len},
    };
    int idx = 0;

    while (idx < 2) {
        ssize_t n = writev(fd, &iov[idx], 2 - idx);
        if (n < 0) {
            if (errno == EINTR) {
                if (g_stop) return -1;
                continue;
            }
            return -1;
        }
        if (n == 0) {
            return -1;
        }
        size_t rem = (size_t)n;
        while (idx < 2 && rem >= iov[idx].iov_len) {
            rem -= iov[idx].iov_len;
            idx++;
        }
        if (idx < 2 && rem > 0) {
            iov[idx].iov_base = (uint8_t *)iov[idx].iov_base + rem;
            iov[idx].iov_len -= rem;
        }
    }
    return 0;
}

static int map_pixel_format(uint32_t pixfmt, int swap_rb, MppFrameFormat *out_fmt,
                            uint32_t height, uint32_t bytesperline, uint32_t sizeimage,
                            uint32_t *out_ver_stride) {
    uint32_t vs = height;
    switch (pixfmt) {
    case V4L2_PIX_FMT_NV12:
        *out_fmt = MPP_FMT_YUV420SP;
        if (bytesperline > 0 && sizeimage > 0) {
            vs = (uint32_t)(((uint64_t)sizeimage * 2ULL / 3ULL) / bytesperline);
        }
        break;
    case V4L2_PIX_FMT_NV16:
        *out_fmt = MPP_FMT_YUV422SP;
        if (bytesperline > 0 && sizeimage > 0) {
            vs = (sizeimage / 2U) / bytesperline;
        }
        break;
    case V4L2_PIX_FMT_NV24:
        *out_fmt = MPP_FMT_YUV444SP;
        if (bytesperline > 0 && sizeimage > 0) {
            vs = (sizeimage / 3U) / bytesperline;
        }
        break;
    case V4L2_PIX_FMT_BGR24:
        *out_fmt = swap_rb ? MPP_FMT_RGB888 : MPP_FMT_BGR888;
        if (bytesperline > 0 && sizeimage > 0) {
            vs = sizeimage / bytesperline;
        }
        break;
    case V4L2_PIX_FMT_RGB24:
        *out_fmt = swap_rb ? MPP_FMT_BGR888 : MPP_FMT_RGB888;
        if (bytesperline > 0 && sizeimage > 0) {
            vs = sizeimage / bytesperline;
        }
        break;
    default:
        return -1;
    }
    if (vs < height) vs = height;
    *out_ver_stride = vs;
    return 0;
}

static void cfg_set_opt(MppEncCfg cfg, const char *name, RK_S32 val) {
    MPP_RET ret = mpp_enc_cfg_set_s32(cfg, name, val);
    if (ret != MPP_OK) {
        fprintf(stderr, "[rk-hdmirx-enc] warning: cfg %s=%d ignored (ret=%d)\n", name, val, ret);
    }
}

static void cfg_set_opt_u32(MppEncCfg cfg, const char *name, RK_U32 val) {
    MPP_RET ret = mpp_enc_cfg_set_u32(cfg, name, val);
    if (ret != MPP_OK) {
        fprintf(stderr, "[rk-hdmirx-enc] warning: cfg %s=%u ignored (ret=%d)\n",
                name, (unsigned)val, ret);
    }
}

typedef struct {
    int dmabuf_fd;
    uint32_t length;
    MppBuffer mpp_buf;
} capture_buf_t;

int main(int argc, char **argv) {
    const char *device = "/dev/video0";
    const char *codec_str = "h265";
    int bps = 20000000;
    int fps = 60;
    int gop = 60;
    int rc_mode_vbr = 1;
    int swap_rb = 0;
    int bench_null = 0;
    int intra_refresh = 0;
    int refresh_mode = 0; // 0 = row (行刷新), 1 = col (列刷新)
    int refresh_num = 4;  // 每帧刷新的宏块/CTU 行数（或列数）

    enum {
        OPT_REFRESH_NUM = 1001,
        OPT_REFRESH_MODE = 1002,
    };

    static const struct option long_opts[] = {
        {"device",  required_argument, NULL, 'd'},
        {"codec",   required_argument, NULL, 'c'},
        {"bps",     required_argument, NULL, 'b'},
        {"fps",     required_argument, NULL, 'f'},
        {"gop",     required_argument, NULL, 'g'},
        {"cbr",     no_argument,       NULL, 'C'},
        {"swap-rb", no_argument,       NULL, 'S'},
        {"null",    no_argument,       NULL, 'N'},
        {"intra-refresh", no_argument,       NULL, 'R'},
        {"refresh-num",   required_argument, NULL, OPT_REFRESH_NUM},
        {"refresh-mode",  required_argument, NULL, OPT_REFRESH_MODE},
        {NULL, 0, NULL, 0}
    };

    int opt;
    while ((opt = getopt_long(argc, argv, "d:c:b:f:g:CSNR", long_opts, NULL)) != -1) {
        switch (opt) {
        case 'd': device = optarg; break;
        case 'c': codec_str = optarg; break;
        case 'b': bps = atoi(optarg); break;
        case 'f': fps = atoi(optarg); break;
        case 'g': gop = atoi(optarg); break;
        case 'C': rc_mode_vbr = 0; break;
        case 'S': swap_rb = 1; break;
        case 'N': bench_null = 1; break;
        case 'R': intra_refresh = 1; break;
        case OPT_REFRESH_NUM:
            refresh_num = atoi(optarg);
            break;
        case OPT_REFRESH_MODE:
            if (strcmp(optarg, "col") == 0 || strcmp(optarg, "1") == 0) {
                refresh_mode = 1;
            } else {
                refresh_mode = 0;
            }
            break;
        default:
            fprintf(stderr,
                    "Usage: %s [-d /dev/video0] [-c h264|h265] [-b bps] [-f fps] [-g gop] "
                    "[--cbr] [--swap-rb] [--null] [--intra-refresh] [--refresh-num N] [--refresh-mode row|col]\n",
                    argv[0]);
            return 2;
        }
    }

    if (refresh_num < 1) refresh_num = 1;
    if (bps < 500000) bps = 500000;

    uint64_t total_px = (uint64_t)(dv.bt.width + dv.bt.hfrontporch + dv.bt.hsync + dv.bt.hbackporch) *
                    (uint64_t)(dv.bt.height + dv.bt.vfrontporch + dv.bt.vsync + dv.bt.vbackporch);
    int detected_fps = (total_px > 0 && dv.bt.pixelclock > 0)
                    ? (int)((dv.bt.pixelclock + total_px / 2) / total_px)
                    : fps;
    if (fps < 1 || fps > 120) fps = detected_fps;
    if (gop < 1) gop = fps * 5;

    MppCodingType coding = MPP_VIDEO_CodingHEVC;
    if (strcmp(codec_str, "h264") == 0 || strcmp(codec_str, "avc") == 0) {
        coding = MPP_VIDEO_CodingAVC;
    } else if (strcmp(codec_str, "h265") != 0 && strcmp(codec_str, "hevc") != 0) {
        fprintf(stderr, "[rk-hdmirx-enc] unsupported codec: %s\n", codec_str);
        return 2;
    }

    signal(SIGPIPE, SIG_IGN);
    struct sigaction sa;
    memset(&sa, 0, sizeof(sa));
    sa.sa_handler = on_stop_signal;
    sigaction(SIGINT, &sa, NULL);
    sigaction(SIGTERM, &sa, NULL);

    memset(&sa, 0, sizeof(sa));
    sa.sa_handler = on_idr_signal;
    sigaction(SIGUSR1, &sa, NULL);

    int v4l2_fd = open(device, O_RDWR | O_NONBLOCK | O_CLOEXEC);
    if (v4l2_fd < 0) {
        fprintf(stderr, "[rk-hdmirx-enc] open %s failed: %s\n", device, strerror(errno));
        return 1;
    }

    struct v4l2_dv_timings dv;
    memset(&dv, 0, sizeof(dv));
    if (xioctl(v4l2_fd, VIDIOC_QUERY_DV_TIMINGS, &dv) < 0 ||
        dv.type != V4L2_DV_BT_656_1120 || dv.bt.width < 320 || dv.bt.height < 240) {
        fprintf(stderr, "[rk-hdmirx-enc] VIDIOC_QUERY_DV_TIMINGS failed or no lock: %s\n", strerror(errno));
        close(v4l2_fd);
        return 1;
    }

    struct v4l2_format fmt;
    memset(&fmt, 0, sizeof(fmt));
    fmt.type = V4L2_BUF_TYPE_VIDEO_CAPTURE_MPLANE;
    if (xioctl(v4l2_fd, VIDIOC_G_FMT, &fmt) < 0) {
        fprintf(stderr, "[rk-hdmirx-enc] VIDIOC_G_FMT failed: %s\n", strerror(errno));
        close(v4l2_fd);
        return 1;
    }

    // Force rk_hdmirx to sync capture resolution, stride, and buffer size to active DV timings.
    fmt.fmt.pix_mp.width = dv.bt.width;
    fmt.fmt.pix_mp.height = dv.bt.height;
    fmt.fmt.pix_mp.num_planes = 1;
    fmt.fmt.pix_mp.plane_fmt[0].bytesperline = 0;
    fmt.fmt.pix_mp.plane_fmt[0].sizeimage = 0;
    if (xioctl(v4l2_fd, VIDIOC_S_FMT, &fmt) < 0) {
        fprintf(stderr, "[rk-hdmirx-enc] VIDIOC_S_FMT (%ux%u) failed: %s\n",
                dv.bt.width, dv.bt.height, strerror(errno));
        close(v4l2_fd);
        return 1;
    }
    // Re-read final negotiated format from driver.
    memset(&fmt, 0, sizeof(fmt));
    fmt.type = V4L2_BUF_TYPE_VIDEO_CAPTURE_MPLANE;
    if (xioctl(v4l2_fd, VIDIOC_G_FMT, &fmt) < 0) {
        fprintf(stderr, "[rk-hdmirx-enc] VIDIOC_G_FMT after S_FMT failed: %s\n", strerror(errno));
        close(v4l2_fd);
        return 1;
    }

    uint32_t width = fmt.fmt.pix_mp.width;
    uint32_t height = fmt.fmt.pix_mp.height;
    if (width != dv.bt.width || height != dv.bt.height) {
        fprintf(stderr, "[rk-hdmirx-enc] format %ux%u mismatches active timings %ux%u, exiting for retry\n",
                width, height, dv.bt.width, dv.bt.height);
        close(v4l2_fd);
        return 1;
    }

    uint32_t pixfmt = fmt.fmt.pix_mp.pixelformat;
    uint32_t hor_stride = fmt.fmt.pix_mp.plane_fmt[0].bytesperline;
    uint32_t sizeimage = fmt.fmt.pix_mp.plane_fmt[0].sizeimage;
    uint32_t ver_stride = height;
    MppFrameFormat mpp_fmt = MPP_FMT_YUV420SP;

    if (map_pixel_format(pixfmt, swap_rb, &mpp_fmt, height, hor_stride, sizeimage, &ver_stride) < 0) {
        fprintf(stderr, "[rk-hdmirx-enc] unsupported V4L2 pixelformat: %c%c%c%c\n",
                pixfmt & 0xff, (pixfmt >> 8) & 0xff, (pixfmt >> 16) & 0xff, (pixfmt >> 24) & 0xff);
        close(v4l2_fd);
        return 1;
    }
    int is_rgb = (pixfmt == V4L2_PIX_FMT_BGR24 || pixfmt == V4L2_PIX_FMT_RGB24);
    int is_full_range = (fmt.fmt.pix_mp.quantization == V4L2_QUANTIZATION_FULL_RANGE) ||
                    (is_rgb && fmt.fmt.pix_mp.quantization == V4L2_QUANTIZATION_DEFAULT);

    fprintf(stderr, "[rk-hdmirx-enc] v4l2 %s: %ux%u fmt=%c%c%c%c stride=%ux%u size=%u range=%s -> %s bps=%d gop=%d gdr=%s(%s:%d)\n",
            device, width, height,
            pixfmt & 0xff, (pixfmt >> 8) & 0xff, (pixfmt >> 16) & 0xff, (pixfmt >> 24) & 0xff,
            hor_stride, ver_stride, sizeimage,
            is_full_range ? "full" : "limited",
            codec_str, bps, gop,
            intra_refresh ? "on" : "off",
            refresh_mode ? "col" : "row",
            refresh_num);

    struct v4l2_requestbuffers req;
    memset(&req, 0, sizeof(req));
    req.count = V4L2_BUF_COUNT;
    req.type = V4L2_BUF_TYPE_VIDEO_CAPTURE_MPLANE;
    req.memory = V4L2_MEMORY_MMAP;
    if (xioctl(v4l2_fd, VIDIOC_REQBUFS, &req) < 0 || req.count < 2) {
        fprintf(stderr, "[rk-hdmirx-enc] VIDIOC_REQBUFS failed: %s (count=%u)\n", strerror(errno), req.count);
        close(v4l2_fd);
        return 1;
    }
    uint32_t buf_count = req.count > V4L2_BUF_COUNT ? V4L2_BUF_COUNT : req.count;

    capture_buf_t bufs[V4L2_BUF_COUNT];
    for (uint32_t i = 0; i < V4L2_BUF_COUNT; i++) {
        bufs[i].dmabuf_fd = -1;
        bufs[i].length = 0;
        bufs[i].mpp_buf = NULL;
    }

    int exit_code = 1;
    int streaming = 0;
    MppCtx ctx = NULL;
    MppApi *mpi = NULL;
    MppEncCfg cfg = NULL;

    for (uint32_t i = 0; i < buf_count; i++) {
        struct v4l2_plane planes[VIDEO_MAX_PLANES];
        struct v4l2_buffer buf;
        memset(planes, 0, sizeof(planes));
        memset(&buf, 0, sizeof(buf));
        buf.type = V4L2_BUF_TYPE_VIDEO_CAPTURE_MPLANE;
        buf.memory = V4L2_MEMORY_MMAP;
        buf.index = i;
        buf.m.planes = planes;
        buf.length = 1;
        if (xioctl(v4l2_fd, VIDIOC_QUERYBUF, &buf) < 0) {
            fprintf(stderr, "[rk-hdmirx-enc] VIDIOC_QUERYBUF[%u] failed: %s\n", i, strerror(errno));
            goto cleanup;
        }
        bufs[i].length = planes[0].length;

        struct v4l2_exportbuffer exp;
        memset(&exp, 0, sizeof(exp));
        exp.type = V4L2_BUF_TYPE_VIDEO_CAPTURE_MPLANE;
        exp.index = i;
        exp.plane = 0;
        exp.flags = O_RDWR | O_CLOEXEC;
        if (xioctl(v4l2_fd, VIDIOC_EXPBUF, &exp) < 0) {
            fprintf(stderr, "[rk-hdmirx-enc] VIDIOC_EXPBUF[%u] failed: %s\n", i, strerror(errno));
            goto cleanup;
        }
        bufs[i].dmabuf_fd = exp.fd;

        MppBufferInfo info;
        memset(&info, 0, sizeof(info));
        info.type = MPP_BUFFER_TYPE_EXT_DMA;
        info.fd = exp.fd;
        info.size = bufs[i].length;
        info.index = (int)i;
        MPP_RET ret = mpp_buffer_import_with_tag(NULL, &info, &bufs[i].mpp_buf, MODULE_TAG, __func__);
        if (ret != MPP_OK || !bufs[i].mpp_buf) {
            fprintf(stderr, "[rk-hdmirx-enc] mpp_buffer_import[%u] failed: %d\n", i, ret);
            goto cleanup;
        }
    }

    if (mpp_create(&ctx, &mpi) != MPP_OK) {
        fprintf(stderr, "[rk-hdmirx-enc] mpp_create failed\n");
        goto cleanup;
    }

    RK_S64 poll_timeout = 500;
    mpi->control(ctx, MPP_SET_OUTPUT_TIMEOUT, &poll_timeout);

    if (mpp_init(ctx, MPP_CTX_ENC, coding) != MPP_OK) {
        fprintf(stderr, "[rk-hdmirx-enc] mpp_init failed\n");
        goto cleanup;
    }

    if (mpp_enc_cfg_init(&cfg) != MPP_OK || mpi->control(ctx, MPP_ENC_GET_CFG, cfg) != MPP_OK) {
        fprintf(stderr, "[rk-hdmirx-enc] mpp_enc_cfg_init/get failed\n");
        goto cleanup;
    }

    mpp_enc_cfg_set_s32(cfg, "prep:width", (RK_S32)width);
    mpp_enc_cfg_set_s32(cfg, "prep:height", (RK_S32)height);
    mpp_enc_cfg_set_s32(cfg, "prep:hor_stride", (RK_S32)hor_stride);
    mpp_enc_cfg_set_s32(cfg, "prep:ver_stride", (RK_S32)ver_stride);
    mpp_enc_cfg_set_s32(cfg, "prep:format", (RK_S32)mpp_fmt);

    cfg_set_opt(cfg, "prep:colorspace", MPP_FRAME_SPC_BT709);
    cfg_set_opt(cfg, "prep:colorprim", MPP_FRAME_PRI_BT709);
    cfg_set_opt(cfg, "prep:colortrc", MPP_FRAME_TRC_BT709);
    cfg_set_opt(cfg, "prep:range", is_full_range ? MPP_FRAME_RANGE_JPEG : MPP_FRAME_RANGE_MPEG);

    mpp_enc_cfg_set_s32(cfg, "rc:mode", rc_mode_vbr ? MPP_ENC_RC_MODE_VBR : MPP_ENC_RC_MODE_CBR);
    mpp_enc_cfg_set_s32(cfg, "rc:fps_in_flex", 0);
    mpp_enc_cfg_set_s32(cfg, "rc:fps_in_num", fps);
    mpp_enc_cfg_set_s32(cfg, "rc:fps_in_denorm", 1);
    mpp_enc_cfg_set_s32(cfg, "rc:fps_out_flex", 0);
    mpp_enc_cfg_set_s32(cfg, "rc:fps_out_num", fps);
    mpp_enc_cfg_set_s32(cfg, "rc:fps_out_denorm", 1);
    mpp_enc_cfg_set_s32(cfg, "rc:gop", gop);
    mpp_enc_cfg_set_s32(cfg, "rc:bps_target", bps);
    if (rc_mode_vbr) {
        mpp_enc_cfg_set_s32(cfg, "rc:bps_max", (RK_S32)((int64_t)bps * 3 / 2));
        mpp_enc_cfg_set_s32(cfg, "rc:bps_min", bps / 4);
    } else {
        mpp_enc_cfg_set_s32(cfg, "rc:bps_max", (RK_S32)((int64_t)bps * 17 / 16));
        mpp_enc_cfg_set_s32(cfg, "rc:bps_min", (RK_S32)((int64_t)bps * 15 / 16));
    }
    cfg_set_opt(cfg, "rc:qp_init", 24);
    cfg_set_opt(cfg, "rc:qp_min", 10);
    cfg_set_opt(cfg, "rc:qp_max", 36);
    cfg_set_opt(cfg, "rc:qp_min_i", 14);
    cfg_set_opt(cfg, "rc:qp_max_i", 32);

    if (intra_refresh) {
        cfg_set_opt_u32(cfg, "rc:refresh_en", 1);
        cfg_set_opt_u32(cfg, "rc:refresh_mode", (RK_U32)refresh_mode);
        cfg_set_opt_u32(cfg, "rc:refresh_num", (RK_U32)refresh_num);
    }

    mpp_enc_cfg_set_s32(cfg, "codec:type", (RK_S32)coding);
    if (coding == MPP_VIDEO_CodingAVC) {
        cfg_set_opt(cfg, "h264:profile", 100);
        cfg_set_opt(cfg, "h264:cabac_en", 1);
        cfg_set_opt(cfg, "h264:cabac_idc", 0);
        cfg_set_opt(cfg, "h264:trans8x8", 1);
    }

    if (mpi->control(ctx, MPP_ENC_SET_CFG, cfg) != MPP_OK) {
        fprintf(stderr, "[rk-hdmirx-enc] MPP_ENC_SET_CFG failed\n");
        goto cleanup;
    }

    MppEncHeaderMode hdr_mode = MPP_ENC_HEADER_MODE_EACH_IDR;
    mpi->control(ctx, MPP_ENC_SET_HEADER_MODE, &hdr_mode);

    for (uint32_t i = 0; i < buf_count; i++) {
        struct v4l2_plane planes[VIDEO_MAX_PLANES];
        struct v4l2_buffer buf;
        memset(planes, 0, sizeof(planes));
        memset(&buf, 0, sizeof(buf));
        buf.type = V4L2_BUF_TYPE_VIDEO_CAPTURE_MPLANE;
        buf.memory = V4L2_MEMORY_MMAP;
        buf.index = i;
        buf.m.planes = planes;
        buf.length = 1;
        if (xioctl(v4l2_fd, VIDIOC_QBUF, &buf) < 0) {
            fprintf(stderr, "[rk-hdmirx-enc] initial VIDIOC_QBUF[%u] failed: %s\n", i, strerror(errno));
            goto cleanup;
        }
    }

    enum v4l2_buf_type type = V4L2_BUF_TYPE_VIDEO_CAPTURE_MPLANE;
    if (xioctl(v4l2_fd, VIDIOC_STREAMON, &type) < 0) {
        fprintf(stderr, "[rk-hdmirx-enc] VIDIOC_STREAMON failed: %s\n", strerror(errno));
        goto cleanup;
    }
    streaming = 1;
    struct v4l2_event_subscription ev_sub;
    memset(&ev_sub, 0, sizeof(ev_sub));
    ev_sub.type = V4L2_EVENT_SOURCE_CHANGE;
    xioctl(v4l2_fd, VIDIOC_SUBSCRIBE_EVENT, &ev_sub);

    uint64_t t_start = monotonic_us();
    uint64_t t_last_stat = t_start;
    uint64_t stat_frames = 0;
    uint64_t stat_bytes = 0;
    int idle_timeouts = 0;

    while (!g_stop) {
        struct pollfd pfd = {.fd = v4l2_fd, .events = POLLIN | POLLPRI};
int pr = poll(&pfd, 1, 500);
        if (pr < 0) {
            if (errno == EINTR) continue;
            fprintf(stderr, "[rk-hdmirx-enc] poll failed: %s\n", strerror(errno));
            break;
        }
        if (pr == 0) {
            if (++idle_timeouts >= 4) {
                fprintf(stderr, "[rk-hdmirx-enc] v4l2 poll timeout (2s), exiting\n");
                break;
            }
            continue;
        }
        if (pfd.revents & POLLPRI) {
            struct v4l2_event ev;
            memset(&ev, 0, sizeof(ev));
            if (xioctl(v4l2_fd, VIDIOC_DQEVENT, &ev) == 0 && ev.type == V4L2_EVENT_SOURCE_CHANGE) {
                fprintf(stderr, "[rk-hdmirx-enc] V4L2_EVENT_SOURCE_CHANGE received, exiting\n");
                break;
            }
        }
        if (!(pfd.revents & POLLIN)) {
            continue;
        }
        idle_timeouts = 0;

        struct v4l2_plane planes[VIDEO_MAX_PLANES];
        struct v4l2_buffer dq;
        memset(planes, 0, sizeof(planes));
        memset(&dq, 0, sizeof(dq));
        dq.type = V4L2_BUF_TYPE_VIDEO_CAPTURE_MPLANE;
        dq.memory = V4L2_MEMORY_MMAP;
        dq.m.planes = planes;
        dq.length = 1;

        if (xioctl(v4l2_fd, VIDIOC_DQBUF, &dq) < 0) {
            if (errno == EAGAIN) continue;
            fprintf(stderr, "[rk-hdmirx-enc] VIDIOC_DQBUF failed: %s\n", strerror(errno));
            break;
        }

        if (g_force_idr) {
            g_force_idr = 0;
            mpi->control(ctx, MPP_ENC_SET_IDR_FRAME, NULL);
        }

        MppFrame frame = NULL;
        mpp_frame_init(&frame);
        mpp_frame_set_width(frame, width);
        mpp_frame_set_height(frame, height);
        mpp_frame_set_hor_stride(frame, hor_stride);
        mpp_frame_set_ver_stride(frame, ver_stride);
        mpp_frame_set_fmt(frame, mpp_fmt);
        mpp_frame_set_buffer(frame, bufs[dq.index].mpp_buf);
        mpp_frame_set_pts(frame, (RK_S64)(monotonic_us() - t_start));
        mpp_frame_set_eos(frame, 0);

        MPP_RET ret = mpi->encode_put_frame(ctx, frame);
        mpp_frame_deinit(&frame);

        if (ret != MPP_OK) {
            fprintf(stderr, "[rk-hdmirx-enc] encode_put_frame failed: %d\n", ret);
            xioctl(v4l2_fd, VIDIOC_QBUF, &dq);
            break;
        }

        MppPacket packet = NULL;
        ret = mpi->encode_get_packet(ctx, &packet);

        // Return V4L2 buffer immediately once VPU finishes encoding this frame.
        if (xioctl(v4l2_fd, VIDIOC_QBUF, &dq) < 0 && !g_stop) {
            fprintf(stderr, "[rk-hdmirx-enc] VIDIOC_QBUF failed: %s\n", strerror(errno));
            if (packet) mpp_packet_deinit(&packet);
            break;
        }

        if (ret != MPP_OK || !packet) {
            if (ret != MPP_ERR_TIMEOUT) {
                fprintf(stderr, "[rk-hdmirx-enc] encode_get_packet failed: %d\n", ret);
            }
            if (packet) mpp_packet_deinit(&packet);
            continue;
        }

        void *pkt_ptr = mpp_packet_get_pos(packet);
        size_t pkt_len = mpp_packet_get_length(packet);
        uint32_t flags = 0;
        MppMeta meta = mpp_packet_get_meta(packet);
        if (meta) {
            RK_S32 is_intra = 0;
            if (mpp_meta_get_s32(meta, KEY_OUTPUT_INTRA, &is_intra) == MPP_OK && is_intra) {
                flags |= FRAME_FLAG_IDR;
            }
        }

        int write_err = 0;
        if (pkt_len > 0) {
            if (bench_null) {
                stat_frames++;
                stat_bytes += pkt_len;
                uint64_t now = monotonic_us();
                if (now - t_last_stat >= 1000000ULL) {
                    double sec = (double)(now - t_last_stat) / 1e6;
                    fprintf(stderr, "[rk-hdmirx-enc] %.1f fps | %.2f Mbps\n",
                            (double)stat_frames / sec,
                            ((double)stat_bytes * 8.0 / 1e6) / sec);
                    stat_frames = 0;
                    stat_bytes = 0;
                    t_last_stat = now;
                }
            } else {
                write_err = write_frame_framed(STDOUT_FILENO, pkt_ptr, (uint32_t)pkt_len, flags);
            }
        }
        mpp_packet_deinit(&packet);

        if (write_err < 0) {
            break;
        }
    }

    exit_code = 0;

cleanup:
    if (streaming) {
        enum v4l2_buf_type type = V4L2_BUF_TYPE_VIDEO_CAPTURE_MPLANE;
        xioctl(v4l2_fd, VIDIOC_STREAMOFF, &type);
    }
    if (cfg) mpp_enc_cfg_deinit(cfg);
    if (ctx) mpp_destroy(ctx);
    for (uint32_t i = 0; i < buf_count; i++) {
        if (bufs[i].mpp_buf) mpp_buffer_put(bufs[i].mpp_buf);
        if (bufs[i].dmabuf_fd >= 0) close(bufs[i].dmabuf_fd);
    }
    if (v4l2_fd >= 0) close(v4l2_fd);
    return exit_code;
}

#endif