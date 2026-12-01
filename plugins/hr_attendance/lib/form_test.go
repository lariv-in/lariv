package lib

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParsePostFormReadsMultipartCoordinates(t *testing.T) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("latitude", "12.9717")
	_ = mw.WriteField("longitude", "77.5947")
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/punch-in", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if err := parsePostForm(req); err != nil {
		t.Fatal(err)
	}
	if req.PostForm.Get("latitude") != "12.9717" || req.PostForm.Get("longitude") != "77.5947" {
		t.Fatalf("PostForm = %v", req.PostForm)
	}
}

func TestParsePointRequiresBothCoordinates(t *testing.T) {
	if p, err := parsePoint("", "", "entry location"); p != nil || err != nil {
		t.Fatalf("empty = (%v, %v)", p, err)
	}
	if _, err := parsePoint("12.9", "", "entry location"); err == nil {
		t.Fatal("expected error for a lone latitude")
	}
	if _, err := parsePoint("91", "10", "entry location"); err == nil {
		t.Fatal("expected error for latitude out of range")
	}
	if p, err := parsePoint("12.9", "77.5", "entry location"); err != nil || p == nil {
		t.Fatalf("valid = (%v, %v)", p, err)
	}
}
