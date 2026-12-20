package main

import (
	"context"
	"fmt"
	"os"

	"github.com/hendra/taskflow/pkg/client"
	"github.com/hendra/taskflow/pkg/taskflow"
)

func main() {
	baseURL := env("TASKFLOW_URL", "http://localhost:8080")
	apiKey := os.Getenv("TASKFLOW_API_KEY")
	projectID := os.Getenv("TASKFLOW_PROJECT_ID")
	if apiKey == "" || projectID == "" {
		fmt.Println("Set TASKFLOW_API_KEY and TASKFLOW_PROJECT_ID")
		os.Exit(1)
	}
	c := client.New(baseURL, apiKey)
	job, err := c.SubmitJob(context.Background(), projectID, taskflow.CreateJobRequest{Type: "email.send", Queue: "default", Payload: map[string]any{"to": "user@example.com"}})
	if err != nil {
		panic(err)
	}
	fmt.Println("submitted job:", job.ID, job.Status)
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
