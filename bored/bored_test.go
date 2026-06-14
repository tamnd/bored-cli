package bored

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := NewClient()
	c.Rate = 0 // no pacing in the test

	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ok" {
		t.Errorf("body = %q, want %q", body, "ok")
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	c := NewClient()
	c.Rate = 0
	c.Retries = 5

	start := time.Now()
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "recovered" {
		t.Errorf("body = %q after retries", body)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestRandom(t *testing.T) {
	wire := wireActivity{
		Activity:      "Mow your lawn",
		Availability:  0,
		Type:          "relaxation",
		Participants:  1,
		Price:         0,
		Accessibility: "Few to no challenges",
		Duration:      "minutes",
		KidFriendly:   true,
		Link:          "",
		Key:           "6184514",
	}
	payload, _ := json.Marshal(wire)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/random" {
			t.Errorf("unexpected path %q, want /random", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	c := NewClient()
	c.BaseURL = srv.URL
	c.Rate = 0

	a, err := c.Random(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if a.Key != "6184514" {
		t.Errorf("Key = %q, want 6184514", a.Key)
	}
	if a.Type != "relaxation" {
		t.Errorf("Type = %q, want relaxation", a.Type)
	}
	if !a.KidFriendly {
		t.Error("KidFriendly = false, want true")
	}
}

func TestFilter(t *testing.T) {
	activities := []wireActivity{
		{Activity: "Go to a concert", Type: "music", Participants: 4, Price: 0.8, Key: "1111111", KidFriendly: false},
		{Activity: "Listen to a podcast", Type: "music", Participants: 1, Price: 0, Key: "2222222", KidFriendly: true},
	}
	payload, _ := json.Marshal(activities)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/filter" {
			t.Errorf("unexpected path %q, want /filter", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	c := NewClient()
	c.BaseURL = srv.URL
	c.Rate = 0

	out, err := c.Filter(context.Background(), "music", 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("len = %d, want 2", len(out))
	}
	if out[0].Key != "1111111" {
		t.Errorf("first key = %q, want 1111111", out[0].Key)
	}
	if out[1].KidFriendly != true {
		t.Error("second KidFriendly = false, want true")
	}
}

func TestFilterQueryParams(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
	}))
	defer srv.Close()

	c := NewClient()
	c.BaseURL = srv.URL
	c.Rate = 0

	_, err := c.Filter(context.Background(), "social", 2, 0, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotQuery, "type=social") {
		t.Errorf("query %q missing type=social", gotQuery)
	}
	if !strings.Contains(gotQuery, "participants=2") {
		t.Errorf("query %q missing participants=2", gotQuery)
	}
	if !strings.Contains(gotQuery, "maxprice=0.5") {
		t.Errorf("query %q missing maxprice=0.5", gotQuery)
	}
	// minPrice=0 should not appear
	if strings.Contains(gotQuery, "minprice") {
		t.Errorf("query %q should not contain minprice when 0", gotQuery)
	}
}
