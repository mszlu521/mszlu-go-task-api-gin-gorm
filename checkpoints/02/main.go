package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

const maxRequestBytes = 1024

type Task struct {
	ID    uint   `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

type taskInput struct {
	Title string `json:"title" binding:"required,max=120"`
}

func newRouter() *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery())
	router.HandleMethodNotAllowed = true
	router.NoMethod(func(c *gin.Context) { c.JSON(405, gin.H{"error": "method not allowed"}) })
	router.NoRoute(func(c *gin.Context) { c.JSON(404, gin.H{"error": "route not found"}) })
	var mu sync.Mutex
	tasks := []Task{}
	router.GET("/health", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	router.GET("/tasks", func(c *gin.Context) {
		mu.Lock()
		snapshot := append([]Task{}, tasks...)
		mu.Unlock()
		c.JSON(200, snapshot)
	})
	router.POST("/tasks", func(c *gin.Context) {
		var input taskInput
		decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBytes))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			c.JSON(400, gin.H{"error": "invalid JSON body"})
			return
		}
		var extra any
		if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
			c.JSON(400, gin.H{"error": "request must contain one JSON object"})
			return
		}
		input.Title = strings.TrimSpace(input.Title)
		if err := binding.Validator.ValidateStruct(input); err != nil {
			c.JSON(400, gin.H{"error": "title is required and must be at most 120 characters"})
			return
		}
		mu.Lock()
		created := Task{ID: uint(len(tasks) + 1), Title: input.Title}
		tasks = append(tasks, created)
		mu.Unlock()
		c.JSON(201, created)
	})
	router.PATCH("/tasks/:id/done", func(c *gin.Context) {
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || id == 0 {
			c.JSON(404, gin.H{"error": "task not found"})
			return
		}
		mu.Lock()
		var updated Task
		for index := range tasks {
			if uint64(tasks[index].ID) == id {
				tasks[index].Done = true
				updated = tasks[index]
				break
			}
		}
		mu.Unlock()
		if updated.ID == 0 {
			c.JSON(404, gin.H{"error": "task not found"})
			return
		}
		c.JSON(200, updated)
	})
	return router
}

func main() {
	if err := newRouter().Run("127.0.0.1:8080"); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
