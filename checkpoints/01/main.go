package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const maxRequestBytes = 1024

type Task struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

type taskInput struct {
	Title string `json:"title"`
}

type taskStore struct {
	mu    sync.RWMutex
	items []Task
	next  int
}

func newRouter() *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Header("X-Task-Route", c.FullPath())
		c.Next()
	})
	router.HandleMethodNotAllowed = true
	router.NoMethod(func(c *gin.Context) { c.JSON(405, gin.H{"error": "method not allowed"}) })
	router.NoRoute(func(c *gin.Context) { c.JSON(404, gin.H{"error": "route not found"}) })
	store := &taskStore{items: []Task{}, next: 1}
	router.GET("/health", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	router.GET("/tasks", func(c *gin.Context) {
		store.mu.RLock()
		items := append([]Task{}, store.items...)
		store.mu.RUnlock()
		c.JSON(200, items)
	})
	router.POST("/tasks", func(c *gin.Context) {
		input, err := decodeTaskInput(c)
		if err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		store.mu.Lock()
		created := Task{ID: store.next, Title: strings.TrimSpace(input.Title)}
		store.next++
		store.items = append(store.items, created)
		store.mu.Unlock()
		c.JSON(201, created)
	})
	router.PATCH("/tasks/:id/done", func(c *gin.Context) {
		id, err := strconv.Atoi(c.Param("id"))
		if err != nil || id < 1 {
			c.JSON(404, gin.H{"error": "task not found"})
			return
		}
		store.mu.Lock()
		var updated Task
		for index := range store.items {
			if store.items[index].ID == id {
				store.items[index].Done = true
				updated = store.items[index]
				break
			}
		}
		store.mu.Unlock()
		if updated.ID == 0 {
			c.JSON(404, gin.H{"error": "task not found"})
			return
		}
		c.JSON(200, updated)
	})
	return router
}

func decodeTaskInput(c *gin.Context) (taskInput, error) {
	var input taskInput
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return taskInput{}, errors.New("invalid JSON body")
	}
	var extra any
	if !errors.Is(decoder.Decode(&extra), io.EOF) {
		return taskInput{}, errors.New("request must contain one JSON object")
	}
	if strings.TrimSpace(input.Title) == "" {
		return taskInput{}, errors.New("title is required")
	}
	return input, nil
}

func main() {
	if err := newRouter().Run("127.0.0.1:8080"); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
