package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const baseURL = "http://localhost:8080"

// RateLimitRequest represents a rate limit check request
type RateLimitRequest struct {
	Key       string `json:"key"`
	UserID    string `json:"user_id,omitempty"`
	IP        string `json:"ip,omitempty"`
	Limit     int    `json:"limit,omitempty"`
	Window    string `json:"window,omitempty"`
	Burst     int    `json:"burst,omitempty"`
	Algorithm string `json:"algorithm,omitempty"`
}

// RateLimitResponse represents the rate limit check response
type RateLimitResponse struct {
	Allowed    bool   `json:"allowed"`
	Remaining  int    `json:"remaining"`
	Limit      int    `json:"limit"`
	ResetAt    int64  `json:"reset_at"`
	RetryAfter int    `json:"retry_after,omitempty"`
	Key        string `json:"key"`
	Algorithm  string `json:"algorithm"`
}

// RateLimitStatus represents the rate limit status
type RateLimitStatus struct {
	Key       string `json:"key"`
	Algorithm string `json:"algorithm"`
	Limit     int    `json:"limit"`
	Remaining int    `json:"remaining"`
	Used      int    `json:"used"`
	ResetAt   int64  `json:"reset_at"`
}

// Client is an HTTP client for the rate limiter service
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient creates a new rate limiter client
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Check checks if a request is allowed
func (c *Client) Check(req *RateLimitRequest) (*RateLimitResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	resp, err := c.httpClient.Post(
		c.baseURL+"/api/v1/check",
		"application/json",
		bytes.NewBuffer(body),
	)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var result RateLimitResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	return &result, nil
}

// Status gets the current rate limit status for a key
func (c *Client) Status(key string, algorithm string) (*RateLimitStatus, error) {
	url := fmt.Sprintf("%s/api/v1/status/%s", c.baseURL, key)
	if algorithm != "" {
		url += "?algorithm=" + algorithm
	}

	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var result RateLimitStatus
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	return &result, nil
}

// Reset resets the rate limit for a key
func (c *Client) Reset(key string, algorithm string) error {
	url := fmt.Sprintf("%s/api/v1/reset/%s", c.baseURL, key)
	if algorithm != "" {
		url += "?algorithm=" + algorithm
	}

	resp, err := c.httpClient.Post(url, "application/json", nil)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("reset failed with status: %d", resp.StatusCode)
	}

	return nil
}

func main() {
	client := NewClient(baseURL)

	fmt.Println("=== Rate Limiter Client Example ===\n")

	// Example 1: Basic rate limit check
	fmt.Println("1. Basic Rate Limit Check")
	fmt.Println("--------------------------")
	resp, err := client.Check(&RateLimitRequest{
		Key:   "user:123",
		Limit: 10,
	})
	if err != nil {
		fmt.Printf("Error: %v\n", err)
	} else {
		fmt.Printf("Allowed: %v\n", resp.Allowed)
		fmt.Printf("Remaining: %d/%d\n", resp.Remaining, resp.Limit)
		fmt.Printf("Algorithm: %s\n", resp.Algorithm)
		fmt.Printf("Reset At: %v\n\n", time.Unix(resp.ResetAt, 0))
	}

	// Example 2: Per-IP rate limiting
	fmt.Println("2. Per-IP Rate Limiting")
	fmt.Println("-----------------------")
	resp, err = client.Check(&RateLimitRequest{
		Key: "ip:192.168.1.100",
		IP:  "192.168.1.100",
	})
	if err != nil {
		fmt.Printf("Error: %v\n", err)
	} else {
		fmt.Printf("Allowed: %v, Remaining: %d\n\n", resp.Allowed, resp.Remaining)
	}

	// Example 3: Using different algorithms
	fmt.Println("3. Different Algorithms")
	fmt.Println("-----------------------")

	algorithms := []string{"token_bucket", "sliding_window", "fixed_window"}
	for _, algo := range algorithms {
		resp, err = client.Check(&RateLimitRequest{
			Key:       "algo-test",
			Algorithm: algo,
			Limit:     5,
		})
		if err != nil {
			fmt.Printf("%s: Error - %v\n", algo, err)
		} else {
			fmt.Printf("%s: Allowed=%v, Remaining=%d\n", algo, resp.Allowed, resp.Remaining)
		}
	}
	fmt.Println()

	// Example 4: Check status
	fmt.Println("4. Check Rate Limit Status")
	fmt.Println("--------------------------")
	status, err := client.Status("user:123", "")
	if err != nil {
		fmt.Printf("Error: %v\n", err)
	} else {
		fmt.Printf("Key: %s\n", status.Key)
		fmt.Printf("Algorithm: %s\n", status.Algorithm)
		fmt.Printf("Used: %d/%d\n", status.Used, status.Limit)
		fmt.Printf("Remaining: %d\n\n", status.Remaining)
	}

	// Example 5: Burst requests to trigger rate limiting
	fmt.Println("5. Burst Requests (trigger rate limiting)")
	fmt.Println("------------------------------------------")
	for i := 0; i < 12; i++ {
		resp, err = client.Check(&RateLimitRequest{
			Key:   "burst-test",
			Limit: 5,
		})
		if err != nil {
			fmt.Printf("Request %d: Error - %v\n", i+1, err)
		} else {
			if resp.Allowed {
				fmt.Printf("Request %d: Allowed (remaining: %d)\n", i+1, resp.Remaining)
			} else {
				fmt.Printf("Request %d: DENIED (retry after: %ds)\n", i+1, resp.RetryAfter)
			}
		}
	}
	fmt.Println()

	// Example 6: Reset rate limit
	fmt.Println("6. Reset Rate Limit")
	fmt.Println("-------------------")
	err = client.Reset("burst-test", "")
	if err != nil {
		fmt.Printf("Error: %v\n", err)
	} else {
		fmt.Println("Rate limit reset successfully!")
		resp, _ = client.Check(&RateLimitRequest{
			Key:   "burst-test",
			Limit: 5,
		})
		fmt.Printf("After reset - Allowed: %v, Remaining: %d\n", resp.Allowed, resp.Remaining)
	}
}
