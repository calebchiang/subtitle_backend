package controllers

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"
)

func ExtractAudio(c *gin.Context) {
	file, err := c.FormFile("video")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "video file required"})
		return
	}

	jobID := time.Now().UnixNano()
	tmpDir := filepath.Join(os.TempDir(), "subtitle_backend", fmt.Sprintf("job-%d", jobID))
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create temp dir"})
		return
	}
	defer os.RemoveAll(tmpDir)

	inputPath := filepath.Join(tmpDir, file.Filename)
	if err := c.SaveUploadedFile(file, inputPath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save video"})
		return
	}

	audioPath := filepath.Join(tmpDir, "audio.wav")

	cmd := exec.Command(
		"ffmpeg",
		"-y",
		"-i", inputPath,
		"-vn",
		"-ac", "1",
		"-ar", "16000",
		audioPath,
	)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":  "ffmpeg failed",
			"detail": stderr.String(),
		})
		return
	}

	c.FileAttachment(audioPath, "audio.wav")
}

func TranscribeAudio(c *gin.Context) {
	file, err := c.FormFile("audio")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "audio file required"})
		return
	}

	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "OPENAI_API_KEY not set"})
		return
	}

	// temp dir per request
	jobID := time.Now().UnixNano()
	tmpDir := filepath.Join(os.TempDir(), "subtitle_backend", fmt.Sprintf("job-%d", jobID))
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create temp dir"})
		return
	}
	defer os.RemoveAll(tmpDir)

	audioPath := filepath.Join(tmpDir, file.Filename)
	if err := c.SaveUploadedFile(file, audioPath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save audio"})
		return
	}

	// Build multipart request to OpenAI
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	// file field
	audioFile, err := os.Open(audioPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to open audio"})
		return
	}
	defer audioFile.Close()

	part, err := writer.CreateFormFile("file", file.Filename)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create form file"})
		return
	}
	if _, err := io.Copy(part, audioFile); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to copy audio"})
		return
	}

	_ = writer.WriteField("model", "whisper-1")
	_ = writer.WriteField("response_format", "srt")

	writer.Close()

	req, err := http.NewRequest(
		"POST",
		"https://api.openai.com/v1/audio/transcriptions",
		&body,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create request"})
		return
	}

	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to call OpenAI"})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(resp.Body)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":  "OpenAI transcription failed",
			"detail": string(errBody),
		})
		return
	}

	srtBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read SRT"})
		return
	}

	c.Header("Content-Type", "text/plain")
	c.Header("Content-Disposition", `attachment; filename="subtitles.srt"`)
	c.Status(http.StatusOK)
	c.Writer.Write(srtBytes)
}
