package webservice

import (
	"errors"
	"os"
	db "scrmux/database"

	"github.com/gin-gonic/gin"
)

func (wm *WebMaster) handleAccountStorage(c *gin.Context) {
	userID, exists := c.Get("userid")
	if !exists {
		c.JSON(401, gin.H{"error": "unauthorized"})
		return
	}
	uid, ok := userID.(string)
	if !ok || uid == "" {
		c.JSON(401, gin.H{"error": "unauthorized"})
		return
	}

	switch c.Request.Method {
	case "POST":
		var req struct {
			KeyName string `json:"key_name"`
			Data    []byte `json:"data"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(400, gin.H{"error": "invalid request"})
			return
		}
		if len(req.Data) > 1<<20 { // 1 MB limit
			c.JSON(413, gin.H{"error": "data too large"})
			return
		}

		if err := db.SaveUserStorage(uid, req.KeyName, req.Data); err != nil {
			if errors.Is(err, db.ErrInvalidStorageKey) {
				c.JSON(400, gin.H{"error": "invalid key_name"})
				return
			}
			c.JSON(500, gin.H{"error": "failed to save data"})
			return
		}
		c.JSON(200, gin.H{"status": "success"})
	case "GET":
		keyName := c.Query("key")
		data, err := db.LoadUserStorage(uid, keyName)
		if err != nil {
			if errors.Is(err, db.ErrInvalidStorageKey) {
				c.JSON(400, gin.H{"error": "invalid key"})
				return
			}
			if errors.Is(err, os.ErrNotExist) {
				c.JSON(404, gin.H{"error": "not found"})
				return
			}
			c.JSON(500, gin.H{"error": "failed to load data"})
			return
		}
		c.JSON(200, gin.H{"data": data})
	default:
		c.JSON(405, gin.H{"error": "method not allowed"})
	}
}
