package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBatchContinuesAndRejectsConcurrentJobs(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	finishRecord := make(chan struct{})
	recorded := make(chan Job, 1)
	var calls []string
	w := &Worker{jobs: map[string]*Job{},
		perform: func(op Operation, id, sid string) error {
			calls = append(calls, id)
			if sid != "session" || op.User != "admin" {
				return fmt.Errorf("incorrect context")
			}
			if id == "a" {
				close(started)
				<-release
			}
			if id == "b" {
				return fmt.Errorf("disk busy")
			}
			return nil
		},
		record: func(j Job) { recorded <- j; <-finishRecord },
	}
	grant, _, err := w.grants.issue("admin", "session", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	post := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/operations", strings.NewReader(`{"action":"enable","ids":["a","b","c"],"user":"admin","actor":"admin"}`))
		r.Header.Set("X-DSM-SID", "session")
		r.Header.Set("X-Operation-Grant", grant)
		out := httptest.NewRecorder()
		w.handler().ServeHTTP(out, r)
		return out
	}
	first := post()
	if first.Code != 202 {
		t.Fatalf("first request: %d", first.Code)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("job did not start")
	}
	if second := post(); second.Code != 409 {
		close(release)
		t.Fatalf("concurrent request: %d", second.Code)
	}
	close(release)
	var job Job
	select {
	case job = <-recorded:
	case <-time.After(3 * time.Second):
		t.Fatal("job did not finish")
	}
	if !job.Done || !reflect.DeepEqual(calls, []string{"a", "b", "c"}) || len(job.Results) != 3 ||
		job.Results[0].Error != "" || job.Results[1].Error != "disk busy" || job.Results[2].Error != "" {
		t.Fatalf("incorrect batch results: %+v, calls %v", job, calls)
	}
	var initial Job
	if err := json.Unmarshal(first.Body.Bytes(), &initial); err != nil {
		close(finishRecord)
		t.Fatal(err)
	}
	lookup := func() Job {
		result := httptest.NewRecorder()
		w.handler().ServeHTTP(result, httptest.NewRequest("GET", "/jobs/"+initial.ID, nil))
		var current Job
		if result.Code != 200 || json.Unmarshal(result.Body.Bytes(), &current) != nil {
			t.Errorf("job lookup: %d", result.Code)
		}
		return current
	}
	if lookup().Done || post().Code != 409 {
		close(finishRecord)
		t.Fatal("job became available before recording completed")
	}
	close(finishRecord)
	deadline := time.Now().Add(3 * time.Second)
	for !lookup().Done {
		if time.Now().After(deadline) {
			t.Fatal("job did not complete")
		}
		time.Sleep(time.Millisecond)
	}
}
