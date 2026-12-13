package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const maxRequestBytes = 1024

type Task struct {
	ID    uint   `json:"id" gorm:"primaryKey"`
	Title string `json:"title" gorm:"size:120;not null"`
	Done  bool   `json:"done" gorm:"not null;default:false"`
}

type TaskEvent struct {
	ID     uint   `json:"id" gorm:"primaryKey"`
	TaskID uint   `json:"taskId" gorm:"not null;uniqueIndex:ux_task_action"`
	Action string `json:"action" gorm:"size:32;not null;uniqueIndex:ux_task_action"`
	Task   Task   `json:"-" gorm:"foreignKey:TaskID;constraint:OnDelete:CASCADE"`
}

type taskPage struct {
	Items    []Task `json:"items"`
	Total    int64  `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
}

type taskInput struct {
	Title string `json:"title" binding:"required,max=120"`
}

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "reason", err.Error())
		os.Exit(1)
	}
}

func run() error {
	gin.SetMode(gin.ReleaseMode)
	db, err := openMySQLDatabase()
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:8080")
	if err != nil {
		return fmt.Errorf("listen on 127.0.0.1:8080 failed: %w", err)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	return serveUntilStopped(listener, newRouter(db), stop, 5*time.Second)
}

func newRouter(db *gorm.DB) *gin.Engine {
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(gin.Recovery())
	router.Use(func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Header("X-Task-Route", c.FullPath())
		c.Next()
	})
	router.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"error": "method not allowed"})
	})
	router.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": "route not found"})
	})
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	router.GET("/tasks", func(c *gin.Context) {
		page, pageSize, ok := parsePagination(c)
		if !ok {
			return
		}
		query := db.WithContext(c.Request.Context()).Model(&Task{})
		var total int64
		if err := query.Count(&total).Error; err != nil {
			databaseFailure(c, "could not load tasks")
			return
		}
		items := []Task{}
		if err := query.Order("id ASC").Limit(pageSize).Offset((page - 1) * pageSize).Find(&items).Error; err != nil {
			databaseFailure(c, "could not load tasks")
			return
		}
		c.JSON(http.StatusOK, taskPage{Items: items, Total: total, Page: page, PageSize: pageSize})
	})
	router.POST("/tasks", func(c *gin.Context) {
		var input taskInput
		decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBytes))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
			return
		}
		var extra any
		if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "request must contain one JSON object"})
			return
		}
		input.Title = strings.TrimSpace(input.Title)
		if err := binding.Validator.ValidateStruct(input); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "title is required and must be at most 120 characters"})
			return
		}
		task := Task{Title: input.Title}
		err := db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&task).Error; err != nil {
				return err
			}
			return tx.Create(&TaskEvent{TaskID: task.ID, Action: "created"}).Error
		})
		if err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				c.JSON(http.StatusConflict, gin.H{"error": "task state conflict"})
				return
			}
			databaseFailure(c, "could not create task")
			return
		}
		c.JSON(http.StatusCreated, task)
	})
	router.GET("/tasks/:id", func(c *gin.Context) {
		task, ok := findTask(c, db)
		if ok {
			c.JSON(http.StatusOK, task)
		}
	})
	router.PATCH("/tasks/:id/done", func(c *gin.Context) {
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || id == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
			return
		}
		var task Task
		err = db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&task, id).Error; err != nil {
				return err
			}
			if task.Done {
				return nil
			}
			updated := tx.Model(&Task{}).Where("id = ? AND done = ?", id, false).Update("done", true)
			if updated.Error != nil {
				return updated.Error
			}
			if updated.RowsAffected == 0 {
				return gorm.ErrRecordNotFound
			}
			if err := tx.Create(&TaskEvent{TaskID: uint(id), Action: "completed"}).Error; err != nil {
				return err
			}
			task.Done = true
			return nil
		})
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
			return
		}
		if err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				c.JSON(http.StatusConflict, gin.H{"error": "task state conflict"})
				return
			}
			databaseFailure(c, "could not update task")
			return
		}
		c.JSON(http.StatusOK, task)
	})
	return router
}

func parsePagination(c *gin.Context) (int, int, bool) {
	page, pageSize := 1, 10
	if raw := c.Query("page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 10000 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "page must be between 1 and 10000"})
			return 0, 0, false
		}
		page = value
	}
	if raw := c.Query("pageSize"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 50 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "pageSize must be between 1 and 50"})
			return 0, 0, false
		}
		pageSize = value
	}
	return page, pageSize, true
}

func findTask(c *gin.Context, db *gorm.DB) (Task, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return Task{}, false
	}
	var task Task
	if err := db.WithContext(c.Request.Context()).First(&task, id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return Task{}, false
	} else if err != nil {
		databaseFailure(c, "could not load task")
		return Task{}, false
	}
	return task, true
}

func databaseFailure(c *gin.Context, message string) {
	// No submitted title, raw SQL, raw URL or driver error enters this log.
	slog.Error("database operation failed", "operation", message, "route", c.FullPath(), "method", c.Request.Method)
	c.JSON(http.StatusInternalServerError, gin.H{"error": message})
}
