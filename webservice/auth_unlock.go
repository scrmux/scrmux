package webservice

import (
	"crypto/subtle"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type UnlockAttemptRecord struct {
	Attempts    int
	IsLocked    bool
	LockUntil   time.Time
	LastAttempt time.Time
}

const (
	maxUnlockAttempts     = 5
	lockDuration          = 10 * time.Minute
	globalMaxUnlockFails  = 20
	globalFailWindow      = 10 * time.Minute
	globalCooldown        = 2 * time.Minute
	unlockCleanupInterval = time.Minute
)

func (wm *WebMaster) cleanupUnlockRecordsLocked(now time.Time) {
	if !wm.lastUnlockCleanup.IsZero() && now.Sub(wm.lastUnlockCleanup) < unlockCleanupInterval {
		return
	}
	wm.lastUnlockCleanup = now

	for ip, rec := range wm.UnlockAttemptRecords {
		if rec.IsLocked && !now.Before(rec.LockUntil) {
			delete(wm.UnlockAttemptRecords, ip)
			continue
		}
		if !rec.IsLocked && !rec.LastAttempt.IsZero() && now.Sub(rec.LastAttempt) >= lockDuration {
			delete(wm.UnlockAttemptRecords, ip)
		}
	}
}

func (wm *WebMaster) recordGlobalUnlockFailureLocked(now time.Time) bool {
	cutoff := now.Add(-globalFailWindow)
	kept := wm.globalUnlockFailures[:0]
	for _, ts := range wm.globalUnlockFailures {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	kept = append(kept, now)
	wm.globalUnlockFailures = kept

	if len(wm.globalUnlockFailures) >= globalMaxUnlockFails {
		wm.globalLockUntil = now.Add(globalCooldown)
		wm.globalUnlockFailures = nil
		return true
	}
	return false
}

func (wm *WebMaster) handleUnlock(c *gin.Context) {
	sIP, ok := wm.resolveUnlockClientIP(c)
	pin := wm.configStore.Get().PIN
	if !ok || !wm.isTrustedIP(sIP) {
		c.JSON(http.StatusForbidden, gin.H{"result": "error", "message": "PIN login is only available from trusted IPs"})
		return
	}

	var req struct {
		PIN string `json:"pin" binding:"required"`
	}
	// 使用 ShouldBindJSON 避免重复写 Header
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"result": "error", "message": "Invalid request"})
		return
	}

	wm.pinMu.Lock()
	defer wm.pinMu.Unlock()

	if pin == "" {
		c.JSON(http.StatusBadRequest, gin.H{"result": "error", "message": "PIN login is not enabled"})
		return
	}

	now := time.Now()
	wm.cleanupUnlockRecordsLocked(now)

	// 1. 检查全局冷却状态（限制跨 IP 轮换爆破速率）
	if now.Before(wm.globalLockUntil) {
		c.JSON(http.StatusTooManyRequests, gin.H{
			"result":    "failed",
			"message":   "Too many attempts, please try again later",
			"leftTries": 0,
			"lockUntil": wm.globalLockUntil,
		})
		return
	}

	// 2. 检查单 IP 锁定状态
	record := wm.UnlockAttemptRecords[sIP]
	if record.IsLocked {
		if now.Before(record.LockUntil) {
			c.JSON(http.StatusOK, gin.H{
				"result":    "failed",
				"message":   "Too many attempts, please try again later",
				"leftTries": 0,
				"lockUntil": record.LockUntil,
			})
			return
		}
		record = UnlockAttemptRecord{}
	} else if !record.LastAttempt.IsZero() && now.Sub(record.LastAttempt) >= lockDuration {
		record = UnlockAttemptRecord{}
	}

	// 3. 常量时间比对 PIN，防时序攻击
	if subtle.ConstantTimeCompare([]byte(req.PIN), []byte(pin)) != 1 {
		record.Attempts++
		record.LastAttempt = now
		if record.Attempts >= maxUnlockAttempts {
			record.IsLocked = true
			record.LockUntil = now.Add(lockDuration)
		}
		wm.UnlockAttemptRecords[sIP] = record

		if wm.recordGlobalUnlockFailureLocked(now) {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"result":    "failed",
				"message":   "Too many attempts, please try again later",
				"leftTries": 0,
				"lockUntil": wm.globalLockUntil,
			})
			return
		}
		if record.IsLocked {
			c.JSON(http.StatusOK, gin.H{
				"result":    "failed",
				"message":   "Too many attempts, please try again later",
				"leftTries": 0,
				"lockUntil": record.LockUntil,
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"result":    "failed",
			"message":   "Incorrect PIN",
			"leftTries": maxUnlockAttempts - record.Attempts,
		})
		return
	}

	// 4. 验证成功
	token, err := wm.GenerateTokenForPIN()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"result": "error", "message": "Token Generation Failed"})
		return
	}

	delete(wm.UnlockAttemptRecords, sIP)
	wm.globalUnlockFailures = nil
	wm.globalLockUntil = time.Time{}
	c.SetCookie("auth_token", token, 3600*2, "/", "", false, true)
	c.JSON(http.StatusOK, gin.H{"result": "success", "message": "Unlocked", "token": token})
}
