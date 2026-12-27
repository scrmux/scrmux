import { ShowToast } from './screen.js';
import { pluginManager } from './sdk/plugin-manager.js';
// import { getSetting } from './global-settings.js';
const decoder = new TextDecoder();

export function HandleBinaryData(data) {
    const view = new Uint8Array(data);
    switch (view[0]) {
        case 0x17: {
            const text = decoder.decode(view.slice(1));
            console.log("Clipboard from device:", text);
            try {
                navigator.clipboard.writeText(text).catch(err => {
                    console.error('Failed to write to clipboard:', err);
                });
            } catch (error) {
                console.error('Clipboard API not available:', error);
            }
            // if (getSetting('plugin_clipboard_broadcast')) {
            //     pluginManager.dispatchClipboardReceived(text);
            // }
            return;
        }
        case 0x22: {
            console.log("Vibration event received from agent");
            const controllerNumber = view[1];
            const strongMagnitude = view[2];
            const weakMagnitude = view[3];
            const durationMs = (view[4] << 8) | view[5];
            handleVibration(controllerNumber, strongMagnitude, weakMagnitude, durationMs);
            return;
        }

        case 0x64: {
            const textMsg = decoder.decode(view.slice(1));
            console.log("Text message from agent:", textMsg);
            ShowToast(textMsg, 3000);
            return;
        }
        case 0x65: {
            const width = (view[1] << 24) | (view[2] << 16) | (view[3] << 8) | view[4];
            const height = (view[5] << 24) | (view[6] << 16) | (view[7] << 8) | view[8];
            console.log("Video meta updated from Nexus: Width=" + width + ", Height=" + height);
            // 在这里通知插件，分辨率发生了变化?
            return;
        }
        case 0x68: {
            let rtt = (view[1] << 24) | (view[2] << 16) | (view[3] << 8) | view[4];
            console.log("Remote RTT:", rtt);
            pluginManager.setRemoteStatsRemoteRTT(rtt);
            return;
        }
        default: {
            if (view[0] >= 0x80 && view[0] <= 0xfe) {
                // console.log("Incoming MCP message with type:", view[0]);
                pluginManager.dispatchIncomingMessage(view[0], view, data);
            }
            return;
        }
    }
}


// 记录每个手柄当前的持续震动定时器，key 为 controllerNumber
const vibrationTimers = new Map();

// 仅在移动端或支持 vibrate 的环境下启用降级
const supportsDeviceVibration = typeof navigator !== "undefined" && typeof navigator.vibrate === "function";

function clearVibrationTimer(controllerNumber) {
    const timer = vibrationTimers.get(controllerNumber);
    if (timer) {
        clearInterval(timer);
        vibrationTimers.delete(controllerNumber);
    }
}

/**
 * 停止指定手柄（或设备）震动
 */
function stopVibration(controllerNumber, actuator) {
    clearVibrationTimer(controllerNumber);

    if (actuator) {
        if (typeof actuator.reset === "function") {
            actuator.reset().catch(() => {});
        } else if (typeof actuator.playEffect === "function") {
            actuator.playEffect("dual-rumble", {
                startDelay: 0,
                duration: 0,
                weakMagnitude: 0,
                strongMagnitude: 0,
            }).catch(() => {});
        }
        return;
    }

    // Fallback：停止设备震动（仅针对 0 号手柄，避免多手柄互相干扰）
    if (supportsDeviceVibration && controllerNumber === 0) {
        navigator.vibrate(0);
    }
}

/**
 * 设备原生震动 Fallback
 */
function handleDeviceVibration(controllerNumber, strongRaw, weakRaw, durationMs) {
    // 手机只有一个马达，通常只承接 0 号（主控）手柄的震动事件
    if (!supportsDeviceVibration || controllerNumber !== 0) {
        return;
    }

    // 强度均为 0：停止震动
    if (strongRaw === 0 && weakRaw === 0) {
        navigator.vibrate(0);
        return;
    }

    // 可选：忽略极微弱的震动（例如 < 15），避免手机马达无意义地抖动
    const intensity = Math.max(strongRaw, weakRaw);
    if (intensity < 15) {
        navigator.vibrate(0);
        return;
    }

    // durationMs === 0：心跳续期实现持续震动
    if (durationMs === 0) {
        const PULSE_DURATION = 1500;
        const REFRESH_INTERVAL = 1000;

        navigator.vibrate(PULSE_DURATION);
        const timer = setInterval(() => {
            navigator.vibrate(PULSE_DURATION);
        }, REFRESH_INTERVAL);

        vibrationTimers.set(controllerNumber, timer);
        return;
    }

    // 指定时长震动（部分安卓浏览器会截断超长单次震动，分段更稳妥）
    const MAX_CHUNK = 4000;
    if (durationMs <= MAX_CHUNK) {
        navigator.vibrate(durationMs);
    } else {
        let remaining = durationMs;
        navigator.vibrate(MAX_CHUNK);
        remaining -= MAX_CHUNK;

        const timer = setInterval(() => {
            if (remaining <= 0) {
                clearVibrationTimer(controllerNumber);
                return;
            }
            const nextDur = Math.min(remaining, MAX_CHUNK);
            navigator.vibrate(nextDur);
            remaining -= nextDur;
        }, MAX_CHUNK - 200);

        vibrationTimers.set(controllerNumber, timer);
    }
}

/**
 * 统一震动入口：优先手柄，无手柄或手柄不支持时降级到设备震动
 */
function handleVibration(controllerNumber, strongRaw, weakRaw, durationMs) {
    const gamepads = navigator.getGamepads ? navigator.getGamepads() : [];
    const gamepad = gamepads[controllerNumber];

    clearVibrationTimer(controllerNumber);

    const actuator = gamepad?.connected ? gamepad.vibrationActuator : null;
    const hasGamepadRumble = actuator && typeof actuator.playEffect === "function";

    // 没有可用手柄震动时，走设备 Fallback
    if (!hasGamepadRumble) {
        handleDeviceVibration(controllerNumber, strongRaw, weakRaw, durationMs);
        return;
    }

    // 强度均为 0：立即停止
    if (strongRaw === 0 && weakRaw === 0) {
        stopVibration(controllerNumber, actuator);
        return;
    }

    const strongMagnitude = Math.min(1, Math.max(0, strongRaw / 255));
    const weakMagnitude = Math.min(1, Math.max(0, weakRaw / 255));

    const play = (dur) => {
        const gp = navigator.getGamepads?.()[controllerNumber];
        if (!gp || !gp.connected || !gp.vibrationActuator) {
            clearVibrationTimer(controllerNumber);
            return;
        }
        gp.vibrationActuator.playEffect("dual-rumble", {
            startDelay: 0,
            duration: dur,
            strongMagnitude,
            weakMagnitude,
        }).catch((err) => {
            console.warn("Vibration playEffect failed:", err);
        });
    };

    if (durationMs === 0) {
        const PULSE_DURATION = 1500;
        const REFRESH_INTERVAL = 1000;

        play(PULSE_DURATION);
        const timer = setInterval(() => {
            play(PULSE_DURATION);
        }, REFRESH_INTERVAL);

        vibrationTimers.set(controllerNumber, timer);
        return;
    }

    const MAX_CHUNK = 4000;
    if (durationMs <= MAX_CHUNK) {
        play(durationMs);
    } else {
        let remaining = durationMs;
        play(MAX_CHUNK);
        remaining -= MAX_CHUNK;

        const timer = setInterval(() => {
            if (remaining <= 0) {
                clearVibrationTimer(controllerNumber);
                return;
            }
            const nextDur = Math.min(remaining, MAX_CHUNK);
            play(nextDur);
            remaining -= nextDur;
        }, MAX_CHUNK - 200);

        vibrationTimers.set(controllerNumber, timer);
    }
}

function buildPwmPattern(durationMs, intensityRaw) {
    // 强度很高时直接持续震动，手感最好
    if (intensityRaw >= 200) return durationMs;

    const cycle = 50; // 每个周期 50ms
    const duty = Math.max(0.25, intensityRaw / 255); // 最小占空比 25%，防止马达启不动
    const onMs = Math.round(cycle * duty);
    const offMs = cycle - onMs;

    const pattern = [];
    let elapsed = 0;
    while (elapsed < durationMs) {
        const currentOn = Math.min(onMs, durationMs - elapsed);
        pattern.push(currentOn);
        elapsed += currentOn;
        if (elapsed < durationMs) {
            const currentOff = Math.min(offMs, durationMs - elapsed);
            pattern.push(currentOff);
            elapsed += currentOff;
        }
    }
    return pattern;
}

/**
 * 停止所有震动（页面切后台、断连、卸载时调用）
 */
function stopAllVibrations() {
    const gamepads = navigator.getGamepads ? navigator.getGamepads() : [];
    for (const controllerNumber of vibrationTimers.keys()) {
        stopVibration(controllerNumber, gamepads[controllerNumber]?.vibrationActuator);
    }
    if (supportsDeviceVibration) {
        navigator.vibrate(0);
    }
}

// 手机切后台时务必停止，防止继续震动
document.addEventListener("visibilitychange", () => {
    if (document.hidden) {
        stopAllVibrations();
    }
});
window.addEventListener("gamepaddisconnected", (e) => {
    clearVibrationTimer(e.gamepad.index);
});

window.addEventListener("beforeunload", stopAllVibrations);